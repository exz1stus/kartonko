package discover

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"server/internal/access"
	"server/internal/errors"
	"server/internal/image"
)

const (
	syncInterval = 10 * time.Minute
	// backfillPause is between two pages of older images.
	backfillPause = 10 * time.Second
	syncMaxDelay  = 6 * time.Hour
	syncTimeout   = 10 * time.Minute
	// syncPoll is how often the runner looks for work.
	syncPoll    = 5 * time.Second
	syncWorkers = 2

	// maxBackfill is how many older images a sync can start with.
	maxBackfill = 1000
	// maxNewPages is how far a sync goes back to find what it missed.
	maxNewPages = 20
	maxAttempts = 5
	// maxOutages ends a run, because the other files would not come either.
	maxOutages  = 3
	maxFileSize = 50 << 20
	retryItems  = 10
	maxWords    = 500 // Characters.
	maxTags     = 30
)

// SyncRequest is what a user chooses for a source.
type SyncRequest struct {
	Enabled bool
	Settings
	// Backfill adds this many of the newest images that are already there. Nil
	// changes nothing for a sync that has started.
	Backfill *int
	// Usual is the visibility if none is chosen, except for a secret source or
	// a private board. Images from there or for there are private.
	Usual access.Visibility
}

// SetSync starts, changes or pauses the sync of a source.
func (s *Service) SetSync(ctx context.Context, userID, sourceID uint, request SyncRequest) (*Sync, error) {
	source, _, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	if request.Target.Visibility == "" {
		if request.Target.Visibility, err = s.syncVisibility(ctx, source, request.Target.BoardID, request.Usual); err != nil {
			return nil, err
		}
	}
	if err := s.checkSettings(ctx, userID, &request.Settings); err != nil {
		return nil, err
	}
	if request.Backfill != nil && (*request.Backfill < 0 || *request.Backfill > maxBackfill) {
		return nil, errors.WrapBadRequest(fmt.Errorf("a sync can add up to %d older images", maxBackfill))
	}

	// A run would go on with the old settings and overwrite the progress.
	end, err := s.syncing.interrupt(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	defer end()
	state, err := s.sources.sync(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if state == nil {
		state = &Sync{SourceID: sourceID}
	}
	if request.Backfill != nil {
		state.Started, state.Backfill, state.Cursor = false, *request.Backfill, ""
		if err := s.sources.forgetUnwanted(ctx, source); err != nil {
			return nil, err
		}
	}
	state.Enabled, state.Settings = request.Enabled, request.Settings
	state.NextAt, state.LastError, state.Failures = time.Now(), "", 0
	return state, s.sources.setSync(ctx, state)
}

// syncVisibility is that of images nobody looked at before they were added.
func (s *Service) syncVisibility(ctx context.Context, source *Source, boardID uint, usual access.Visibility) (access.Visibility, error) {
	if s.Secret(source) {
		return access.Private, nil
	}
	if boardID == 0 {
		return usual, nil
	}
	board, err := s.boards.Get(ctx, boardID, "")
	if err != nil {
		return "", err
	}
	if board.Visibility == access.Private {
		return access.Private, nil
	}
	return usual, nil
}

func (s *Service) checkSettings(ctx context.Context, userID uint, settings *Settings) error {
	target := &settings.Target
	var err error
	if target.Visibility, err = access.Parse(string(target.Visibility)); err != nil {
		return err
	}
	if len(target.Tags) > maxTags || len(settings.Include) > maxWords || len(settings.Exclude) > maxWords || settings.MinSide < 0 {
		return errors.WrapBadRequest(fmt.Errorf("the settings of the sync are too long or not valid"))
	}
	if target.Tags, err = s.sources.existingTags(ctx, target.Tags); err != nil {
		return err
	}
	for i, name := range settings.Formats {
		format, err := image.ParseFormat(name)
		if err != nil {
			return errors.WrapBadRequest(fmt.Errorf("unknown format %q", name))
		}
		settings.Formats[i] = format.String()
	}
	if target.BoardID == 0 {
		return nil
	}
	board, err := s.boards.Get(ctx, target.BoardID, "")
	if err != nil {
		return err
	}
	if board.UserID != userID {
		return errors.ErrPermissionDenied
	}
	if board.Smart() {
		return errors.WrapBadRequest(fmt.Errorf("a smart board collects its images by itself"))
	}
	return nil
}

// Syncs returns the syncs of a user by source.
func (s *Service) Syncs(ctx context.Context, userID uint) (map[uint]*Sync, error) {
	return s.sources.syncs(ctx, userID)
}

// SyncCounts returns how many items of a source were handled, by status.
func (s *Service) SyncCounts(ctx context.Context, userID, sourceID uint) (map[Status]int, error) {
	source, err := s.sources.source(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	return s.sources.counts(ctx, source)
}

// SyncLog returns what a sync did, newest first.
func (s *Service) SyncLog(ctx context.Context, userID, sourceID uint, cursor, limit int) ([]Record, error) {
	source, err := s.sources.source(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	return s.sources.log(ctx, userID, source.Provider, source.Ref, []Status{Saved, Review, Dismissed, Filtered, Failed}, cursor, limit)
}

// runs keeps two runs of one source apart.
type runs struct {
	mu      sync.Mutex
	running map[uint]*run
}

type run struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// begin returns false if the source is taken.
func (r *runs) begin(ctx context.Context, id uint) (_ context.Context, end func(), ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[id] != nil {
		return ctx, nil, false
	}
	if r.running == nil {
		r.running = map[uint]*run{}
	}
	ctx, cancel := context.WithCancel(ctx)
	current := &run{cancel: cancel, done: make(chan struct{})}
	r.running[id] = current
	return ctx, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		cancel()
		delete(r.running, id)
		close(current.done)
	}, true
}

// interrupt stops a run and takes the source.
func (r *runs) interrupt(ctx context.Context, id uint) (end func(), err error) {
	for {
		if _, end, ok := r.begin(ctx, id); ok {
			return end, nil
		}
		r.mu.Lock()
		current := r.running[id]
		r.mu.Unlock()
		if current == nil {
			continue
		}
		current.cancel()
		select {
		case <-current.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// RunSyncs runs all syncs when they are due, until the context ends. It has to
// be in the same process as the live feed, because an account must not be
// connected twice.
func (s *Service) RunSyncs(ctx context.Context) {
	slots := make(chan struct{}, syncWorkers)
	for {
		due, err := s.sources.dueSyncs(ctx, time.Now(), syncWorkers*2)
		if err != nil && ctx.Err() == nil {
			log.Printf("look for syncs: %v", err)
		}
		for _, next := range due {
			select {
			case <-ctx.Done():
				return
			case slots <- struct{}{}:
			}
			go func() {
				defer func() { <-slots }()
				if err := s.RunSync(ctx, next.SourceID); err != nil && ctx.Err() == nil {
					log.Printf("sync source %d: %v", next.SourceID, err)
				}
			}()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(syncPoll):
		}
	}
}

// SyncSoon makes the sync of a source due.
func (s *Service) SyncSoon(ctx context.Context, userID, sourceID uint) error {
	if _, err := s.sources.source(ctx, userID, sourceID); err != nil {
		return err
	}
	return s.sources.updateSync(ctx, sourceID, map[string]any{"next_at": time.Now()})
}

// RunSync runs the sync of a source once, unless it is running. What goes wrong
// with the source is stored for the user and not returned.
func (s *Service) RunSync(ctx context.Context, sourceID uint) error {
	ctx, end, ok := s.syncing.begin(ctx, sourceID)
	if !ok {
		return nil
	}
	defer end()
	state, err := s.sources.sync(ctx, sourceID)
	if err != nil || state == nil || !state.Enabled {
		return err
	}
	var source Source
	if err := s.sources.db.WithContext(ctx).First(&source, sourceID).Error; err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(access.As(ctx, source.UserID), syncTimeout)
	defer cancel()

	err = s.syncSource(ctx, &source, state)
	if stderrors.Is(ctx.Err(), context.Canceled) {
		return nil // The server stops or the user changes something. The next run goes on.
	}
	// The timeout must not keep the result from being stored.
	store, cancelStore := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancelStore()
	now := time.Now()
	changes := map[string]any{"last_at": now, "last_error": "", "failures": 0, "next_at": now.Add(syncInterval)}
	if state.Backfill > 0 {
		changes["next_at"] = now.Add(backfillPause)
	}
	if err != nil {
		failures := state.Failures + 1
		changes["failures"] = failures
		changes["last_error"] = err.Error()
		changes["next_at"] = now.Add(min(syncInterval<<min(failures-1, 10), syncMaxDelay))
		if isGone(err) {
			changes["enabled"] = false // Nothing will change without the user.
		}
	}
	return s.sources.updateSync(store, sourceID, changes)
}

func (s *Service) syncSource(ctx context.Context, source *Source, state *Sync) error {
	_, provider, err := s.open(ctx, source.UserID, source.ID)
	if err != nil {
		return err
	}
	run := &syncRun{service: s, source: source, provider: provider, state: state}
	if !state.Started {
		return run.start(ctx)
	}
	if err := run.newest(ctx); err != nil {
		return err
	}
	if err := run.retry(ctx); err != nil {
		return err
	}
	if state.Backfill > 0 {
		return run.older(ctx)
	}
	return nil
}

type syncRun struct {
	service  *Service
	source   *Source
	provider Provider
	state    *Sync
	// outages counts the files in a row that the source did not send.
	outages int
}

func (r *syncRun) progress(ctx context.Context, backfill int, cursor string) error {
	if cursor == "" {
		backfill = 0 // The source has no older images.
	}
	r.state.Started, r.state.Backfill, r.state.Cursor = true, backfill, cursor
	return r.service.sources.updateSync(ctx, r.source.ID, map[string]any{"started": true, "backfill": backfill, "cursor": cursor})
}

// start reads the newest page for the first time. What is on it and not wanted
// is remembered, so that later runs know where the new images begin.
func (r *syncRun) start(ctx context.Context) error {
	page, err := r.service.reader.refresh(ctx, r.provider, r.source.Ref, "")
	if err != nil {
		return err
	}
	wanted := min(len(page.Items), r.state.Backfill)
	if err := r.add(ctx, page.Items[:wanted]); err != nil {
		return err
	}
	known, err := r.known(ctx, page.Items)
	if err != nil {
		return err
	}
	for i := range page.Items[wanted:] {
		item := &page.Items[wanted+i]
		if known[item.ID] == nil {
			if err := r.record(ctx, item, Record{Status: Older}); err != nil {
				return err
			}
		}
	}
	if err := r.service.sources.markSynced(ctx, r.source, slices.Collect(maps.Keys(known))); err != nil {
		return err
	}
	return r.progress(ctx, r.state.Backfill-wanted, page.Before)
}

// newest adds what was posted since the last run. It goes back page by page
// until something is known. The oldest is added first, so that a run that breaks
// off does not leave a gap behind known items.
func (r *syncRun) newest(ctx context.Context) error {
	var fresh []Item
	before := ""
	read := r.service.reader.refresh // Only the newest page changes.
	for range maxNewPages {
		page, err := read(ctx, r.provider, r.source.Ref, before)
		if err != nil {
			return err
		}
		known, err := r.known(ctx, page.Items)
		if err != nil {
			return err
		}
		for _, item := range page.Items {
			if known[item.ID] == nil {
				fresh = append(fresh, item)
			}
		}
		// Items that the user saved do not tell how far the last run came. A
		// source that was empty before has nothing to stop at.
		synced := slices.ContainsFunc(slices.Collect(maps.Values(known)), func(record *Record) bool { return record.Automatic })
		if synced || page.Before == "" || page.Before == before {
			break
		}
		before, read = page.Before, r.service.reader.page
	}
	return r.add(ctx, fresh)
}

func (r *syncRun) older(ctx context.Context) error {
	page, err := r.service.reader.page(ctx, r.provider, r.source.Ref, r.state.Cursor)
	if err != nil {
		return err
	}
	wanted := min(len(page.Items), r.state.Backfill)
	if err := r.add(ctx, page.Items[:wanted]); err != nil {
		return err
	}
	return r.progress(ctx, r.state.Backfill-wanted, page.Before)
}

// retry tries items again that could not be read.
func (r *syncRun) retry(ctx context.Context) error {
	failed, err := r.service.sources.failed(ctx, r.source, retryItems)
	if err != nil {
		return err
	}
	for _, record := range failed {
		item, err := r.service.reader.current(ctx, r.provider, r.source.Ref, record.ItemID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			record.Attempts++
			record.Reason = err.Error()
			if err := r.service.sources.record(ctx, &record); err != nil {
				return err
			}
			continue
		}
		if err := r.addItem(ctx, item, record.Attempts); err != nil {
			return err
		}
	}
	return nil
}

func (r *syncRun) known(ctx context.Context, items []Item) (map[string]*Record, error) {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return r.service.sources.records(ctx, r.source, ids)
}

// add handles items that are listed newest first.
func (r *syncRun) add(ctx context.Context, items []Item) error {
	known, err := r.known(ctx, items)
	if err != nil {
		return err
	}
	for i := range slices.Backward(items) {
		if known[items[i].ID] != nil {
			continue
		}
		if err := r.addItem(ctx, &items[i], 0); err != nil {
			return err
		}
	}
	return nil
}

func (r *syncRun) record(ctx context.Context, item *Item, record Record) error {
	record.UserID, record.Origin, record.Automatic = r.source.UserID, r.service.origin(r.source, item), true
	return r.service.sources.record(ctx, &record)
}

// addItem records an image that cannot be added, so that it does not hold up
// the others. It only fails if the whole run should stop.
func (r *syncRun) addItem(ctx context.Context, item *Item, attempts int) error {
	outcome, err := r.handle(ctx, item)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		r.outages = 0
		if outcome == nil {
			return nil
		}
		return r.record(ctx, item, *outcome)
	}
	failed := Record{Status: Failed, Reason: err.Error(), Attempts: attempts + 1}
	if stderrors.Is(err, errors.ErrUnsupportedFormat) {
		failed.Attempts = maxAttempts // It will not get better.
	}
	if err := r.record(ctx, item, failed); err != nil {
		return err
	}
	if stderrors.Is(err, errors.ErrUnavailable) {
		if r.outages++; r.outages >= maxOutages {
			return err
		}
	}
	return nil
}

// handle adds an item to the library. It returns what to record, or nil if that
// is done.
func (r *syncRun) handle(ctx context.Context, item *Item) (*Record, error) {
	settings := &r.state.Settings
	if reason := settings.rejectsCaption(item.Caption); reason != "" {
		return &Record{Status: Filtered, Reason: reason}, nil
	}
	// The address of a file may have expired since the page was read.
	var file limitedFile
	if _, err := r.service.reader.send(ctx, r.provider, r.source.Ref, item.ID, false, &file); err != nil {
		return nil, err
	}
	format, data, err := image.ToSupportedFormat(file.Bytes())
	if err != nil {
		return nil, err
	}
	width, height, err := image.GetDimensionsBytes(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	if reason := settings.rejectsFile(format, width, height); reason != "" {
		return &Record{Status: Filtered, Reason: reason}, nil
	}
	if deleted, err := r.service.images.WasDeleted(ctx, r.source.UserID, data); err != nil {
		return nil, err
	} else if deleted {
		return &Record{Status: Dismissed, Reason: ReasonDeleted}, nil
	}

	record := &Record{UserID: r.source.UserID, Origin: r.service.origin(r.source, item), Automatic: true}
	_, err = r.service.addToLibrary(ctx, record, settings.Target, "", format, data, nil)
	var similar *image.DuplicateError
	if stderrors.As(err, &similar) {
		return nil, r.service.askAbout(ctx, record, settings.Target, "", format, width, height, data, similar.Duplicates)
	}
	return nil, err
}

// Reasons that the frontend translates. Failed items have an error message.
const (
	ReasonDeleted = "deleted"
	ReasonSkipped = "skipped"
	ReasonInclude = "include"
	ReasonExclude = "exclude"
	ReasonFormat  = "format"
	ReasonSize    = "size"
)

// limitedFile is a file in memory.
type limitedFile struct{ bytes.Buffer }

func (f *limitedFile) Write(data []byte) (int, error) {
	if f.Len()+len(data) > maxFileSize {
		return 0, fmt.Errorf("%w: the file is larger than %d MB", errors.ErrUnsupportedFormat, maxFileSize>>20)
	}
	return f.Buffer.Write(data)
}

func words(list string) []string {
	var words []string
	for word := range strings.SplitSeq(strings.ToLower(list), ",") {
		if word = strings.TrimSpace(word); word != "" {
			words = append(words, word)
		}
	}
	return words
}

// mentions tells whether a caption has one of the words. It does not have to be
// a whole word, but it has to begin like one.
func mentions(caption string, list []string) bool {
	caption = strings.ToLower(caption)
	return slices.ContainsFunc(list, func(word string) bool {
		for rest, offset := caption, 0; ; {
			i := strings.Index(rest, word)
			if i < 0 {
				return false
			}
			before := []rune(caption[:offset+i])
			if len(before) == 0 || !unicode.IsLetter(before[len(before)-1]) && !unicode.IsNumber(before[len(before)-1]) {
				return true
			}
			offset += i + len(word)
			rest = caption[offset:]
		}
	})
}

func (s *Settings) rejectsCaption(caption string) (reason string) {
	if include := words(s.Include); len(include) > 0 && !mentions(caption, include) {
		return ReasonInclude
	}
	if mentions(caption, words(s.Exclude)) {
		return ReasonExclude
	}
	return ""
}

func (s *Settings) rejectsFile(format image.Format, width, height uint) (reason string) {
	if len(s.Formats) > 0 && !slices.Contains(s.Formats, format.String()) {
		return ReasonFormat
	}
	if int(min(width, height)) < s.MinSide {
		return ReasonSize
	}
	return ""
}

// addToLibrary uploads an image for a sync or a decision, and puts it on the
// board. It returns an image.DuplicateError if the user has to decide.
func (s *Service) addToLibrary(ctx context.Context, record *Record, target Target, name string, format image.Format, data []byte, notDuplicateOf []uint) (*image.ImageMetadata, error) {
	tags, err := s.sources.existingTags(ctx, target.Tags)
	if err != nil {
		return nil, err
	}
	img, _, err := s.save(ctx, record, image.UploadRequest{
		Name: name, Tags: tags, Visibility: target.Visibility, Synced: record.Automatic, NotDuplicateOf: notDuplicateOf,
	}, format, data)
	if err != nil {
		return nil, err
	}
	s.putOnBoard(ctx, record.UserID, target.BoardID, img.ID)
	return img, nil
}

// putOnBoard only logs errors: the image is in the library, and the board may
// have been deleted.
func (s *Service) putOnBoard(ctx context.Context, userID, boardID, imageID uint) {
	if boardID == 0 {
		return
	}
	if _, err := s.boards.AddImage(ctx, boardID, imageID, userID); err != nil && !stderrors.Is(err, errors.ErrAlreadyExists) {
		log.Printf("add synced image %d to board %d: %v", imageID, boardID, err)
	}
}
