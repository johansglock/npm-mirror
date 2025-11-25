package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/models"
	"github.com/johansglock/npm-mirror/internal/storage"
)

// Server represents the HTTP API server
type Server struct {
	router  *mux.Router
	repo    *database.PackageRepository
	storage *storage.S3Storage
	baseURL string
}

// NewServer creates a new API server
func NewServer(repo *database.PackageRepository, storage *storage.S3Storage, baseURL string) *Server {
	s := &Server{
		router:  mux.NewRouter(),
		repo:    repo,
		storage: storage,
		baseURL: baseURL,
	}

	s.setupRoutes()
	return s
}

// setupRoutes configures the HTTP routes
func (s *Server) setupRoutes() {
	// NPM registry compatible routes
	s.router.HandleFunc("/{package}", s.handleGetPackage).Methods("GET")
	s.router.HandleFunc("/{package}/{version}", s.handleGetPackageVersion).Methods("GET")
	s.router.HandleFunc("/{package}/-/{tarball}", s.handleGetTarball).Methods("GET")

	// Health check
	s.router.HandleFunc("/health", s.handleHealth).Methods("GET")
	s.router.HandleFunc("/-/ping", s.handleHealth).Methods("GET")
}

// handleGetPackage returns all versions of a package
func (s *Server) handleGetPackage(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	packageName := vars["package"]

	// Handle scoped packages (@org/package)
	if strings.HasPrefix(packageName, "@") {
		// For scoped packages, the name might be split across path segments
		pathParts := strings.Split(r.URL.Path[1:], "/")
		if len(pathParts) >= 2 {
			packageName = pathParts[0] + "/" + pathParts[1]
		}
	}

	log.Printf("Fetching package: %s", packageName)

	packages, err := s.repo.GetByName(packageName)
	if err != nil {
		log.Printf("Error fetching package %s: %v", packageName, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if len(packages) == 0 {
		http.Error(w, "Package not found", http.StatusNotFound)
		return
	}

	// Build npm-compatible metadata
	metadata := s.buildPackageMetadata(packages)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metadata)
}

// handleGetPackageVersion returns a specific package version
func (s *Server) handleGetPackageVersion(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	packageName := vars["package"]
	version := vars["version"]

	log.Printf("Fetching package: %s@%s", packageName, version)

	pkg, err := s.repo.GetByNameAndVersion(packageName, version)
	if err != nil {
		log.Printf("Error fetching package %s@%s: %v", packageName, version, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if pkg == nil {
		http.Error(w, "Package not found", http.StatusNotFound)
		return
	}

	versionInfo := s.buildVersionInfo(pkg)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(versionInfo)
}

// handleGetTarball serves the package tarball
func (s *Server) handleGetTarball(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	packageName := vars["package"]
	tarball := vars["tarball"]

	log.Printf("Fetching tarball: %s/%s", packageName, tarball)

	// Extract version from tarball name (format: package-version.tgz)
	version := strings.TrimSuffix(tarball, ".tgz")
	version = strings.TrimPrefix(version, packageName+"-")

	pkg, err := s.repo.GetByNameAndVersion(packageName, version)
	if err != nil {
		log.Printf("Error fetching package %s@%s: %v", packageName, version, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if pkg == nil {
		http.Error(w, "Package not found", http.StatusNotFound)
		return
	}

	// Stream from S3
	stream, err := s.storage.Stream(pkg.S3Key)
	if err != nil {
		log.Printf("Error streaming tarball from S3: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer stream.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", tarball))

	// Stream the tarball to the client
	io.Copy(w, stream)
}

// handleHealth returns the health status
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// buildPackageMetadata builds npm-compatible package metadata
func (s *Server) buildPackageMetadata(packages []models.Package) *models.NPMPackageMetadata {
	metadata := &models.NPMPackageMetadata{
		Name:     packages[0].Name,
		Versions: make(map[string]*models.NPMVersionInfo),
		DistTags: make(map[string]string),
		Time:     make(map[string]string),
	}

	if len(packages) > 0 {
		metadata.Description = packages[0].Description
		// Set latest dist-tag to the most recent version
		metadata.DistTags["latest"] = packages[0].Version
	}

	for _, pkg := range packages {
		metadata.Versions[pkg.Version] = s.buildVersionInfo(&pkg)
		metadata.Time[pkg.Version] = pkg.PublishedAt.Format("2006-01-02T15:04:05.000Z")
	}

	return metadata
}

// buildVersionInfo builds npm-compatible version info
func (s *Server) buildVersionInfo(pkg *models.Package) *models.NPMVersionInfo {
	tarballURL := fmt.Sprintf("%s/%s/-/%s-%s.tgz", s.baseURL, pkg.Name, pkg.Name, pkg.Version)

	return &models.NPMVersionInfo{
		Name:        pkg.Name,
		Version:     pkg.Version,
		Description: pkg.Description,
		Dist: &models.NPMDist{
			Tarball:   tarballURL,
			Integrity: pkg.NpmSHA512,
		},
	}
}

// ServeHTTP implements http.Handler
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

// ListenAndServe starts the HTTP server
func (s *Server) ListenAndServe(addr string) error {
	log.Printf("Starting npm registry server on %s", addr)
	return http.ListenAndServe(addr, s)
}
