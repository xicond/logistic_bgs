package pool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/worker/crawler"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/tasks"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	// WorkerConcurrency is the maximum number of concurrent coroutines crawling AWBs
	WorkerConcurrency = 5
	// JobQueueCapacity is the buffer size of the channel job queue
	JobQueueCapacity = 100
)

// CrawlFunc resolves a carrier crawler and returns the carrier name and gross weight in kg for an AWB.
type CrawlFunc func(ctx context.Context, awb string) (carrierName string, grossWeight float64, err error)

// CrawlJob represents a unit of work submitted from Asynq to the channel worker pool.
type CrawlJob struct {
	ActivityID         uint
	ActivityIDs        []uint
	AWB                string
	IsMultiInstruction bool
	ResultChan         chan error
}

// WorkerPool manages channel-based worker coroutines for crawling carrier AWBs.
type WorkerPool struct {
	dbInstance *database.DBInstance
	jobQueue   chan *CrawlJob
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
	crawlFn    CrawlFunc
}

type awbNotesPayload struct {
	Total string              `json:"total"`
	Items []map[string]string `json:"items"`
}

func defaultCrawlFunc(ctx context.Context, awb string) (string, float64, error) {
	c, err := crawler.GetCrawler(awb)
	if err != nil {
		return "", 0, err
	}
	grossWeight, err := c.Crawl(ctx, awb)
	if err != nil {
		return c.CarrierName(), 0, err
	}
	return c.CarrierName(), grossWeight, nil
}

// NewWorkerPool initializes the channel-based worker pool with 5 concurrent coroutines.
func NewWorkerPool(dbInstance *database.DBInstance) *WorkerPool {
	ctx, cancel := context.WithCancel(context.Background())
	wp := &WorkerPool{
		dbInstance: dbInstance,
		jobQueue:   make(chan *CrawlJob, JobQueueCapacity),
		ctx:        ctx,
		cancel:     cancel,
		crawlFn:    defaultCrawlFunc,
	}

	// Spawn exactly 5 worker coroutines
	for i := 1; i <= WorkerConcurrency; i++ {
		wp.wg.Add(1)
		go wp.worker(i)
	}

	log.Printf("[INFO] [WorkerPool] Initialized channel-based worker pool with %d concurrent coroutines", WorkerConcurrency)
	return wp
}

// Submit sends a single-activity CrawlJob to the worker pool and awaits execution or context cancellation.
func (wp *WorkerPool) Submit(ctx context.Context, activityID uint, awb string) error {
	return wp.SubmitPayload(ctx, tasks.CargoTrackPayload{
		ActivityID: activityID,
		AWB:        awb,
	})
}

// SubmitPayload sends a CargoTrackPayload job to the worker pool and awaits execution or context cancellation.
func (wp *WorkerPool) SubmitPayload(ctx context.Context, payload tasks.CargoTrackPayload) error {
	job := &CrawlJob{
		ActivityID:         payload.ActivityID,
		ActivityIDs:        payload.ActivityIDs,
		AWB:                payload.AWB,
		IsMultiInstruction: payload.IsMultiInstruction,
		ResultChan:         make(chan error, 1),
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

	if job.IsMultiInstruction || len(job.ActivityIDs) > 1 {
		return wp.processMultiInstructionJob(ctx, workerID, job)
	}

	// 1. Fetch activity from DB (using Unscoped to inspect deleted_at status)
	var act models.Activity
	var err error

	targetID := job.ActivityID
	if targetID == 0 && len(job.ActivityIDs) == 1 {
		targetID = job.ActivityIDs[0]
	}

	if targetID > 0 {
		err = wp.dbInstance.DB.WithContext(ctx).Unscoped().First(&act, "id = ?", targetID).Error
	} else if job.AWB != "" {
		err = wp.dbInstance.DB.WithContext(ctx).Unscoped().Where("LOWER(awbsmu) LIKE LOWER(?)", "%"+job.AWB+"%").First(&act).Error
	} else {
		return errors.New("neither activity_id nor awb specified in crawl job")
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("[WARN] [WorkerPool #%d] Activity not found (id=%d, awb=%s), skipping", workerID, targetID, job.AWB)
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

	// 3. Resolve appropriate carrier crawler and execute crawl
	log.Printf("[INFO] [WorkerPool #%d] Crawling AWB %s (activity_id=%d)...", workerID, job.AWB, act.ID)
	carrierName, grossWeight, err := wp.crawlFn(ctx, job.AWB)
	if err != nil {
		if carrierName == "" {
			log.Printf("[WARN] [WorkerPool #%d] No crawler for AWB %s: %v", workerID, job.AWB, err)
			return nil
		}
		log.Printf("[WARN] [WorkerPool #%d] Crawl failed for AWB %s (%s): %v", workerID, job.AWB, carrierName, err)
		return err
	}

	if grossWeight <= 0 {
		log.Printf("[WARN] [WorkerPool #%d] Non-positive gross weight (%.2f) returned for AWB %s, skipping DB update", workerID, grossWeight, job.AWB)
		return nil
	}

	// 4. Replace original gross weight in database and clear awb_notes
	oldGross := act.WeightGross
	updates := map[string]interface{}{
		"weight_gross": grossWeight,
		"awb_notes":    nil,
		"modified_at":  time.Now(),
		"modified_by":  "crawler:auto",
	}

	if err := wp.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Where("id = ?", act.ID).Updates(updates).Error; err != nil {
		return fmt.Errorf("failed to update activity %d with gross weight %.2f: %w", act.ID, grossWeight, err)
	}

	log.Printf("[INFO] [WorkerPool #%d] [SUCCESS] Replaced gross weight for Activity %d (AWB: %s, %s): %.2f -> %.2f kg",
		workerID, act.ID, job.AWB, carrierName, oldGross, grossWeight)

	return nil
}

// processMultiInstructionJob handles AWBs shared across multiple instructions:
// it crawls the airline total weight once and writes awb_notes across all active instructions
// without replacing weight_gross.
func (wp *WorkerPool) processMultiInstructionJob(ctx context.Context, workerID int, job *CrawlJob) error {
	var acts []models.Activity
	query := wp.dbInstance.DB.WithContext(ctx).Unscoped().Order("id ASC")
	if len(job.ActivityIDs) > 0 {
		query = query.Where("id IN ?", job.ActivityIDs)
	} else if job.AWB != "" {
		query = query.Where("LOWER(awbsmu) LIKE LOWER(?)", "%"+job.AWB+"%")
	} else {
		return errors.New("neither activity_ids nor awb specified in multi-instruction crawl job")
	}

	if err := query.Find(&acts).Error; err != nil {
		return fmt.Errorf("failed to fetch activities for multi-instruction AWB %s: %w", job.AWB, err)
	}

	activeActs := make([]models.Activity, 0, len(acts))
	activeIDs := make([]uint, 0, len(acts))
	for _, a := range acts {
		if !a.DeletedAt.Valid {
			activeActs = append(activeActs, a)
			activeIDs = append(activeIDs, a.ID)
		}
	}

	if len(activeActs) == 0 {
		log.Printf("[INFO] [WorkerPool #%d] All activities for multi-instruction AWB %s are deleted or missing, skipping", workerID, job.AWB)
		return nil
	}

	log.Printf("[INFO] [WorkerPool #%d] Crawling multi-instruction AWB %s (%d activities)...", workerID, job.AWB, len(activeActs))
	carrierName, grossWeight, err := wp.crawlFn(ctx, job.AWB)
	if err != nil {
		if carrierName == "" {
			log.Printf("[WARN] [WorkerPool #%d] No crawler for AWB %s: %v", workerID, job.AWB, err)
			return nil
		}
		log.Printf("[WARN] [WorkerPool #%d] Crawl failed for multi-instruction AWB %s (%s): %v", workerID, job.AWB, carrierName, err)
		return err
	}

	if grossWeight <= 0 {
		log.Printf("[WARN] [WorkerPool #%d] Non-positive gross weight (%.2f) returned for multi-instruction AWB %s, skipping DB update", workerID, grossWeight, job.AWB)
		return nil
	}

	items := make([]map[string]string, 0, len(activeActs))
	for _, a := range activeActs {
		weightKg := a.WeightGross
		if a.UoM != nil && (*a.UoM == models.ActivityUoMGram || strings.EqualFold(string(*a.UoM), "gram")) {
			weightKg = weightKg / 1000.0
		}
		items = append(items, map[string]string{
			a.InstructionNo: fmt.Sprintf("%.3f", weightKg),
		})
	}

	notesPayload := awbNotesPayload{
		Total: fmt.Sprintf("%.3f", grossWeight),
		Items: items,
	}
	notesBytes, err := json.Marshal(notesPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal awb_notes for AWB %s: %w", job.AWB, err)
	}

	updates := map[string]interface{}{
		"awb_notes":   datatypes.JSON(notesBytes),
		"modified_at": time.Now(),
		"modified_by": "crawler:auto",
	}

	if err := wp.dbInstance.DB.WithContext(ctx).Model(&models.Activity{}).Where("id IN ?", activeIDs).Updates(updates).Error; err != nil {
		return fmt.Errorf("failed to update awb_notes for AWB %s (ids=%v): %w", job.AWB, activeIDs, err)
	}

	log.Printf("[INFO] [WorkerPool #%d] [SUCCESS] Updated awb_notes for %d activities sharing AWB %s (%s): total=%.3f kg",
		workerID, len(activeIDs), job.AWB, carrierName, grossWeight)

	return nil
}

// Stop gracefully shuts down the worker pool.
func (wp *WorkerPool) Stop() {
	wp.cancel()
	close(wp.jobQueue)
	wp.wg.Wait()
	log.Printf("[INFO] [WorkerPool] All %d coroutine workers stopped", WorkerConcurrency)
}
