package discover

import (
	"context"
	"log"
	"sync"
	"time"
)

const (
	// keyTimeout is how long the list of sources waits for missing keys.
	keyTimeout = 5 * time.Second
	// keyRetry is when to look again for a key that was not found.
	keyRetry = 10 * time.Minute
)

// keys remembers when a missing key was last looked up.
type keys struct {
	mu    sync.Mutex
	tried map[string]time.Time
}

// due also counts as a try.
func (k *keys) due(source *Source) bool {
	id := source.Provider + "/" + source.Ref
	k.mu.Lock()
	defer k.mu.Unlock()
	if time.Since(k.tried[id]) < keyRetry {
		return false
	}
	k.tried[id] = time.Now()
	return true
}

// fillKeys looks up keys that are missing, such as those of sources from before
// there were keys. Without a key, a source only counts as different from others.
func (s *Service) fillKeys(ctx context.Context, sources []Source) {
	ctx, cancel := context.WithTimeout(ctx, keyTimeout)
	defer cancel()
	var lookups sync.WaitGroup
	for i := range sources {
		source := &sources[i]
		provider, ok := s.providers[source.Provider]
		if !ok || source.Key != "" || !s.keys.due(source) {
			continue
		}
		lookups.Go(func() {
			key, err := provider.Key(ctx, source.Ref)
			if err == nil && key != "" {
				source.Key = key
				err = s.sources.setKey(ctx, source.Provider, source.Ref, key)
			}
			if err != nil {
				log.Printf("look up the key of source %d: %v", source.ID, err)
			}
		})
	}
	lookups.Wait()
}

// SourcesByKey returns the IDs of what a user follows by Provider.Key.
func (s *Service) SourcesByKey(ctx context.Context, userID uint) (map[string]uint, error) {
	sources, err := s.Sources(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]uint, len(sources))
	for _, source := range sources {
		if source.Key != "" && source.DuplicateOf == 0 {
			ids[source.Key] = source.ID
		}
	}
	return ids, nil
}

// markDuplicates chooses one of the sources with the same key. A personal
// provider wins, because it has the original files and old images. Otherwise it
// is the one that was added first.
func (s *Service) markDuplicates(sources []Source) {
	personal := func(source *Source) bool {
		_, ok := s.providers[source.Provider].(Personal)
		return ok
	}
	shown := make(map[string]*Source, len(sources))
	for i := range sources {
		source := &sources[i]
		if best := shown[source.Key]; source.Key != "" && (best == nil || personal(source) && !personal(best)) {
			shown[source.Key] = source
		}
	}
	for i := range sources {
		if best := shown[sources[i].Key]; best != nil && best.ID != sources[i].ID {
			sources[i].DuplicateOf = best.ID
		}
	}
}
