package main

import (
	"flag"
	"fmt"
	"log"
	"sync"

	"github.com/johansglock/npm-mirror/internal/config"
	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/storage"
	pkgsync "github.com/johansglock/npm-mirror/internal/sync"
)

func handleSyncConfig(cmd *flag.FlagSet, configFile, category string, syncDeps bool,
	dbHost string, dbPort int, dbUser, dbPass, dbName string,
	s3Endpoint, s3Region, s3Bucket, s3AccessKey, s3SecretKey string, s3PathStyle bool) {

	// Load configuration
	log.Printf("Loading configuration from: %s", configFile)
	cfg, err := config.LoadConfig(configFile)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Filter packages if category specified
	packages := cfg.Packages
	if category != "" {
		packages = cfg.FilterByCategory(category)
		if len(packages) == 0 {
			log.Fatalf("No packages found for category: %s", category)
		}
		log.Printf("Syncing category '%s': %d packages", category, len(packages))
	} else {
		log.Printf("Syncing %d packages from config", len(packages))
	}

	// Connect to database
	db, err := database.New(database.Config{
		Host:     dbHost,
		Port:     dbPort,
		User:     dbUser,
		Password: dbPass,
		Database: dbName,
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	log.Println("Connected to database")

	// Create S3 storage
	s3Storage, err := storage.NewS3Storage(storage.S3Config{
		Endpoint:        s3Endpoint,
		Region:          s3Region,
		Bucket:          s3Bucket,
		AccessKeyID:     s3AccessKey,
		SecretAccessKey: s3SecretKey,
		UsePathStyle:    s3PathStyle,
	})
	if err != nil {
		log.Fatalf("Failed to create S3 storage: %v", err)
	}

	log.Println("Connected to S3 storage")

	// Create repository
	repo := database.NewPackageRepository(db)

	// Statistics
	var (
		totalPackages   int
		totalVersions   int
		successCount    int
		skipCount       int
		errorCount      int
		mu              sync.Mutex
	)

	// Create work queue
	type workItem struct {
		packageName string
		version     string
		minAgeDays  int
	}

	workChan := make(chan workItem, cfg.Global.Concurrency*2)
	var wg sync.WaitGroup

	// Start workers
	for i := 0; i < cfg.Global.Concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			// Create syncer for this worker
			syncer := pkgsync.NewSyncer(pkgsync.Config{
				NPMRegistryURL: cfg.Global.Registry,
				MinAgeDays:     0, // Will be set per-package
				S3Bucket:       s3Bucket,
				SyncDeps:       syncDeps,
			}, repo, s3Storage)

			for item := range workChan {
				log.Printf("[Worker %d] Syncing %s@%s", workerID, item.packageName, item.version)

				// Temporarily set min age for this package
				syncer.SetMinAgeDays(item.minAgeDays)

				err := syncer.SyncPackage(item.packageName, item.version)

				mu.Lock()
				if err != nil {
					log.Printf("[Worker %d] Failed to sync %s@%s: %v", workerID, item.packageName, item.version, err)
					errorCount++
				} else {
					successCount++
				}
				mu.Unlock()
			}
		}(i)
	}

	// Queue work items
	for _, pkg := range packages {
		totalPackages++
		minAgeDays := pkg.GetMinAgeDays(cfg.Global.MinAgeDays)

		versions, syncAll := pkg.GetVersions()

		if syncAll {
			// Sync all versions
			log.Printf("Queuing all versions of %s (min age: %d days)", pkg.Name, minAgeDays)

			// Get package metadata to find all versions
			npmClient := pkgsync.NewNPMClient(cfg.Global.Registry)
			metadata, err := npmClient.GetPackageMetadata(pkg.Name)
			if err != nil {
				log.Printf("Failed to get metadata for %s: %v", pkg.Name, err)
				mu.Lock()
				errorCount++
				mu.Unlock()
				continue
			}

			for version := range metadata.Versions {
				totalVersions++
				workChan <- workItem{
					packageName: pkg.Name,
					version:     version,
					minAgeDays:  minAgeDays,
				}
			}
		} else {
			// Sync specific versions
			for _, version := range versions {
				totalVersions++
				log.Printf("Queuing %s@%s (min age: %d days)", pkg.Name, version, minAgeDays)
				workChan <- workItem{
					packageName: pkg.Name,
					version:     version,
					minAgeDays:  minAgeDays,
				}
			}
		}
	}

	// Close work channel and wait for workers
	close(workChan)
	wg.Wait()

	// Print summary
	fmt.Println("\n=== Sync Summary ===")
	fmt.Printf("Total packages:  %d\n", totalPackages)
	fmt.Printf("Total versions:  %d\n", totalVersions)
	fmt.Printf("Successful:      %d\n", successCount)
	fmt.Printf("Skipped:         %d\n", skipCount)
	fmt.Printf("Errors:          %d\n", errorCount)

	if errorCount > 0 {
		log.Printf("Sync completed with %d errors", errorCount)
	} else {
		log.Println("Sync completed successfully!")
	}
}
