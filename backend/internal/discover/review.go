package discover

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"log"

	"server/internal/errors"
	"server/internal/image"

	"gorm.io/gorm"
)

// Decision is what a user wants with an image that looks like another one.
type Decision string

const (
	// Keep adds the image next to the similar ones.
	Keep Decision = "keep"
	// Replace gives the most similar image this file. It keeps everything else.
	Replace Decision = "replace"
	// Skip leaves the image out for good.
	Skip Decision = "skip"
)

// maxAsked is how often other similar images can turn up during one decision.
const maxAsked = 3

func pendingKey(record *Record) string { return fmt.Sprintf("review/%d", record.ID) }

// askAbout puts an image into the inbox of the user.
func (s *Service) askAbout(ctx context.Context, record *Record, target Target, name string, format image.Format, width, height uint, data []byte, duplicates []image.Duplicate) error {
	pending := &Pending{Format: format.String(), Width: width, Height: height, Target: target, Name: name}
	for _, duplicate := range duplicates {
		pending.Similar = append(pending.Similar, Similar{ImageID: duplicate.Image.ID, Score: duplicate.Score})
	}
	record.Status, record.Pending = Review, pending
	// The key of the file needs the ID of the record.
	if err := s.sources.record(ctx, record); err != nil {
		return err
	}
	if err := s.files.Upload(ctx, pendingKey(record), bytes.NewReader(data), format.MIMEType()); err != nil {
		record.Status, record.Pending, record.Attempts = Failed, nil, 1
		record.Reason = fmt.Sprintf("store image for the inbox: %v", err)
		return s.sources.record(ctx, record)
	}
	return nil
}

// folderProvider marks images that were saved in the WebDAV folder. They have no
// source, so their record is only there until the user has decided.
const folderProvider = "folder"

// maxAskedByFolder is how many images can wait, because they do not count as
// uploads yet.
const maxAskedByFolder = 200

// AskAboutFile puts a file from the folder of a user into the inbox. The title is
// what the user called it, and name what the image will be called. It returns the
// duplicate error if too many images wait already.
func (s *Service) AskAboutFile(ctx context.Context, userID uint, title, name string, target Target, format image.Format, data []byte, similar *image.DuplicateError) error {
	if count, err := s.sources.reviewCount(ctx, userID); err != nil {
		return err
	} else if count >= maxAskedByFolder {
		return similar
	}
	width, height, err := image.GetDimensionsBytes(data)
	if err != nil {
		return fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	// By hash, so that the same file only waits once.
	record := &Record{UserID: userID, Origin: Origin{Provider: folderProvider, Ref: folderProvider, ItemID: image.HashBytes(data), Title: title}}
	if err := s.askAbout(ctx, record, target, name, format, width, height, data, similar.Duplicates); err != nil {
		return err
	}
	if record.Status != Review {
		s.forgetFile(ctx, record)
		return stderrors.New(record.Reason)
	}
	return nil
}

func (s *Service) forgetFile(ctx context.Context, record *Record) {
	if err := s.sources.forget(ctx, record); err != nil {
		log.Printf("forget file %d from a folder: %v", record.ID, err)
	}
}

// ReviewItem is an image in the inbox with the images that it looks like.
type ReviewItem struct {
	Record
	Similar []image.Duplicate
}

func (s *Service) Reviews(ctx context.Context, userID uint, cursor, limit int) ([]ReviewItem, error) {
	records, err := s.sources.log(ctx, userID, "", "", []Status{Review}, cursor, limit)
	if err != nil {
		return nil, err
	}
	items := make([]ReviewItem, 0, len(records))
	for _, record := range records {
		item := ReviewItem{Record: record, Similar: []image.Duplicate{}}
		for _, similar := range record.Pending.Similar {
			img, err := s.images.Get(ctx, similar.ImageID)
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				continue // It was deleted since.
			}
			if err != nil {
				return nil, err
			}
			item.Similar = append(item.Similar, image.Duplicate{Image: img, Score: similar.Score})
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) ReviewCount(ctx context.Context, userID uint) (int64, error) {
	return s.sources.reviewCount(ctx, userID)
}

// ReviewFile returns the image that waits for a decision.
func (s *Service) ReviewFile(ctx context.Context, userID, id uint) ([]byte, error) {
	record, err := s.sources.review(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return s.pendingFile(ctx, record)
}

func (s *Service) pendingFile(ctx context.Context, record *Record) ([]byte, error) {
	reader, err := s.files.Download(ctx, pendingKey(record))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

// Decide takes an image out of the inbox. It returns the image that the item
// became, or nil if it was skipped.
func (s *Service) Decide(ctx context.Context, userID, id uint, decision Decision) (*image.ImageMetadata, error) {
	record, err := s.sources.review(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	pending := record.Pending
	var img *image.ImageMetadata
	switch decision {
	case Skip:
		record.Status, record.Reason, record.Pending = Dismissed, ReasonSkipped, nil
		err = s.sources.record(ctx, record)
	case Keep:
		img, err = s.keep(ctx, record, pending)
	case Replace:
		img, err = s.replaceSimilar(ctx, record, pending)
	default:
		err = errors.WrapBadRequest(fmt.Errorf("unknown decision %q", decision))
	}
	if err != nil {
		return nil, err
	}
	if err := s.files.Delete(ctx, pendingKey(record)); err != nil {
		log.Printf("delete the file of decided item %d: %v", id, err)
	}
	if record.Provider == folderProvider {
		s.forgetFile(ctx, record)
	}
	return img, nil
}

func (s *Service) keep(ctx context.Context, record *Record, pending *Pending) (*image.ImageMetadata, error) {
	data, err := s.pendingFile(ctx, record)
	if err != nil {
		return nil, err
	}
	format, err := image.ParseFormat(pending.Format)
	if err != nil {
		return nil, err
	}
	var different []uint
	for _, similar := range pending.Similar {
		different = append(different, similar.ImageID)
	}
	for range maxAsked {
		var img *image.ImageMetadata
		img, err = s.addToLibrary(ctx, record, pending.Target, pending.Name, format, data, different)
		// More similar images may have been added while this one waited.
		var similar *image.DuplicateError
		if !stderrors.As(err, &similar) {
			return img, err
		}
		for _, duplicate := range similar.Duplicates {
			different = append(different, duplicate.Image.ID)
		}
	}
	return nil, err
}

func (s *Service) replaceSimilar(ctx context.Context, record *Record, pending *Pending) (*image.ImageMetadata, error) {
	data, err := s.pendingFile(ctx, record)
	if err != nil {
		return nil, err
	}
	format, err := image.ParseFormat(pending.Format)
	if err != nil {
		return nil, err
	}
	// The similar image may be of somebody else, or deleted since.
	var img *image.ImageMetadata
	err = fmt.Errorf("%w: the similar image was deleted", errors.ErrNotFound)
	for _, similar := range pending.Similar {
		if _, missing := s.images.Get(ctx, similar.ImageID); missing != nil {
			continue
		}
		if img, err = s.images.Replace(ctx, record.UserID, similar.ImageID, format, data); !stderrors.Is(err, errors.ErrPermissionDenied) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	record.Status, record.ImageID, record.Pending = Saved, &img.ID, nil
	if err := s.sources.record(ctx, record); err != nil {
		return nil, err
	}
	s.putOnBoard(ctx, record.UserID, pending.Target.BoardID, img.ID)
	return img, nil
}
