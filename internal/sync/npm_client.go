package sync

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// NPMClient handles communication with the npm registry
type NPMClient struct {
	registryURL string
	httpClient  *http.Client
}

// NewNPMClient creates a new npm registry client
func NewNPMClient(registryURL string) *NPMClient {
	return &NPMClient{
		registryURL: registryURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// PackageMetadata represents npm package metadata
type PackageMetadata struct {
	Name        string                       `json:"name"`
	Description string                       `json:"description"`
	Versions    map[string]*VersionMetadata  `json:"versions"`
	Time        map[string]string            `json:"time"`
	DistTags    map[string]string            `json:"dist-tags"`
}

// VersionMetadata represents a specific version's metadata
type VersionMetadata struct {
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Dist        *DistInfo         `json:"dist"`
	Dependencies map[string]string `json:"dependencies,omitempty"`
}

// DistInfo represents distribution information
type DistInfo struct {
	Shasum    string `json:"shasum"`
	Tarball   string `json:"tarball"`
	Integrity string `json:"integrity"`
}

// GetPackageMetadata fetches package metadata from npm registry
func (c *NPMClient) GetPackageMetadata(packageName string) (*PackageMetadata, error) {
	url := fmt.Sprintf("%s/%s", c.registryURL, packageName)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch package metadata: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("package not found: %s", packageName)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var metadata PackageMetadata
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, fmt.Errorf("failed to decode package metadata: %w", err)
	}

	return &metadata, nil
}

// DownloadTarball downloads a package tarball
func (c *NPMClient) DownloadTarball(tarballURL string) ([]byte, error) {
	resp, err := c.httpClient.Get(tarballURL)
	if err != nil {
		return nil, fmt.Errorf("failed to download tarball: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read tarball: %w", err)
	}

	return data, nil
}

// IsVersionOldEnough checks if a version is at least minAgeDays old
func (c *NPMClient) IsVersionOldEnough(publishTime string, minAgeDays int) (bool, error) {
	publishedAt, err := time.Parse(time.RFC3339, publishTime)
	if err != nil {
		return false, fmt.Errorf("failed to parse publish time: %w", err)
	}

	age := time.Since(publishedAt)
	minAge := time.Duration(minAgeDays) * 24 * time.Hour

	return age >= minAge, nil
}
