package discover

import (
	"context"
	"time"

	"server/internal/access"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct {
	db *gorm.DB
}

// feedName is empty if the user did not choose one.
func (r *repository) feedName(ctx context.Context, userID uint) (string, error) {
	var feed Feed
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Limit(1).Find(&feed).Error
	return feed.Name, err
}

func (r *repository) setFeedName(ctx context.Context, userID uint, name string) error {
	return r.db.WithContext(ctx).Omit("User").Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&Feed{UserID: userID, Name: name}).Error
}

func (r *repository) sources(ctx context.Context, userID uint) ([]Source, error) {
	var sources []Source
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("id").Find(&sources).Error
	return sources, err
}

// source returns a source only to the user who follows it.
func (r *repository) source(ctx context.Context, userID, id uint) (*Source, error) {
	var source Source
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&source, id).Error; err != nil {
		return nil, err
	}
	return &source, nil
}

func (r *repository) addSource(ctx context.Context, source *Source) error {
	return r.db.WithContext(ctx).Omit("User").Create(source).Error
}

func (r *repository) deleteSource(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&Source{}, id).Error
}

func (r *repository) followers(ctx context.Context, provider, ref string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&Source{}).Where("provider = ? AND ref = ?", provider, ref).Count(&count).Error
	return count, err
}

func (r *repository) deleteRef(ctx context.Context, provider, ref string) error {
	return r.db.WithContext(ctx).Where("provider = ? AND ref = ?", provider, ref).Delete(&Source{}).Error
}

func (r *repository) rename(ctx context.Context, provider, ref, title string) error {
	return r.db.WithContext(ctx).Model(&Source{}).Where("provider = ? AND ref = ?", provider, ref).Update("title", title).Error
}

func (r *repository) setKey(ctx context.Context, provider, ref, key string) error {
	return r.db.WithContext(ctx).Model(&Source{}).Where("provider = ? AND ref = ?", provider, ref).Update("key", key).Error
}

func (r *repository) move(ctx context.Context, provider, from, to string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Record{}).Where("provider = ? AND ref = ?", provider, from).Update("ref", to).Error; err != nil {
			return err
		}
		// The key has to be looked up again.
		return tx.Model(&Source{}).Where("provider = ? AND ref = ?", provider, from).
			Updates(map[string]any{"ref": to, "key": ""}).Error
	})
}

// record stores what became of an item, instead of what was stored before.
func (r *repository) record(ctx context.Context, record *Record) error {
	return r.db.WithContext(ctx).Omit("User", "Image").Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "provider"}, {Name: "ref"}, {Name: "item_id"}},
		DoUpdates: append(clause.AssignmentColumns([]string{
			"title", "url", "caption", "posted_at", "public", "status", "reason", "attempts", "image_id", "pending", "updated_at",
		}), clause.Assignment{Column: clause.Column{Name: "automatic"}, Value: gorm.Expr("discover_items.automatic OR excluded.automatic")}),
	}).Create(record).Error
}

func (r *repository) forget(ctx context.Context, record *Record) error {
	return r.db.WithContext(ctx).Delete(&Record{}, record.ID).Error
}

// markSynced lets a sync count items that the user had handled.
func (r *repository) markSynced(ctx context.Context, source *Source, itemIDs []string) error {
	return r.db.WithContext(ctx).Model(&Record{}).
		Where("user_id = ? AND provider = ? AND ref = ? AND item_id IN ?", source.UserID, source.Provider, source.Ref, itemIDs).
		UpdateColumn("automatic", true).Error
}

// records returns what is known about items, by item ID.
func (r *repository) records(ctx context.Context, source *Source, itemIDs []string) (map[string]*Record, error) {
	var records []Record
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND provider = ? AND ref = ? AND item_id IN ?", source.UserID, source.Provider, source.Ref, itemIDs).
		Find(&records).Error
	known := make(map[string]*Record, len(records))
	for i := range records {
		known[records[i].ItemID] = &records[i]
	}
	return known, err
}

// savedImages returns the IDs of the images that items were saved as. Items
// whose image was deleted count as not saved.
func (r *repository) savedImages(ctx context.Context, source *Source, itemIDs []string) (map[string]uint, error) {
	saved := make(map[string]uint)
	if len(itemIDs) == 0 {
		return saved, nil
	}
	var records []Record
	err := r.db.WithContext(ctx).
		Joins("JOIN image_metadata ON image_metadata.id = discover_items.image_id AND image_metadata.deleted_at IS NULL").
		Where("discover_items.user_id = ? AND discover_items.provider = ? AND discover_items.ref = ? AND discover_items.item_id IN ?",
			source.UserID, source.Provider, source.Ref, itemIDs).
		Find(&records).Error
	for _, record := range records {
		saved[record.ItemID] = *record.ImageID
	}
	return saved, err
}

// forgetUnwanted removes the records of items that other settings may add.
func (r *repository) forgetUnwanted(ctx context.Context, source *Source) error {
	return r.db.WithContext(ctx).
		Where("user_id = ? AND provider = ? AND ref = ? AND status IN ?", source.UserID, source.Provider, source.Ref, []Status{Older, Filtered, Failed}).
		Delete(&Record{}).Error
}

// origins returns where an image came from, as far as the viewer may know.
func (r *repository) origins(ctx context.Context, imageID uint) ([]Record, error) {
	var records []Record
	err := r.db.WithContext(ctx).
		Where("image_id = ? AND (public OR user_id = ?)", imageID, access.From(ctx).UserID).
		Order("COALESCE(posted_at, created_at), id").Find(&records).Error
	return records, err
}

// log returns records of a user with any of the statuses, newest first. An empty
// ref stands for all sources.
func (r *repository) log(ctx context.Context, userID uint, provider, ref string, statuses []Status, cursor, limit int) ([]Record, error) {
	db := r.db.WithContext(ctx).Where("user_id = ? AND status IN ?", userID, statuses)
	if ref != "" {
		db = db.Where("provider = ? AND ref = ? AND automatic", provider, ref)
	}
	var records []Record
	err := db.Order("updated_at DESC, id DESC").Offset(cursor).Limit(limit).Find(&records).Error
	return records, err
}

// counts returns how many items of a source a sync handled, by status.
func (r *repository) counts(ctx context.Context, source *Source) (map[Status]int, error) {
	var rows []struct {
		Status Status
		Count  int
	}
	err := r.db.WithContext(ctx).Model(&Record{}).Select("status, COUNT(*) AS count").
		Where("user_id = ? AND provider = ? AND ref = ? AND automatic", source.UserID, source.Provider, source.Ref).
		Group("status").Scan(&rows).Error
	counts := make(map[Status]int, len(rows))
	for _, row := range rows {
		counts[row.Status] = row.Count
	}
	return counts, err
}

func (r *repository) review(ctx context.Context, userID, id uint) (*Record, error) {
	var record Record
	err := r.db.WithContext(ctx).Where("user_id = ? AND status = ?", userID, Review).First(&record, id).Error
	return &record, err
}

func (r *repository) reviewCount(ctx context.Context, userID uint) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&Record{}).Where("user_id = ? AND status = ?", userID, Review).Count(&count).Error
	return count, err
}

// failed returns items of a source that are worth another try.
func (r *repository) failed(ctx context.Context, source *Source, limit int) ([]Record, error) {
	var records []Record
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND provider = ? AND ref = ? AND status = ? AND automatic AND attempts < ?", source.UserID, source.Provider, source.Ref, Failed, maxAttempts).
		Order("updated_at").Limit(limit).Find(&records).Error
	return records, err
}

// sync returns nil if the source was never synced.
func (r *repository) sync(ctx context.Context, sourceID uint) (*Sync, error) {
	var syncs []Sync
	if err := r.db.WithContext(ctx).Where("source_id = ?", sourceID).Limit(1).Find(&syncs).Error; err != nil || len(syncs) == 0 {
		return nil, err
	}
	return &syncs[0], nil
}

func (r *repository) syncs(ctx context.Context, userID uint) (map[uint]*Sync, error) {
	var syncs []Sync
	err := r.db.WithContext(ctx).Joins("JOIN discover_sources ON discover_sources.id = discover_syncs.source_id AND discover_sources.user_id = ?", userID).
		Find(&syncs).Error
	byID := make(map[uint]*Sync, len(syncs))
	for i := range syncs {
		byID[syncs[i].SourceID] = &syncs[i]
	}
	return byID, err
}

func (r *repository) setSync(ctx context.Context, sync *Sync) error {
	return r.db.WithContext(ctx).Omit("Source").Clauses(clause.OnConflict{UpdateAll: true}).Create(sync).Error
}

// updateSync changes the progress of a sync, but not what the user chose, who may
// be changing it right now.
func (r *repository) updateSync(ctx context.Context, sourceID uint, changes map[string]any) error {
	return r.db.WithContext(ctx).Model(&Sync{}).Where("source_id = ?", sourceID).Updates(changes).Error
}

// dueSyncs returns the syncs that have to run now, with their source.
func (r *repository) dueSyncs(ctx context.Context, now time.Time, limit int) ([]Sync, error) {
	var syncs []Sync
	err := r.db.WithContext(ctx).Preload("Source").Where("enabled AND next_at <= ?", now).Order("next_at").Limit(limit).Find(&syncs).Error
	return syncs, err
}

// existingTags drops the tags that were deleted since they were chosen.
func (r *repository) existingTags(ctx context.Context, names []string) ([]string, error) {
	existing := []string{}
	if len(names) == 0 {
		return existing, nil
	}
	err := r.db.WithContext(ctx).Table("tags").Where("name IN ? AND deleted_at IS NULL", names).Order("name").Pluck("name", &existing).Error
	return existing, err
}
