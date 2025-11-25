package hasher

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/johansglock/npm-mirror/internal/models"
)

// FileHash represents a file and its hashes
type FileHash struct {
	Path       string
	Size       int64
	SHA1       string
	SHA256     string
}

// ExtractAndHashTarball extracts a tarball and hashes all files
func ExtractAndHashTarball(tarballData []byte) ([]FileHash, error) {
	// Create gzip reader
	gzr, err := gzip.NewReader(strings.NewReader(string(tarballData)))
	if err != nil {
		return nil, fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer gzr.Close()

	// Create tar reader
	tr := tar.NewReader(gzr)

	var fileHashes []FileHash

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read tar header: %w", err)
		}

		// Skip directories
		if header.Typeflag != tar.TypeReg {
			continue
		}

		// Clean and validate path
		cleanPath := filepath.Clean(header.Name)
		if strings.Contains(cleanPath, "..") {
			// Skip files with directory traversal attempts
			continue
		}

		// Hash the file content
		sha1Hash := sha1.New()
		sha256Hash := sha256.New()

		multiWriter := io.MultiWriter(sha1Hash, sha256Hash)

		size, err := io.Copy(multiWriter, tr)
		if err != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", header.Name, err)
		}

		fileHashes = append(fileHashes, FileHash{
			Path:   header.Name,
			Size:   size,
			SHA1:   hex.EncodeToString(sha1Hash.Sum(nil)),
			SHA256: hex.EncodeToString(sha256Hash.Sum(nil)),
		})
	}

	return fileHashes, nil
}

// ToPackageFiles converts FileHash slice to PackageFile models
func ToPackageFiles(packageID uint64, hashes []FileHash) []models.PackageFile {
	files := make([]models.PackageFile, len(hashes))
	for i, h := range hashes {
		files[i] = models.PackageFile{
			PackageID:  packageID,
			FilePath:   h.Path,
			FileSize:   uint64(h.Size),
			SHA1Hash:   h.SHA1,
			SHA256Hash: h.SHA256,
		}
	}
	return files
}

// HashData computes SHA256 hash of data
func HashData(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// HashStream computes SHA256 hash of a stream
func HashStream(reader io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, reader); err != nil {
		return "", fmt.Errorf("failed to hash stream: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
