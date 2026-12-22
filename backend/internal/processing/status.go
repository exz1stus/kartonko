package processing

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StatusReader looks up the processing job of an image.
type StatusReader interface {
	Get(ctx context.Context, imageID uint) (*Job, error)
}

type GormStatusReader struct {
	DB *gorm.DB
}

// Get returns gorm.ErrRecordNotFound for images that never had a job.
func (r GormStatusReader) Get(ctx context.Context, imageID uint) (*Job, error) {
	db := r.DB.WithContext(ctx)

	var job Job
	if err := db.Where("image_id = ? AND kind = ?", imageID, EmbeddingJob).Take(&job).Error; err != nil {
		return nil, err
	}
	if job.Status != Pending && job.Status != Failed {
		return &job, nil
	}

	// The worker sets Running inside the transaction it holds while working, so
	// other connections never read that value. Its row lock is what they can see.
	var unlocked []uint
	if err := db.Model(&Job{}).
		Clauses(clause.Locking{Strength: "KEY SHARE", Options: "SKIP LOCKED"}).
		Where("id = ?", job.ID).Pluck("id", &unlocked).Error; err != nil {
		return nil, err
	}
	if len(unlocked) == 0 {
		job.Status = Running
	}
	return &job, nil
}
