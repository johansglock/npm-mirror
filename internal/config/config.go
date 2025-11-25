package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the package sync configuration
type Config struct {
	Global   GlobalConfig    `yaml:"global"`
	Packages []PackageConfig `yaml:"packages"`
}

// GlobalConfig holds global settings
type GlobalConfig struct {
	MinAgeDays          int      `yaml:"min_age_days"`
	Registry            string   `yaml:"registry"`
	Concurrency         int      `yaml:"concurrency"`
	StableOnly          bool     `yaml:"stable_only"`             // Exclude alpha, beta, rc, canary, experimental
	ExcludePatterns     []string `yaml:"exclude_patterns"`        // Version patterns to exclude
	MaxVersionsPerPkg   int      `yaml:"max_versions_per_package"` // Limit number of versions per package (0 = unlimited)
	OnlyLatest          bool     `yaml:"only_latest"`             // Only sync the latest version
}

// PackageConfig represents a package to sync
type PackageConfig struct {
	Name        string      `yaml:"name"`
	Versions    interface{} `yaml:"versions"` // Can be []string or "all"
	MinAgeDays  *int        `yaml:"min_age_days,omitempty"`
	Category    string      `yaml:"category,omitempty"`
}

// LoadConfig loads configuration from a YAML file
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Set defaults
	if cfg.Global.MinAgeDays == 0 {
		cfg.Global.MinAgeDays = 30
	}
	if cfg.Global.Registry == "" {
		cfg.Global.Registry = "https://registry.npmjs.org"
	}
	if cfg.Global.Concurrency == 0 {
		cfg.Global.Concurrency = 5
	}

	return &cfg, nil
}

// GetVersions returns the versions to sync for a package
func (p *PackageConfig) GetVersions() ([]string, bool) {
	// Check if versions is "all"
	if str, ok := p.Versions.(string); ok && str == "all" {
		return nil, true // nil + true means "all versions"
	}

	// Convert to string slice
	if versions, ok := p.Versions.([]interface{}); ok {
		result := make([]string, len(versions))
		for i, v := range versions {
			result[i] = fmt.Sprintf("%v", v)
		}
		return result, false
	}

	return []string{}, false
}

// GetMinAgeDays returns the min age days for this package (or global default)
func (p *PackageConfig) GetMinAgeDays(globalDefault int) int {
	if p.MinAgeDays != nil {
		return *p.MinAgeDays
	}
	return globalDefault
}

// FilterByCategory returns packages matching the given category
func (c *Config) FilterByCategory(category string) []PackageConfig {
	var filtered []PackageConfig
	for _, pkg := range c.Packages {
		if pkg.Category == category {
			filtered = append(filtered, pkg)
		}
	}
	return filtered
}

// GetCategories returns all unique categories
func (c *Config) GetCategories() []string {
	categories := make(map[string]bool)
	for _, pkg := range c.Packages {
		if pkg.Category != "" {
			categories[pkg.Category] = true
		}
	}

	result := make([]string, 0, len(categories))
	for cat := range categories {
		result = append(result, cat)
	}
	return result
}

// ShouldSyncVersion checks if a version should be synced based on filters
func (c *Config) ShouldSyncVersion(version string) bool {
	versionLower := strings.ToLower(version)

	// Check stable_only filter
	if c.Global.StableOnly {
		unstablePatterns := []string{
			"alpha", "beta", "rc", "canary", "experimental",
			"dev", "next", "pre", "preview", "snapshot",
			"nightly", "insider", "insiders",
		}
		for _, pattern := range unstablePatterns {
			if strings.Contains(versionLower, pattern) {
				return false
			}
		}
	}

	// Check exclude_patterns
	for _, pattern := range c.Global.ExcludePatterns {
		patternLower := strings.ToLower(pattern)
		if strings.Contains(versionLower, patternLower) {
			return false
		}
	}

	return true
}
