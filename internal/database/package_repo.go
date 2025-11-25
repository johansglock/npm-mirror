package database

import (
	"database/sql"
	"fmt"

	"github.com/johansglock/npm-mirror/internal/models"
)

// PackageRepository handles package database operations
type PackageRepository struct {
	db *DB
}

// NewPackageRepository creates a new package repository
func NewPackageRepository(db *DB) *PackageRepository {
	return &PackageRepository{db: db}
}

// GetByName returns all versions of a package by name
func (r *PackageRepository) GetByName(name string) ([]models.Package, error) {
	query := `
		SELECT id, name, version, description, published_at, synced_at,
		       npm_sha512, tarball_url, s3_bucket, s3_key, tarball_size,
		       status, rejection_reason
		FROM packages
		WHERE name = ? AND status = 'approved'
		ORDER BY published_at DESC
	`

	rows, err := r.db.Query(query, name)
	if err != nil {
		return nil, fmt.Errorf("failed to query packages: %w", err)
	}
	defer rows.Close()

	var packages []models.Package
	for rows.Next() {
		var pkg models.Package
		err := rows.Scan(
			&pkg.ID, &pkg.Name, &pkg.Version, &pkg.Description,
			&pkg.PublishedAt, &pkg.SyncedAt, &pkg.NpmSHA512,
			&pkg.TarballURL, &pkg.S3Bucket, &pkg.S3Key,
			&pkg.TarballSize, &pkg.Status, &pkg.RejectionReason,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan package: %w", err)
		}
		packages = append(packages, pkg)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating packages: %w", err)
	}

	return packages, nil
}

// GetByNameAndVersion returns a specific package version
func (r *PackageRepository) GetByNameAndVersion(name, version string) (*models.Package, error) {
	query := `
		SELECT id, name, version, description, published_at, synced_at,
		       npm_sha512, tarball_url, s3_bucket, s3_key, tarball_size,
		       status, rejection_reason
		FROM packages
		WHERE name = ? AND version = ? AND status = 'approved'
	`

	var pkg models.Package
	err := r.db.QueryRow(query, name, version).Scan(
		&pkg.ID, &pkg.Name, &pkg.Version, &pkg.Description,
		&pkg.PublishedAt, &pkg.SyncedAt, &pkg.NpmSHA512,
		&pkg.TarballURL, &pkg.S3Bucket, &pkg.S3Key,
		&pkg.TarballSize, &pkg.Status, &pkg.RejectionReason,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to query package: %w", err)
	}

	return &pkg, nil
}

// Create inserts a new package
func (r *PackageRepository) Create(pkg *models.Package) error {
	query := `
		INSERT INTO packages (name, version, description, published_at, npm_sha512,
		                      tarball_url, s3_bucket, s3_key, tarball_size, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	result, err := r.db.Exec(query,
		pkg.Name, pkg.Version, pkg.Description, pkg.PublishedAt,
		pkg.NpmSHA512, pkg.TarballURL, pkg.S3Bucket, pkg.S3Key,
		pkg.TarballSize, pkg.Status,
	)
	if err != nil {
		return fmt.Errorf("failed to insert package: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("failed to get insert ID: %w", err)
	}

	pkg.ID = uint64(id)
	return nil
}

// UpdateStatus updates the package status
func (r *PackageRepository) UpdateStatus(id uint64, status models.PackageStatus, reason *string) error {
	query := `UPDATE packages SET status = ?, rejection_reason = ? WHERE id = ?`
	_, err := r.db.Exec(query, status, reason, id)
	if err != nil {
		return fmt.Errorf("failed to update package status: %w", err)
	}
	return nil
}

// CreatePackageFile inserts a package file record
func (r *PackageRepository) CreatePackageFile(file *models.PackageFile) error {
	query := `
		INSERT INTO package_files (package_id, file_path, file_size, sha1_hash, sha256_hash)
		VALUES (?, ?, ?, ?, ?)
	`

	result, err := r.db.Exec(query,
		file.PackageID, file.FilePath, file.FileSize,
		file.SHA1Hash, file.SHA256Hash,
	)
	if err != nil {
		return fmt.Errorf("failed to insert package file: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("failed to get insert ID: %w", err)
	}

	file.ID = uint64(id)
	return nil
}

// GetPackageFiles returns all files for a package
func (r *PackageRepository) GetPackageFiles(packageID uint64) ([]models.PackageFile, error) {
	query := `
		SELECT id, package_id, file_path, file_size, sha1_hash, sha256_hash, extracted_at
		FROM package_files
		WHERE package_id = ?
		ORDER BY file_path
	`

	rows, err := r.db.Query(query, packageID)
	if err != nil {
		return nil, fmt.Errorf("failed to query package files: %w", err)
	}
	defer rows.Close()

	var files []models.PackageFile
	for rows.Next() {
		var file models.PackageFile
		err := rows.Scan(
			&file.ID, &file.PackageID, &file.FilePath, &file.FileSize,
			&file.SHA1Hash, &file.SHA256Hash, &file.ExtractedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan package file: %w", err)
		}
		files = append(files, file)
	}

	return files, rows.Err()
}

// CheckBlacklist checks if any hash is blacklisted
func (r *PackageRepository) CheckBlacklist(sha256Hash, sha1Hash string) (*models.HashBlacklist, error) {
	query := `
		SELECT id, sha256_hash, sha1_hash, reason, source, severity, created_at, created_by
		FROM hash_blacklist
		WHERE sha256_hash = ? OR sha1_hash = ?
		LIMIT 1
	`

	var bl models.HashBlacklist
	err := r.db.QueryRow(query, sha256Hash, sha1Hash).Scan(
		&bl.ID, &bl.SHA256Hash, &bl.SHA1Hash, &bl.Reason,
		&bl.Source, &bl.Severity, &bl.CreatedAt, &bl.CreatedBy,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to check blacklist: %w", err)
	}

	return &bl, nil
}

// CreateSyncLog creates a sync log entry
func (r *PackageRepository) CreateSyncLog(log *models.SyncLog) error {
	query := `
		INSERT INTO sync_log (package_name, package_version, operation, status, message, error_details, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`

	_, err := r.db.Exec(query,
		log.PackageName, log.PackageVersion, log.Operation,
		log.Status, log.Message, log.ErrorDetails, log.DurationMs,
	)
	if err != nil {
		return fmt.Errorf("failed to insert sync log: %w", err)
	}

	return nil
}
