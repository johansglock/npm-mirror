-- NPM Mirror Database Schema

CREATE DATABASE IF NOT EXISTS npm_mirror;
USE npm_mirror;

-- Packages table: stores package metadata
CREATE TABLE IF NOT EXISTS packages (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    version VARCHAR(100) NOT NULL,
    description TEXT,

    -- Timing information
    published_at DATETIME NOT NULL,
    synced_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    -- Package integrity
    npm_sha512 VARCHAR(128) NOT NULL COMMENT 'SHA512 from npm registry',
    tarball_url VARCHAR(1000) NOT NULL COMMENT 'Original npm tarball URL',

    -- Storage information
    s3_bucket VARCHAR(255) NOT NULL,
    s3_key VARCHAR(1000) NOT NULL,
    tarball_size BIGINT UNSIGNED NOT NULL,

    -- Approval status
    status ENUM('pending', 'approved', 'rejected', 'processing') NOT NULL DEFAULT 'pending',
    rejection_reason TEXT,

    -- Indexes
    UNIQUE KEY uk_name_version (name, version),
    INDEX idx_name (name),
    INDEX idx_status (status),
    INDEX idx_published_at (published_at),
    INDEX idx_synced_at (synced_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Package files table: stores file-level hashes
CREATE TABLE IF NOT EXISTS package_files (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    package_id BIGINT UNSIGNED NOT NULL,

    -- File information
    file_path VARCHAR(1000) NOT NULL COMMENT 'Path within the tarball',
    file_size BIGINT UNSIGNED NOT NULL,

    -- Hashes
    sha1_hash CHAR(40) NOT NULL COMMENT 'SHA1 hash of file contents',
    sha256_hash CHAR(64) NOT NULL COMMENT 'SHA256 hash of file contents',

    -- Metadata
    extracted_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    -- Foreign key and indexes
    FOREIGN KEY (package_id) REFERENCES packages(id) ON DELETE CASCADE,
    INDEX idx_package_id (package_id),
    INDEX idx_sha256 (sha256_hash),
    INDEX idx_sha1 (sha1_hash),
    INDEX idx_file_path (file_path(255))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Hash blacklist table: stores blocked file hashes
CREATE TABLE IF NOT EXISTS hash_blacklist (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,

    -- Hash values (at least one must be provided)
    sha256_hash CHAR(64) COMMENT 'SHA256 hash to block',
    sha1_hash CHAR(40) COMMENT 'SHA1 hash to block',

    -- Metadata
    reason TEXT NOT NULL COMMENT 'Why this hash is blacklisted',
    source VARCHAR(255) COMMENT 'Source of the blacklist entry (e.g., manual, scanner, etc.)',
    severity ENUM('low', 'medium', 'high', 'critical') DEFAULT 'medium',

    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(255),

    -- Ensure at least one hash is provided
    CHECK (sha256_hash IS NOT NULL OR sha1_hash IS NOT NULL),

    -- Indexes
    UNIQUE KEY uk_sha256 (sha256_hash),
    UNIQUE KEY uk_sha1 (sha1_hash),
    INDEX idx_severity (severity),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Sync log table: tracks sync operations
CREATE TABLE IF NOT EXISTS sync_log (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,

    -- Sync information
    package_name VARCHAR(255) NOT NULL,
    package_version VARCHAR(100),

    -- Operation details
    operation ENUM('fetch', 'extract', 'hash', 'filter', 'upload', 'complete', 'error') NOT NULL,
    status ENUM('success', 'failure', 'skipped') NOT NULL,

    -- Details
    message TEXT,
    error_details TEXT,
    duration_ms INT UNSIGNED COMMENT 'Operation duration in milliseconds',

    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    -- Indexes
    INDEX idx_package_name (package_name),
    INDEX idx_operation (operation),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Package dependencies table (optional, for future use)
CREATE TABLE IF NOT EXISTS package_dependencies (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    package_id BIGINT UNSIGNED NOT NULL,

    dependency_name VARCHAR(255) NOT NULL,
    dependency_version VARCHAR(100) NOT NULL,
    dependency_type ENUM('dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies') NOT NULL,

    FOREIGN KEY (package_id) REFERENCES packages(id) ON DELETE CASCADE,
    INDEX idx_package_id (package_id),
    INDEX idx_dependency_name (dependency_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Create views for easier querying

-- View: Package statistics
CREATE OR REPLACE VIEW v_package_stats AS
SELECT
    COUNT(DISTINCT name) as total_packages,
    COUNT(*) as total_versions,
    SUM(tarball_size) as total_size_bytes,
    COUNT(CASE WHEN status = 'approved' THEN 1 END) as approved_count,
    COUNT(CASE WHEN status = 'rejected' THEN 1 END) as rejected_count,
    COUNT(CASE WHEN status = 'pending' THEN 1 END) as pending_count
FROM packages;

-- View: Packages with blacklisted files
CREATE OR REPLACE VIEW v_packages_with_blacklisted_files AS
SELECT DISTINCT
    p.id,
    p.name,
    p.version,
    pf.file_path,
    pf.sha256_hash,
    hb.reason as blacklist_reason,
    hb.severity
FROM packages p
JOIN package_files pf ON p.id = pf.package_id
JOIN hash_blacklist hb ON (pf.sha256_hash = hb.sha256_hash OR pf.sha1_hash = hb.sha1_hash)
WHERE p.status != 'rejected';

-- Insert some example blacklist entries for testing
INSERT INTO hash_blacklist (sha256_hash, reason, source, severity) VALUES
('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855', 'Empty file - suspicious', 'manual', 'low'),
('d41d8cd98f00b204e9800998ecf8427e', 'Empty file - MD5 match', 'manual', 'low')
ON DUPLICATE KEY UPDATE reason = VALUES(reason);
