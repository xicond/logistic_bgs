package tasks

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"logistic_bgs/pkg/config"
	pkgRedis "logistic_bgs/pkg/redis"

	"github.com/bep/debounce"
	"github.com/hibiken/asynq"
)

const (
	DebounceDuration = 1800 * time.Millisecond
	BufferSize       = 1000
)

// DebouncedTrackRequest holds the information needed to enqueue a tracking task.
type DebouncedTrackRequest struct {
	ActivityID uint
	AWB        string
}

// CargoTrackDebouncer handles on-demand debounced enqueuing for AWB tracking.
// Combines github.com/bep/debounce, buffered channel, time.AfterFunc, and Redis delayed tasks.
type CargoTrackDebouncer struct {
	mu          sync.Mutex
	debouncers  map[string]func(func())
	timers      map[string]*time.Timer
	bufferChan  chan DebouncedTrackRequest
	asynqClient *asynq.Client
	redisAddr   string
	stopChan    chan struct{}
}

var (
	globalDebouncer *CargoTrackDebouncer
	debouncerOnce   sync.Once
)

// GetCargoTrackDebouncer returns the application-wide debouncer instance.
func GetCargoTrackDebouncer() *CargoTrackDebouncer {
	debouncerOnce.Do(func() {
		cfg := config.LoadConfig()
		redisAddr := fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort)
		if redisAddr == ":" || redisAddr == "localhost:" {
			redisAddr = "localhost:6379"
		}

		opt := asynq.RedisClientOpt{
			Addr:     redisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		}

		client := asynq.NewClient(opt)

		globalDebouncer = &CargoTrackDebouncer{
			debouncers:  make(map[string]func(func())),
			timers:      make(map[string]*time.Timer),
			bufferChan:  make(chan DebouncedTrackRequest, BufferSize),
			asynqClient: client,
			redisAddr:   redisAddr,
			stopChan:    make(chan struct{}),
		}

		// Start background channel consumer
		go globalDebouncer.startDispatcher()
		log.Printf("[INFO] [Debouncer] CargoTrackDebouncer initialized (Redis: %s, debounce: %v)", redisAddr, DebounceDuration)
	})

	return globalDebouncer
}

// Trigger schedules an AWB tracking crawl with 1800ms debounce ("hit and run").
// If multiple triggers occur for the same ActivityID + AWB within 1800ms, only the last one executes.
func (d *CargoTrackDebouncer) Trigger(activityID uint, awb string) {
	if awb == "" {
		return
	}

	key := fmt.Sprintf("%d:%s", activityID, awb)

	d.mu.Lock()
	fn, exists := d.debouncers[key]
	if !exists {
		fn = debounce.New(DebounceDuration)
		d.debouncers[key] = fn
	}

	// Also maintain time.AfterFunc timer for backup tracking lifecycle
	if existingTimer, ok := d.timers[key]; ok && existingTimer != nil {
		existingTimer.Stop()
	}

	d.timers[key] = time.AfterFunc(DebounceDuration, func() {
		d.mu.Lock()
		delete(d.timers, key)
		delete(d.debouncers, key)
		d.mu.Unlock()
	})
	d.mu.Unlock()

	// Execute through bep/debounce
	fn(func() {
		select {
		case d.bufferChan <- DebouncedTrackRequest{ActivityID: activityID, AWB: awb}:
		default:
			log.Printf("[WARN] [Debouncer] Buffer channel full, dropping track request for AWB: %s", awb)
		}
	})
}

// startDispatcher processes requests from the buffered channel and enqueues to Redis Asynq.
func (d *CargoTrackDebouncer) startDispatcher() {
	for {
		select {
		case <-d.stopChan:
			return
		case req := <-d.bufferChan:
			d.enqueueToRedis(req)
		}
	}
}

// enqueueToRedis checks Redis debounce key and enqueues to Asynq with delayed task option.
func (d *CargoTrackDebouncer) enqueueToRedis(req DebouncedTrackRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Distributed Redis debounce check: ensure we don't spam redis across multiple cluster nodes
	rdb := pkgRedis.GetClient()
	if rdb != nil && pkgRedis.IsAvailable() {
		redisKey := fmt.Sprintf("cargo:debounce:%s", req.AWB)
		// SetNX with 1800ms TTL
		set, err := rdb.SetNX(ctx, redisKey, req.ActivityID, DebounceDuration).Result()
		if err == nil && !set {
			log.Printf("[INFO] [Debouncer] AWB %s already in flight within debounce window, skipping duplicate", req.AWB)
			return
		}
	}

	task := NewCargoTrackTask(req.AWB, req.ActivityID)

	// Enqueue to Redis Asynq with delayed task
	info, err := d.asynqClient.EnqueueContext(
		ctx,
		task,
		asynq.ProcessIn(DebounceDuration),
		asynq.MaxRetry(3),
		asynq.Timeout(30*time.Second),
	)

	if err != nil {
		log.Printf("[ERROR] [Debouncer] Failed to enqueue cargo track task for AWB %s: %v", req.AWB, err)
		return
	}

	log.Printf("[INFO] [Debouncer] Enqueued cargo track task: ID=%s Queue=%s AWB=%s (activity_id=%d, scheduled_in=%v)",
		info.ID, info.Queue, req.AWB, req.ActivityID, DebounceDuration)
}

// Close gracefully closes the Asynq client and stops the dispatcher.
func (d *CargoTrackDebouncer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	select {
	case <-d.stopChan:
	default:
		close(d.stopChan)
	}

	if d.asynqClient != nil {
		return d.asynqClient.Close()
	}
	return nil
}
