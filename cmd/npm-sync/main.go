package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/johansglock/npm-mirror/internal/database"
	"github.com/johansglock/npm-mirror/internal/storage"
	"github.com/johansglock/npm-mirror/internal/sync"
)

const (
	defaultRegistry = "https://registry.npmjs.org"
	defaultMinAge   = 30 // days
)

func main() {
	// Subcommands
	syncCmd := flag.NewFlagSet("sync", flag.ExitOnError)
	syncConfigCmd := flag.NewFlagSet("sync-config", flag.ExitOnError)
	listCmd := flag.NewFlagSet("list", flag.ExitOnError)

	// Sync command flags
	syncPackage := syncCmd.String("package", "", "Package name to sync (required)")
	syncVersion := syncCmd.String("version", "", "Specific version to sync (optional, syncs all if not specified)")
	syncRegistry := syncCmd.String("registry", getEnv("NPM_REGISTRY", defaultRegistry), "NPM registry URL")
	syncMinAge := syncCmd.Int("min-age-days", defaultMinAge, "Minimum package age in days")
	syncDeps := syncCmd.Bool("sync-deps", true, "Recursively sync and scan all dependencies (default: true)")

	// Sync-config command flags
	configFile := syncConfigCmd.String("config", "packages.yaml", "Path to packages configuration file")
	configCategory := syncConfigCmd.String("category", "", "Only sync packages in this category")
	configSyncDeps := syncConfigCmd.Bool("sync-deps", true, "Recursively sync and scan all dependencies (default: true)")

	// Database flags (shared)
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := 3306
	dbUser := getEnv("DB_USER", "root")
	dbPass := getEnv("DB_PASSWORD", "")
	dbName := getEnv("DB_NAME", "npm_mirror")

	syncCmd.StringVar(&dbHost, "db-host", dbHost, "Database host")
	syncCmd.IntVar(&dbPort, "db-port", dbPort, "Database port")
	syncCmd.StringVar(&dbUser, "db-user", dbUser, "Database user")
	syncCmd.StringVar(&dbPass, "db-password", dbPass, "Database password")
	syncCmd.StringVar(&dbName, "db-name", dbName, "Database name")

	listCmd.StringVar(&dbHost, "db-host", dbHost, "Database host")
	listCmd.IntVar(&dbPort, "db-port", dbPort, "Database port")
	listCmd.StringVar(&dbUser, "db-user", dbUser, "Database user")
	listCmd.StringVar(&dbPass, "db-password", dbPass, "Database password")
	listCmd.StringVar(&dbName, "db-name", dbName, "Database name")

	syncConfigCmd.StringVar(&dbHost, "db-host", dbHost, "Database host")
	syncConfigCmd.IntVar(&dbPort, "db-port", dbPort, "Database port")
	syncConfigCmd.StringVar(&dbUser, "db-user", dbUser, "Database user")
	syncConfigCmd.StringVar(&dbPass, "db-password", dbPass, "Database password")
	syncConfigCmd.StringVar(&dbName, "db-name", dbName, "Database name")

	// S3 flags (for sync command)
	s3Endpoint := getEnv("S3_ENDPOINT", "http://localhost:9000")
	s3Region := getEnv("S3_REGION", "us-east-1")
	s3Bucket := getEnv("S3_BUCKET", "npm-mirror")
	s3AccessKey := getEnv("S3_ACCESS_KEY", "minioadmin")
	s3SecretKey := getEnv("S3_SECRET_KEY", "minioadmin")
	s3PathStyle := true

	syncCmd.StringVar(&s3Endpoint, "s3-endpoint", s3Endpoint, "S3 endpoint")
	syncCmd.StringVar(&s3Region, "s3-region", s3Region, "S3 region")
	syncCmd.StringVar(&s3Bucket, "s3-bucket", s3Bucket, "S3 bucket")
	syncCmd.StringVar(&s3AccessKey, "s3-access-key", s3AccessKey, "S3 access key")
	syncCmd.StringVar(&s3SecretKey, "s3-secret-key", s3SecretKey, "S3 secret key")
	syncCmd.BoolVar(&s3PathStyle, "s3-path-style", s3PathStyle, "Use path-style S3 URLs")

	syncConfigCmd.StringVar(&s3Endpoint, "s3-endpoint", s3Endpoint, "S3 endpoint")
	syncConfigCmd.StringVar(&s3Region, "s3-region", s3Region, "S3 region")
	syncConfigCmd.StringVar(&s3Bucket, "s3-bucket", s3Bucket, "S3 bucket")
	syncConfigCmd.StringVar(&s3AccessKey, "s3-access-key", s3AccessKey, "S3 access key")
	syncConfigCmd.StringVar(&s3SecretKey, "s3-secret-key", s3SecretKey, "S3 secret key")
	syncConfigCmd.BoolVar(&s3PathStyle, "s3-path-style", s3PathStyle, "Use path-style S3 URLs")

	// Parse command
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "sync":
		syncCmd.Parse(os.Args[2:])
		handleSync(syncCmd, *syncPackage, *syncVersion, *syncRegistry, *syncMinAge, *syncDeps,
			dbHost, dbPort, dbUser, dbPass, dbName,
			s3Endpoint, s3Region, s3Bucket, s3AccessKey, s3SecretKey, s3PathStyle)

	case "sync-config":
		syncConfigCmd.Parse(os.Args[2:])
		handleSyncConfig(syncConfigCmd, *configFile, *configCategory, *configSyncDeps,
			dbHost, dbPort, dbUser, dbPass, dbName,
			s3Endpoint, s3Region, s3Bucket, s3AccessKey, s3SecretKey, s3PathStyle)

	case "list":
		listCmd.Parse(os.Args[2:])
		handleList(dbHost, dbPort, dbUser, dbPass, dbName)

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Printf("Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func handleSync(cmd *flag.FlagSet, packageName, version, registry string, minAgeDays int, syncDeps bool,
	dbHost string, dbPort int, dbUser, dbPass, dbName string,
	s3Endpoint, s3Region, s3Bucket, s3AccessKey, s3SecretKey string, s3PathStyle bool) {

	if packageName == "" {
		fmt.Println("Error: --package is required")
		cmd.PrintDefaults()
		os.Exit(1)
	}

	// Connect to database
	db, err := database.New(database.Config{
		Host:     dbHost,
		Port:     dbPort,
		User:     dbUser,
		Password: dbPass,
		Database: dbName,
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	log.Println("Connected to database")

	// Create S3 storage
	s3Storage, err := storage.NewS3Storage(storage.S3Config{
		Endpoint:        s3Endpoint,
		Region:          s3Region,
		Bucket:          s3Bucket,
		AccessKeyID:     s3AccessKey,
		SecretAccessKey: s3SecretKey,
		UsePathStyle:    s3PathStyle,
	})
	if err != nil {
		log.Fatalf("Failed to create S3 storage: %v", err)
	}

	log.Println("Connected to S3 storage")

	// Create syncer
	repo := database.NewPackageRepository(db)
	syncer := sync.NewSyncer(sync.Config{
		NPMRegistryURL: registry,
		MinAgeDays:     minAgeDays,
		S3Bucket:       s3Bucket,
		SyncDeps:       syncDeps,
	}, repo, s3Storage)

	// Sync package
	if version != "" {
		log.Printf("Syncing %s@%s (min age: %d days)", packageName, version, minAgeDays)
		if err := syncer.SyncPackage(packageName, version); err != nil {
			log.Fatalf("Sync failed: %v", err)
		}
	} else {
		log.Printf("Syncing all versions of %s (min age: %d days)", packageName, minAgeDays)
		if err := syncer.SyncAllVersions(packageName); err != nil {
			log.Fatalf("Sync failed: %v", err)
		}
	}

	log.Println("Sync completed successfully")
}

func handleList(dbHost string, dbPort int, dbUser, dbPass, dbName string) {
	// Connect to database
	db, err := database.New(database.Config{
		Host:     dbHost,
		Port:     dbPort,
		User:     dbUser,
		Password: dbPass,
		Database: dbName,
	})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Query package stats
	var totalPackages, totalVersions, approvedCount, rejectedCount, pendingCount int
	err = db.QueryRow(`
		SELECT
			COUNT(DISTINCT name) as total_packages,
			COUNT(*) as total_versions,
			COUNT(CASE WHEN status = 'approved' THEN 1 END) as approved_count,
			COUNT(CASE WHEN status = 'rejected' THEN 1 END) as rejected_count,
			COUNT(CASE WHEN status = 'pending' THEN 1 END) as pending_count
		FROM packages
	`).Scan(&totalPackages, &totalVersions, &approvedCount, &rejectedCount, &pendingCount)

	if err != nil {
		log.Fatalf("Failed to query stats: %v", err)
	}

	fmt.Println("=== NPM Mirror Statistics ===")
	fmt.Printf("Total packages:  %d\n", totalPackages)
	fmt.Printf("Total versions:  %d\n", totalVersions)
	fmt.Printf("Approved:        %d\n", approvedCount)
	fmt.Printf("Rejected:        %d\n", rejectedCount)
	fmt.Printf("Pending:         %d\n", pendingCount)
}

func printUsage() {
	fmt.Println("npm-sync - NPM package synchronization tool")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  npm-sync sync --package <name> [--version <version>] [options]")
	fmt.Println("  npm-sync sync-config [--config <file>] [--category <cat>] [options]")
	fmt.Println("  npm-sync list")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  sync         Sync package(s) from npm registry")
	fmt.Println("  sync-config  Sync packages from configuration file")
	fmt.Println("  list         List synced packages statistics")
	fmt.Println("  help         Show this help message")
	fmt.Println()
	fmt.Println("Sync Options:")
	fmt.Println("  --package <name>         Package name to sync (required)")
	fmt.Println("  --version <version>      Specific version (optional, syncs all if omitted)")
	fmt.Println("  --registry <url>         NPM registry URL (default: https://registry.npmjs.org)")
	fmt.Println("  --min-age-days <days>    Minimum package age in days (default: 30)")
	fmt.Println()
	fmt.Println("Sync-Config Options:")
	fmt.Println("  --config <file>          Config file path (default: packages.yaml)")
	fmt.Println("  --category <category>    Only sync this category")
	fmt.Println()
	fmt.Println("Database Options:")
	fmt.Println("  --db-host <host>         Database host (default: localhost)")
	fmt.Println("  --db-port <port>         Database port (default: 3306)")
	fmt.Println("  --db-user <user>         Database user (default: root)")
	fmt.Println("  --db-password <pass>     Database password")
	fmt.Println("  --db-name <name>         Database name (default: npm_mirror)")
	fmt.Println()
	fmt.Println("S3 Options:")
	fmt.Println("  --s3-endpoint <url>      S3 endpoint (default: http://localhost:9000)")
	fmt.Println("  --s3-region <region>     S3 region (default: us-east-1)")
	fmt.Println("  --s3-bucket <bucket>     S3 bucket (default: npm-mirror)")
	fmt.Println("  --s3-access-key <key>    S3 access key (default: minioadmin)")
	fmt.Println("  --s3-secret-key <key>    S3 secret key (default: minioadmin)")
	fmt.Println()
	fmt.Println("Environment Variables:")
	fmt.Println("  DB_HOST, DB_USER, DB_PASSWORD, DB_NAME")
	fmt.Println("  S3_ENDPOINT, S3_REGION, S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY")
	fmt.Println("  NPM_REGISTRY")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  # Sync specific version")
	fmt.Println("  npm-sync sync --package express --version 4.18.0")
	fmt.Println()
	fmt.Println("  # Sync all versions of a package")
	fmt.Println("  npm-sync sync --package lodash")
	fmt.Println()
	fmt.Println("  # Sync all packages from config file")
	fmt.Println("  npm-sync sync-config --config packages.yaml")
	fmt.Println()
	fmt.Println("  # Sync only framework packages")
	fmt.Println("  npm-sync sync-config --category frameworks")
	fmt.Println()
	fmt.Println("  # List synced packages")
	fmt.Println("  npm-sync list")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
