package redis

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"logistic_bgs/pkg/config"

	"github.com/redis/go-redis/v9"
)

var (
	once     sync.Once
	instance *redis.Client
)

// GetRedisClient returns the singleton Redis client instance
func GetRedisClient(cfg *config.Config) *redis.Client {
	once.Do(func() {
		addr := fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort)
		rdb := redis.NewClient(&redis.Options{
			Addr:         addr,
			Password:     cfg.RedisPassword,
			DB:           cfg.RedisDB,
			DialTimeout:  2 * time.Second,
			ReadTimeout:  2 * time.Second,
			WriteTimeout: 2 * time.Second,
			PoolSize:     20,
			MinIdleConns: 5,
		})

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Printf("[WARN] [Redis] Singleton connection failed to %s: %v. Rate limiter will fallback gracefully.", addr, err)
		} else {
			log.Printf("[INFO] [Redis] Singleton connection established at %s", addr)
		}

		instance = rdb
	})

	return instance
}

// GetClient returns the initialized singleton Redis client instance or initializes with default loaded config.
func GetClient() *redis.Client {
	if instance == nil {
		cfg := config.LoadConfig()
		return GetRedisClient(cfg)
	}
	return instance
}

// CloseGracefully shuts down the singleton Redis client
func CloseGracefully() error {
	if instance != nil {
		return instance.Close()
	}
	return nil
}
