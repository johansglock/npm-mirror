package main

import (
	"fmt"
	"log"

	"github.com/johansglock/npm-mirror/internal/storage"
)

func main() {
	// Create S3 storage client
	s3Storage, err := storage.NewS3Storage(storage.S3Config{
		Endpoint:        "http://localhost:9000",
		Region:          "us-east-1",
		Bucket:          "npm-mirror",
		AccessKeyID:     "minioadmin",
		SecretAccessKey: "minioadmin",
		UsePathStyle:    true,
	})
	if err != nil {
		log.Fatalf("Failed to create S3 storage: %v", err)
	}

	fmt.Println("S3 client created successfully")
	fmt.Println("Bucket 'npm-mirror' is ready (created automatically if needed)")
}
