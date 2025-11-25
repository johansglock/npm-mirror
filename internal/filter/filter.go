package filter

import (
	"fmt"
	"log"

	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/hasher"
	"github.com/johansglock/npm-mirror/internal/models"
)

// Filter handles package filtering based on blacklists
type Filter struct {
	repo *database.PackageRepository
}

// NewFilter creates a new filter
func NewFilter(repo *database.PackageRepository) *Filter {
	return &Filter{repo: repo}
}

// CheckFileHashes checks if any file hashes are blacklisted
func (f *Filter) CheckFileHashes(fileHashes []hasher.FileHash) (*BlacklistMatch, error) {
	for _, fh := range fileHashes {
		blacklisted, err := f.repo.CheckBlacklist(fh.SHA256, fh.SHA1)
		if err != nil {
			return nil, fmt.Errorf("failed to check blacklist: %w", err)
		}

		if blacklisted != nil {
			return &BlacklistMatch{
				File:      fh.Path,
				SHA256:    fh.SHA256,
				SHA1:      fh.SHA1,
				Reason:    blacklisted.Reason,
				Severity:  blacklisted.Severity,
				Source:    blacklisted.Source,
			}, nil
		}
	}

	return nil, nil
}

// BlacklistMatch represents a file that matched the blacklist
type BlacklistMatch struct {
	File     string
	SHA256   string
	SHA1     string
	Reason   string
	Severity string
	Source   string
}

// String returns a string representation of the match
func (bm *BlacklistMatch) String() string {
	return fmt.Sprintf("File '%s' (SHA256: %s) matched blacklist: %s [%s, source: %s]",
		bm.File, bm.SHA256[:16]+"...", bm.Reason, bm.Severity, bm.Source)
}

// IsPackageOldEnough checks if a package is at least minAgeDays old
func IsPackageOldEnough(publishedAt string, minAgeDays int) (bool, error) {
	// This will be implemented in the sync service
	// For now, just a placeholder
	return true, nil
}

// ValidatePackage performs all validation checks on a package
func (f *Filter) ValidatePackage(fileHashes []hasher.FileHash) error {
	// Check for blacklisted files
	match, err := f.CheckFileHashes(fileHashes)
	if err != nil {
		return fmt.Errorf("blacklist check failed: %w", err)
	}

	if match != nil {
		log.Printf("Package contains blacklisted file: %s", match.String())
		return fmt.Errorf("package contains blacklisted file: %s", match.File)
	}

	return nil
}

// RejectPackage marks a package as rejected with a reason
func (f *Filter) RejectPackage(packageID uint64, reason string) error {
	reasonPtr := &reason
	return f.repo.UpdateStatus(packageID, models.StatusRejected, reasonPtr)
}

// ApprovePackage marks a package as approved
func (f *Filter) ApprovePackage(packageID uint64) error {
	return f.repo.UpdateStatus(packageID, models.StatusApproved, nil)
}
