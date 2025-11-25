package main

import (
	"flag"
	"log"
	"os"

	"github.com/johansglock/npm-mirror/internal/api"
	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/storage"
)

func main() {
	// Parse flags
	addr := flag.String("addr", ":4000", "HTTP server address")
	baseURL := flag.String("base-url", "http://localhost:4000", "Base URL for package URLs")

	// Database flags
	dbHost := flag.String("db-host", getEnv("DB_HOST", "localhost"), "Database host")
	dbPort := flag.Int("db-port", 3306, "Database port")
	dbUser := flag.String("db-user", getEnv("DB_USER", "root"), "Database user")
	dbPass := flag.String("db-password", getEnv("DB_PASSWORD", ""), "Database password")
	dbName := flag.String("db-name", getEnv("DB_NAME", "npm_mirror"), "Database name")

	// S3 flags
	s3Endpoint := flag.String("s3-endpoint", getEnv("S3_ENDPOINT", "http://localhost:9000"), "S3 endpoint (use for MinIO)")
	s3Region := flag.String("s3-region", getEnv("S3_REGION", "us-east-1"), "S3 region")
	s3Bucket := flag.String("s3-bucket", getEnv("S3_BUCKET", "npm-mirror"), "S3 bucket name")
	s3AccessKey := flag.String("s3-access-key", getEnv("S3_ACCESS_KEY", "minioadmin"), "S3 access key")
	s3SecretKey := flag.String("s3-secret-key", getEnv("S3_SECRET_KEY", "minioadmin"), "S3 secret key")
	s3PathStyle := flag.Bool("s3-path-style", true, "Use path-style S3 URLs (required for MinIO)")

	flag.Parse()

	// Connect to database
	db, err := database.New(database.Config{
		Host:     *dbHost,
		Port:     *dbPort,
		User:     *dbUser,
		Password: *dbPass,
		Database: *dbName,
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	log.Println("Connected to database")

	// Create S3 storage client
	s3Storage, err := storage.NewS3Storage(storage.S3Config{
		Endpoint:        *s3Endpoint,
		Region:          *s3Region,
		Bucket:          *s3Bucket,
		AccessKeyID:     *s3AccessKey,
		SecretAccessKey: *s3SecretKey,
		UsePathStyle:    *s3PathStyle,
	})
	if err != nil {
		log.Fatalf("Failed to create S3 storage: %v", err)
	}

	log.Println("Connected to S3 storage")

	// Create repository
	repo := database.NewPackageRepository(db)

	// Create and start server
	server := api.NewServer(repo, s3Storage, *baseURL)

	log.Printf("Starting npm registry server at %s", *addr)
	log.Printf("Base URL: %s", *baseURL)

	if err := server.ListenAndServe(*addr); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
