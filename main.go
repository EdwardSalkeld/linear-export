package main

import (
	"context"
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	issueID := flag.String("issue-id", "", "Export a single issue by identifier (e.g. BN-123) instead of the default bulk export.")
	flag.Parse()

	// .env is optional: the systemd unit supplies configuration via the
	// environment, so a missing file is not fatal.
	if err := godotenv.Load(); err != nil {
		log.Printf("No .env file loaded (%v); relying on the environment.", err)
	}

	apiKey := os.Getenv("LINEAR_API_KEY")
	if apiKey == "" {
		log.Fatal("LINEAR_API_KEY not set in .env file or environment")
	}

	db := initDB()
	client := NewClient(apiKey)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := runExport(ctx, client, db, *issueID); err != nil {
		log.Fatalf("Linear export failed: %v", err)
	}
}

func initDB() *gorm.DB {
	db, err := gorm.Open(postgres.Open(postgresDSN()), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	return db
}

func postgresDSN() string {
	parts := []string{
		"host=" + envDefault("DB_HOST", "localhost"),
		"port=" + envDefault("DB_PORT", "5432"),
		"user=" + os.Getenv("DB_USER"),
		"dbname=" + os.Getenv("DB_NAME"),
		"sslmode=" + envDefault("DB_SSLMODE", "disable"),
		"TimeZone=UTC",
	}

	// Only include the password when set. An empty "password=" in a
	// keyword/value DSN makes the parser consume the following key (dbname)
	// as the password value, leaving the database name unset. Peer auth over
	// the local socket supplies no password.
	if password := os.Getenv("DB_PASSWORD"); password != "" {
		parts = append(parts, "password="+password)
	}

	return strings.Join(parts, " ")
}

func envDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
