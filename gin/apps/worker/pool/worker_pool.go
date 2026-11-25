package pool

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/worker/crawler"
	"logistic_bgs/pkg/database"

	"gorm.io/gorm"
)

const (
	// WorkerConcurrency is the maximum number of concurrent coroutines crawling AWBs
	WorkerConcurrency = 5
	// JobQueueCapacity is the buffer size of the channel job queue
	JobQueueCapacity = 100
)

// CrawlJob represents a unit of work submitted from Asynq to the channel worker pool.
type CrawlJob struct {
	ActivityID uint
	AWB        string
	ResultChan chan error
}

// WorkerPool manages channel-based worker coroutines for crawling carrier AWBs.
type WorkerPool struct {
	dbInstance *database.DBInstance
	jobQueue   chan *CrawlJob
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
}

// NewWorkerPool initializes the channel-based worker pool with 5 concurrent coroutines.
func NewWorkerPool(dbInstance *database.DBInstance) *WorkerPool {
	ctx, cancel := context.WithCancel(context.Background())
	wp := &WorkerPool{
		dbInstance: dbInstance,
		jobQueue:   make(chan *CrawlJob, JobQueueCapacity),
		ctx:        ctx,
		cancel:     cancel,
	}

	// Spawn exactly 5 worker coroutines
	for i := 1; i <= WorkerConcurrency; i++ {
		wp.wg.Add(1)
		go wp.worker(i)
	}

	log.Printf("[INFO] [WorkerPool] Initialized channel-based worker pool with %d concurrent coroutines", WorkerConcurrency)
	return wp
}

// Submit sends a CrawlJob to the worker pool and awaits execution or context cancellation.
func (wp *WorkerPool) Submit(ctx context.Context, activityID uint, awb string) error {
	job := &CrawlJob{
		ActivityID: activityID,
		AWB:        awb,
		ResultChan: make(chan error, 1),
	}

	select {
	case wp.jobQueue <- job:
	case <-ctx.Done():
		return ctx.Err()
	case <-wp.ctx.Done():
		return errors.New("worker pool shutting down")
	}

	select {
	case err := <-job.ResultChan:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// worker runs as one of the 5 concurrent coroutines reading from the job channel.
func (wp *WorkerPool) worker(workerID int) {
	defer wp.wg.Done()
	log.Printf("[DEBUG] [WorkerPool] Coroutine worker #%d started", workerID)

	for {
		select {
		case <-wp.ctx.Done():
			log.Printf("[DEBUG] [WorkerPool] Coroutine worker #%d exiting", workerID)
			return
		case job, ok := <-wp.jobQueue:
			if !ok {
				return
			}
			err := wp.processJob(workerID, job)
			if job.ResultChan != nil {
				job.ResultChan <- err
			}
		}
	}
}

// processJob executes the business logic for a single AWB crawl job.
func (wp *WorkerPool) processJob(workerID int, job *CrawlJob) error {
	ctx, cancel := context.WithTimeout(wp.ctx, 25*time.Second)
	defer cancel()

	// 1. Fetch activity from DB (using Unscoped to inspect deleted_at status)
	var act models.Activity
	var err error

	if job.ActivityID > 0 {
		err = wp.dbInstance.DB.WithContext(ctx).Unscoped().First(&act, "id = ?", job.ActivityID).Error
	} else if job.AWB != "" {
		err = wp.dbInstance.DB.WithContext(ctx).Unscoped().Where("awbsmu ILIKE ?", "%"+job.AWB+"%").First(&act).Error
	} else {
		return errors.New("neither activity_id nor awb specified in crawl job")
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("[WARN] [WorkerPool #%d] Activity not found (id=%d, awb=%s), skipping", workerID, job.ActivityID, job.AWB)
			return nil
		}
		return fmt.Errorf("failed to fetch activity: %w", err)
	}

	// 2. User Requirement: "Jika saat execute queue, activity sudah deleted, skip."
	if act.DeletedAt.Valid {
		log.Printf("[INFO] [WorkerPool #%d] Activity %d (AWB: %s) is deleted (deleted_at: %v), skipping crawl execution",
			workerID, act.ID, job.AWB, act.DeletedAt.Time)
		return nil
	}

	// 3. Resolve appropriate carrier crawler
	c, err := crawler.GetCrawler(job.AWB)
	if err != nil {
		log.Printf("[WARN] [WorkerPool #%d] No crawler for AWB %s: %v", workerID, job.AWB, err)
		return nil
	}

	log.Printf("[INFO] [WorkerPool #%d] Crawling %s for AWB %s (activity_id=%d)...", workerID, c.CarrierName(), job.AWB, act.ID)

	// 4. Execute carrier crawl to extract gross weight
	grossWeight, err := c.Crawl(ctx, job.AWB)
	if err != nil {
		log.Printf("[WARN] [WorkerPool #%d] Crawl failed for AWB %s (%s): %v", workerID, job.AWB, c.CarrierName(), err)
		return err
	}

	if grossWeight <= 0 {
		log.Printf("[WARN] [WorkerPool #%d] Non-positive gross weight (%.2f) returned for AWB %s, skipping DB update", workerID, grossWeight, job.AWB)
		return nil
	}

	// 5. Replace original gross weight in database
	oldGross := act.WeightGross
	updates := map[string]interface{}{
		"weight_gross": grossWeight,
		"modified_at":  time.Now(),
		"modified_by":  "crawler:auto",
	}

	if err := wp.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Where("id = ?", act.ID).Updates(updates).Error; err != nil {
		return fmt.Errorf("failed to update activity %d with gross weight %.2f: %w", act.ID, grossWeight, err)
	}

	log.Printf("[INFO] [WorkerPool #%d] [SUCCESS] Replaced gross weight for Activity %d (AWB: %s, %s): %.2f -> %.2f kg",
		workerID, act.ID, job.AWB, c.CarrierName(), oldGross, grossWeight)

	return nil
}

// Stop gracefully shuts down the worker pool.
func (wp *WorkerPool) Stop() {
	wp.cancel()
	close(wp.jobQueue)
	wp.wg.Wait()
	log.Printf("[INFO] [WorkerPool] All %d coroutine workers stopped", WorkerConcurrency)
}
