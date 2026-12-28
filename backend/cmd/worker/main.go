package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"server/internal/access"
	"server/internal/database"
	embedding "server/internal/embedding"
	"server/internal/image"
	"server/internal/processing"
	"server/internal/storage"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx = access.System(ctx)
	db := database.MustInitPostgreDB()
	images := image.NewImageRepository(db)
	files := storage.MustInitGarageClient()
	objects := image.NewObjectService(files, images)
	embedder := embedding.NewEmbeddingsService(objects, embedding.NewHTTPEmbeddingClientWithTimeout(2*time.Minute))
	go func() {
		if err := image.BackfillPerceptualHashes(ctx, images, objects); err != nil && ctx.Err() == nil {
			log.Printf("backfill perceptual hashes: %v", err)
		}
	}()
	go func() {
		if err := image.BackfillFileSizes(ctx, images, files); err != nil && ctx.Err() == nil {
			log.Printf("backfill file sizes: %v", err)
		}
	}()
	log.Println("embedding worker started")
	if err := processing.NewWorker(db, objects, embedder).Run(ctx); err != nil {
		log.Fatal(err)
	}
}
