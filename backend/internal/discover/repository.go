package discover

import (
	"context"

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
		if err := tx.Model(&Save{}).Where("provider = ? AND ref = ?", provider, from).Update("ref", to).Error; err != nil {
			return err
		}
		// The key has to be looked up again.
		return tx.Model(&Source{}).Where("provider = ? AND ref = ?", provider, from).
			Updates(map[string]any{"ref": to, "key": ""}).Error
	})
}

func (r *repository) addSave(ctx context.Context, save *Save) error {
	return r.db.WithContext(ctx).Omit("Image").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "provider"}, {Name: "ref"}, {Name: "item_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"image_id", "created_at"}),
	}).Create(save).Error
}

// savedImages returns the IDs of the images that items were saved as. Items
// whose image was deleted count as not saved.
func (r *repository) savedImages(ctx context.Context, provider, ref string, itemIDs []string) (map[string]uint, error) {
	saved := make(map[string]uint)
	if len(itemIDs) == 0 {
		return saved, nil
	}
	var saves []Save
	err := r.db.WithContext(ctx).
		Joins("JOIN image_metadata ON image_metadata.id = discover_saves.image_id AND image_metadata.deleted_at IS NULL").
		Where("discover_saves.provider = ? AND discover_saves.ref = ? AND discover_saves.item_id IN ?", provider, ref, itemIDs).
		Find(&saves).Error
	for _, save := range saves {
		saved[save.ItemID] = save.ImageID
	}
	return saved, err
}
