package models

import "time"

// PackageStatus represents the approval status of a package
type PackageStatus string

const (
	StatusPending    PackageStatus = "pending"
	StatusApproved   PackageStatus = "approved"
	StatusRejected   PackageStatus = "rejected"
	StatusProcessing PackageStatus = "processing"
)

// Package represents a package in the registry
type Package struct {
	ID          uint64        `json:"id" db:"id"`
	Name        string        `json:"name" db:"name"`
	Version     string        `json:"version" db:"version"`
	Description string        `json:"description" db:"description"`
	PublishedAt time.Time     `json:"published_at" db:"published_at"`
	SyncedAt    time.Time     `json:"synced_at" db:"synced_at"`
	NpmSHA512   string        `json:"npm_sha512" db:"npm_sha512"`
	TarballURL  string        `json:"tarball_url" db:"tarball_url"`
	S3Bucket    string        `json:"s3_bucket" db:"s3_bucket"`
	S3Key       string        `json:"s3_key" db:"s3_key"`
	TarballSize uint64        `json:"tarball_size" db:"tarball_size"`
	Status      PackageStatus `json:"status" db:"status"`
	RejectionReason *string   `json:"rejection_reason,omitempty" db:"rejection_reason"`
}

// PackageFile represents a file within a package tarball
type PackageFile struct {
	ID          uint64    `json:"id" db:"id"`
	PackageID   uint64    `json:"package_id" db:"package_id"`
	FilePath    string    `json:"file_path" db:"file_path"`
	FileSize    uint64    `json:"file_size" db:"file_size"`
	SHA1Hash    string    `json:"sha1_hash" db:"sha1_hash"`
	SHA256Hash  string    `json:"sha256_hash" db:"sha256_hash"`
	ExtractedAt time.Time `json:"extracted_at" db:"extracted_at"`
}

// HashBlacklist represents a blacklisted file hash
type HashBlacklist struct {
	ID          uint64     `json:"id" db:"id"`
	SHA256Hash  *string    `json:"sha256_hash,omitempty" db:"sha256_hash"`
	SHA1Hash    *string    `json:"sha1_hash,omitempty" db:"sha1_hash"`
	Reason      string     `json:"reason" db:"reason"`
	Source      string     `json:"source" db:"source"`
	Severity    string     `json:"severity" db:"severity"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
	CreatedBy   *string    `json:"created_by,omitempty" db:"created_by"`
}

// SyncLog represents a sync operation log entry
type SyncLog struct {
	ID             uint64    `json:"id" db:"id"`
	PackageName    string    `json:"package_name" db:"package_name"`
	PackageVersion *string   `json:"package_version,omitempty" db:"package_version"`
	Operation      string    `json:"operation" db:"operation"`
	Status         string    `json:"status" db:"status"`
	Message        *string   `json:"message,omitempty" db:"message"`
	ErrorDetails   *string   `json:"error_details,omitempty" db:"error_details"`
	DurationMs     *uint32   `json:"duration_ms,omitempty" db:"duration_ms"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}

// NPMPackageMetadata represents npm-compatible package metadata
type NPMPackageMetadata struct {
	Name        string                       `json:"name"`
	Description string                       `json:"description,omitempty"`
	Versions    map[string]*NPMVersionInfo   `json:"versions"`
	DistTags    map[string]string            `json:"dist-tags"`
	Time        map[string]string            `json:"time,omitempty"`
}

// NPMVersionInfo represents npm-compatible version information
type NPMVersionInfo struct {
	Name        string                 `json:"name"`
	Version     string                 `json:"version"`
	Description string                 `json:"description,omitempty"`
	Dist        *NPMDist               `json:"dist"`
	Dependencies map[string]string     `json:"dependencies,omitempty"`
	DevDependencies map[string]string  `json:"devDependencies,omitempty"`
}

// NPMDist represents npm distribution information
type NPMDist struct {
	Shasum  string `json:"shasum"`
	Tarball string `json:"tarball"`
	Integrity string `json:"integrity,omitempty"`
}
