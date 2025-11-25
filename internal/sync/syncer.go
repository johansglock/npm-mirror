package sync

import (
	"fmt"
	"log"
	"time"

	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/filter"
	"github.com/johansglock/npm-mirror/internal/hasher"
	"github.com/johansglock/npm-mirror/internal/models"
	"github.com/johansglock/npm-mirror/internal/resolver"
	"github.com/johansglock/npm-mirror/internal/storage"
)

// Syncer handles package synchronization
type Syncer struct {
	npmClient  *NPMClient
	repo       *database.PackageRepository
	storage    *storage.S3Storage
	filter     *filter.Filter
	resolver   *resolver.Resolver
	minAgeDays int
	bucket     string
	syncDeps   bool // Whether to recursively sync dependencies
}

// Config holds syncer configuration
type Config struct {
	NPMRegistryURL string
	MinAgeDays     int
	S3Bucket       string
	SyncDeps       bool // Whether to recursively sync dependencies
}

// NewSyncer creates a new package syncer
func NewSyncer(
	cfg Config,
	repo *database.PackageRepository,
	storage *storage.S3Storage,
) *Syncer {
	return &Syncer{
		npmClient:  NewNPMClient(cfg.NPMRegistryURL),
		repo:       repo,
		storage:    storage,
		filter:     filter.NewFilter(repo),
		resolver:   resolver.NewResolver(cfg.NPMRegistryURL),
		minAgeDays: cfg.MinAgeDays,
		bucket:     cfg.S3Bucket,
		syncDeps:   cfg.SyncDeps,
	}
}

// SetMinAgeDays updates the minimum age requirement
func (s *Syncer) SetMinAgeDays(days int) {
	s.minAgeDays = days
}

// SyncPackage synchronizes a specific package version
func (s *Syncer) SyncPackage(packageName string, version string) error {
	startTime := time.Now()

	log.Printf("Starting sync for %s@%s", packageName, version)

	// Check if already synced
	existing, err := s.repo.GetByNameAndVersion(packageName, version)
	if err != nil {
		return s.logError(packageName, version, "fetch", err)
	}

	if existing != nil && existing.Status == models.StatusApproved {
		log.Printf("Package %s@%s already synced and approved", packageName, version)
		return nil
	}

	// Fetch package metadata
	metadata, err := s.npmClient.GetPackageMetadata(packageName)
	if err != nil {
		return s.logError(packageName, version, "fetch", err)
	}

	versionMeta, ok := metadata.Versions[version]
	if !ok {
		return s.logError(packageName, version, "fetch", fmt.Errorf("version not found"))
	}

	// Check age requirement
	publishTime, ok := metadata.Time[version]
	if ok {
		isOld, err := s.npmClient.IsVersionOldEnough(publishTime, s.minAgeDays)
		if err != nil {
			return s.logError(packageName, version, "fetch", err)
		}
		if !isOld {
			msg := fmt.Sprintf("Package is too new (< %d days old)", s.minAgeDays)
			log.Printf("%s@%s: %s", packageName, version, msg)
			return s.logSkipped(packageName, version, "fetch", msg)
		}
	}

	publishedAt, _ := time.Parse(time.RFC3339, publishTime)

	// Download tarball
	log.Printf("Downloading tarball for %s@%s", packageName, version)
	tarballData, err := s.npmClient.DownloadTarball(versionMeta.Dist.Tarball)
	if err != nil {
		return s.logError(packageName, version, "fetch", err)
	}

	s.logSuccess(packageName, version, "fetch", "Downloaded tarball", time.Since(startTime))

	// Extract and hash files
	log.Printf("Extracting and hashing files for %s@%s", packageName, version)
	extractStart := time.Now()
	fileHashes, err := hasher.ExtractAndHashTarball(tarballData)
	if err != nil {
		return s.logError(packageName, version, "extract", err)
	}

	s.logSuccess(packageName, version, "extract",
		fmt.Sprintf("Extracted %d files", len(fileHashes)),
		time.Since(extractStart))

	// Check blacklist
	log.Printf("Checking blacklist for %s@%s", packageName, version)
	filterStart := time.Now()
	if err := s.filter.ValidatePackage(fileHashes); err != nil {
		s.logError(packageName, version, "filter", err)
		// Still create the package record but mark as rejected
		if existing != nil {
			s.filter.RejectPackage(existing.ID, err.Error())
		}
		return fmt.Errorf("package validation failed: %w", err)
	}

	s.logSuccess(packageName, version, "filter",
		fmt.Sprintf("Passed blacklist check (%d files)", len(fileHashes)),
		time.Since(filterStart))

	// Upload to S3
	log.Printf("Uploading to S3: %s@%s", packageName, version)
	uploadStart := time.Now()
	s3Key := fmt.Sprintf("packages/%s/%s/%s-%s.tgz", packageName, version, packageName, version)

	if err := s.storage.Upload(s3Key, tarballData, "application/gzip"); err != nil {
		return s.logError(packageName, version, "upload", err)
	}

	s.logSuccess(packageName, version, "upload",
		fmt.Sprintf("Uploaded to S3: %s", s3Key),
		time.Since(uploadStart))

	// Create or update package record
	pkg := &models.Package{
		Name:        packageName,
		Version:     version,
		Description: versionMeta.Description,
		PublishedAt: publishedAt,
		NpmSHA512:   versionMeta.Dist.Integrity,
		TarballURL:  versionMeta.Dist.Tarball,
		S3Bucket:    s.bucket,
		S3Key:       s3Key,
		TarballSize: uint64(len(tarballData)),
		Status:      models.StatusApproved,
	}

	var packageID uint64
	if existing != nil {
		packageID = existing.ID
		s.repo.UpdateStatus(packageID, models.StatusApproved, nil)
	} else {
		if err := s.repo.Create(pkg); err != nil {
			return s.logError(packageName, version, "complete", err)
		}
		packageID = pkg.ID
	}

	// Store file hashes
	log.Printf("Storing file hashes for %s@%s", packageName, version)
	packageFiles := hasher.ToPackageFiles(packageID, fileHashes)
	for _, pf := range packageFiles {
		if err := s.repo.CreatePackageFile(&pf); err != nil {
			log.Printf("Warning: failed to store file hash for %s: %v", pf.FilePath, err)
		}
	}

	s.logSuccess(packageName, version, "complete",
		fmt.Sprintf("Sync completed successfully"),
		time.Since(startTime))

	log.Printf("Successfully synced %s@%s (took %v)", packageName, version, time.Since(startTime))

	// Sync dependencies if enabled
	if s.syncDeps {
		log.Printf("Resolving dependencies for %s@%s", packageName, version)
		if err := s.syncDependencies(packageName, version, tarballData); err != nil {
			log.Printf("Warning: failed to sync dependencies for %s@%s: %v", packageName, version, err)
		}
	}

	return nil
}

// SyncAllVersions synchronizes all versions of a package
func (s *Syncer) SyncAllVersions(packageName string) error {
	metadata, err := s.npmClient.GetPackageMetadata(packageName)
	if err != nil {
		return fmt.Errorf("failed to fetch package metadata: %w", err)
	}

	log.Printf("Found %d versions of %s", len(metadata.Versions), packageName)

	var syncCount, skipCount, errorCount int

	for version := range metadata.Versions {
		if err := s.SyncPackage(packageName, version); err != nil {
			log.Printf("Failed to sync %s@%s: %v", packageName, version, err)
			errorCount++
		} else {
			syncCount++
		}
	}

	log.Printf("Sync summary for %s: %d synced, %d skipped, %d errors",
		packageName, syncCount, skipCount, errorCount)

	return nil
}

// Helper functions for logging

func (s *Syncer) logSuccess(packageName, version, operation, message string, duration time.Duration) {
	durationMs := uint32(duration.Milliseconds())
	s.repo.CreateSyncLog(&models.SyncLog{
		PackageName:    packageName,
		PackageVersion: &version,
		Operation:      operation,
		Status:         "success",
		Message:        &message,
		DurationMs:     &durationMs,
	})
}

func (s *Syncer) logError(packageName, version, operation string, err error) error {
	errMsg := err.Error()
	s.repo.CreateSyncLog(&models.SyncLog{
		PackageName:    packageName,
		PackageVersion: &version,
		Operation:      operation,
		Status:         "failure",
		ErrorDetails:   &errMsg,
	})
	return err
}

func (s *Syncer) logSkipped(packageName, version, operation, message string) error {
	s.repo.CreateSyncLog(&models.SyncLog{
		PackageName:    packageName,
		PackageVersion: &version,
		Operation:      operation,
		Status:         "skipped",
		Message:        &message,
	})
	return nil
}

// syncDependencies extracts and recursively syncs all dependencies
func (s *Syncer) syncDependencies(packageName, version string, tarballData []byte) error {
	// Mark this package as processed to avoid cycles
	s.resolver.MarkProcessed(packageName, version)

	// Extract package.json from tarball
	pkg, err := s.resolver.ExtractPackageJSON(tarballData)
	if err != nil {
		return fmt.Errorf("failed to extract package.json: %w", err)
	}

	// Get all dependencies (excluding devDependencies for now to reduce scope)
	deps, err := s.resolver.ResolveDependencies(pkg, false)
	if err != nil {
		return fmt.Errorf("failed to resolve dependencies: %w", err)
	}

	if len(deps) == 0 {
		log.Printf("No dependencies found for %s@%s", packageName, version)
		return nil
	}

	log.Printf("Found %d dependencies for %s@%s", len(deps), packageName, version)

	// Sync each dependency
	for _, dep := range deps {
		// Skip if already processed
		if s.resolver.IsProcessed(dep.Name, dep.Version) {
			log.Printf("Skipping already processed dependency: %s@%s", dep.Name, dep.Version)
			continue
		}

		log.Printf("Syncing dependency: %s@%s (required by %s@%s)",
			dep.Name, dep.Version, packageName, version)

		// Recursively sync the dependency (which will also sync its dependencies)
		if err := s.SyncPackage(dep.Name, dep.Version); err != nil {
			log.Printf("Warning: failed to sync dependency %s@%s: %v", dep.Name, dep.Version, err)
			// Continue with other dependencies even if one fails
		}
	}

	return nil
}
