package database

import (
	"log"
	"os"
	"strconv"
	"trimly/pkg/cache"
)

var Redis cache.RedisRepository

func InitRedis() {
	addr := os.Getenv("REDIS_ADDR")
	password := os.Getenv("REDIS_PASSWORD")
	dbStr := os.Getenv("REDIS_DB")

	// Fallback to default values for development
	if addr == "" {
		addr = "localhost:6379"
	}

	var db int
	if dbStr != "" {
		if parsed, err := strconv.Atoi(dbStr); err == nil {
			db = parsed
		}
	}

	// Log connection (without sensitive details)
	log.Printf("Connecting to Redis on %s", addr)

	var err error
	Redis, err = cache.NewRedisRepository(addr, password, db)
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	log.Println("Connected to Redis")
}
