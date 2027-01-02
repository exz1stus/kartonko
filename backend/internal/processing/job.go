package processing

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	EmbeddingJob = "embed_image"
	// RemovalJob deletes the embedding of a deleted image.
	RemovalJob = "remove_embedding"

	Pending   = "pending"
	Running   = "running"
	Ready     = "ready"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Job is stored with the image transaction so committed images always have work queued.
type Job struct {
	ID          uint      `gorm:"primaryKey"`
	ImageID     uint      `gorm:"not null;uniqueIndex:idx_job_image_kind"`
	Kind        string    `gorm:"not null;uniqueIndex:idx_job_image_kind"`
	Status      string    `gorm:"not null;index"`
	Attempts    uint      `gorm:"not null;default:0"`
	AvailableAt time.Time `gorm:"not null;index"`
	LastError   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Queue interface {
	Enqueue(tx *gorm.DB, imageID uint) error
	// Requeue processes an image again. It waits for a job that is running, so
	// whatever tx changes afterwards is what the next run sees.
	Requeue(tx *gorm.DB, imageID uint) error
	// Remove cancels the jobs of deleted images and queues the removal of their
	// embeddings. It waits for a job that is running.
	Remove(tx *gorm.DB, imageIDs []uint) error
}

type GormQueue struct{}

func (GormQueue) Enqueue(tx *gorm.DB, imageID uint) error {
	return tx.Create(&Job{ImageID: imageID, Kind: EmbeddingJob, Status: Pending, AvailableAt: time.Now()}).Error
}

func (GormQueue) Requeue(tx *gorm.DB, imageID uint) error {
	return restart(tx, []Job{{ImageID: imageID, Kind: EmbeddingJob, Status: Pending, AvailableAt: time.Now()}})
}

// restart queues jobs, also those that have run before.
func restart(tx *gorm.DB, jobs []Job) error {
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "image_id"}, {Name: "kind"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "attempts", "available_at", "last_error", "updated_at"}),
	}).CreateInBatches(jobs, 1000).Error
}

func (GormQueue) Remove(tx *gorm.DB, imageIDs []uint) error {
	if len(imageIDs) == 0 {
		return nil
	}
	if err := tx.Model(&Job{}).Where("image_id IN ? AND kind = ?", imageIDs, EmbeddingJob).Update("status", Cancelled).Error; err != nil {
		return err
	}
	jobs := make([]Job, len(imageIDs))
	for i, id := range imageIDs {
		jobs[i] = Job{ImageID: id, Kind: RemovalJob, Status: Pending, AvailableAt: time.Now()}
	}
	return restart(tx, jobs)
}
