package resolver

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/Masterminds/semver/v3"
)

// PackageJSON represents the structure we care about in package.json
type PackageJSON struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

// Dependency represents a resolved dependency
type Dependency struct {
	Name    string
	Version string
}

// Resolver handles dependency resolution
type Resolver struct {
	registryURL string
	processed   map[string]bool
	mu          sync.Mutex
}

// NewResolver creates a new dependency resolver
func NewResolver(registryURL string) *Resolver {
	return &Resolver{
		registryURL: registryURL,
		processed:   make(map[string]bool),
	}
}

// ExtractPackageJSON extracts package.json from a tarball
func (r *Resolver) ExtractPackageJSON(tarballData []byte) (*PackageJSON, error) {
	gzr, err := gzip.NewReader(strings.NewReader(string(tarballData)))
	if err != nil {
		return nil, fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read tar: %w", err)
		}

		// Look for package.json (usually in package/package.json)
		if strings.HasSuffix(header.Name, "package.json") {
			data, err := io.ReadAll(tr)
			if err != nil {
				return nil, fmt.Errorf("failed to read package.json: %w", err)
			}

			var pkg PackageJSON
			if err := json.Unmarshal(data, &pkg); err != nil {
				return nil, fmt.Errorf("failed to parse package.json: %w", err)
			}

			return &pkg, nil
		}
	}

	return nil, fmt.Errorf("package.json not found in tarball")
}

// GetAllDependencies extracts all dependencies from package.json
// includeDevDeps controls whether to include devDependencies
func (r *Resolver) GetAllDependencies(pkg *PackageJSON, includeDevDeps bool) map[string]string {
	allDeps := make(map[string]string)

	// Merge all dependency types
	for name, version := range pkg.Dependencies {
		allDeps[name] = version
	}

	if includeDevDeps {
		for name, version := range pkg.DevDependencies {
			allDeps[name] = version
		}
	}

	// Include peer and optional dependencies
	for name, version := range pkg.PeerDependencies {
		allDeps[name] = version
	}

	for name, version := range pkg.OptionalDependencies {
		allDeps[name] = version
	}

	return allDeps
}

// ResolveVersion resolves a version range to a specific version
// by querying the npm registry
func (r *Resolver) ResolveVersion(packageName, versionRange string) (string, error) {
	// If it's already a specific version, return it
	if _, err := semver.NewVersion(versionRange); err == nil {
		return versionRange, nil
	}

	// Query npm registry for all versions
	url := fmt.Sprintf("%s/%s", r.registryURL, packageName)
	resp, err := http.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to fetch package metadata: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("package %s not found in registry", packageName)
	}

	var metadata struct {
		Versions map[string]interface{} `json:"versions"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return "", fmt.Errorf("failed to parse registry response: %w", err)
	}

	// Parse the version range constraint
	constraint, err := semver.NewConstraint(versionRange)
	if err != nil {
		// If it's not a valid semver constraint, try to use it as-is
		// (might be a tag like "latest" or a specific version)
		return versionRange, nil
	}

	// Find the highest version that satisfies the constraint
	var bestVersion *semver.Version
	for versionStr := range metadata.Versions {
		v, err := semver.NewVersion(versionStr)
		if err != nil {
			continue
		}

		if constraint.Check(v) {
			if bestVersion == nil || v.GreaterThan(bestVersion) {
				bestVersion = v
			}
		}
	}

	if bestVersion == nil {
		return "", fmt.Errorf("no version found matching %s for package %s", versionRange, packageName)
	}

	return bestVersion.String(), nil
}

// ResolveDependencies resolves all dependencies recursively
func (r *Resolver) ResolveDependencies(pkg *PackageJSON, includeDevDeps bool) ([]Dependency, error) {
	var result []Dependency
	deps := r.GetAllDependencies(pkg, includeDevDeps)

	for name, versionRange := range deps {
		// Resolve version range to specific version
		version, err := r.ResolveVersion(name, versionRange)
		if err != nil {
			// Log but don't fail - some dependencies might be optional
			fmt.Printf("Warning: failed to resolve %s@%s: %v\n", name, versionRange, err)
			continue
		}

		result = append(result, Dependency{
			Name:    name,
			Version: version,
		})
	}

	return result, nil
}

// MarkProcessed marks a package as processed to avoid re-syncing
func (r *Resolver) MarkProcessed(name, version string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.processed[fmt.Sprintf("%s@%s", name, version)] = true
}

// IsProcessed checks if a package has already been processed
func (r *Resolver) IsProcessed(name, version string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.processed[fmt.Sprintf("%s@%s", name, version)]
}

// Reset clears the processed packages map
func (r *Resolver) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.processed = make(map[string]bool)
}
