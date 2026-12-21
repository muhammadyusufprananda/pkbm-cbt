package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/db"
)

func main() {
	direction := flag.String("dir", "up", "migration direction: up, down, reset, status")
	migrationsPath := flag.String("path", "./migrations", "path to sql migrations")
	flag.Parse()

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.RunMigrations(ctx, cfg.DatabaseURL, *migrationsPath, *direction); err != nil {
		log.Printf("migration (%s) failed: %v", *direction, err)
		os.Exit(1)
	}
	log.Printf("migration (%s) completed successfully", *direction)
}
