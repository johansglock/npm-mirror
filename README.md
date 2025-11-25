# NPM Registry Mirror

A secure, custom npm registry mirror with enhanced security features including age-based filtering, comprehensive file hashing, and hash-based blacklist filtering.

## ✨ Features

- 🔒 **Security First**: Hash-based blacklist filtering (SHA1 + SHA256) for every file
- ⏰ **Age Filtering**: Only mirrors packages ≥30 days old (configurable)
- 📦 **Complete Audit Trail**: Every file in every package is hashed and logged
- 🚀 **Horizontally Scalable**: Fully stateless architecture
- ☁️ **S3 Compatible**: Works with AWS S3, MinIO, or any S3-compatible storage
- 🔍 **Full Transparency**: MySQL database tracks all packages and files
- 🛠️ **Built in Go**: Fast, efficient, single binary deployment

## 🏗️ Architecture

```
┌────────────────┐
│  npm Registry  │ ← Official registry
└────────┬───────┘
         │
         ▼
   ┌───────────┐
   │ npm-sync  │ ← CLI tool (periodic)
   │  - Fetch  │   • Filters by age
   │  - Filter │   • Hashes all files
   │  - Hash   │   • Checks blacklist
   └─────┬─────┘
         │
    ┌────┴─────┐
    ▼          ▼
┌────────┐  ┌─────┐
│ MySQL  │  │ S3  │
└───┬────┘  └──┬──┘
    │          │
    └────┬─────┘
         ▼
┌──────────────────┐
│ registry-server  │ ← HTTP API (always on)
│  Stateless       │   • npm-compatible
│  Scalable        │   • Serves packages
└────────┬─────────┘
         │
         ▼
  ┌──────────────┐
  │ npm clients  │
  └──────────────┘
```

## 🚀 Quick Start

### 1. Start Infrastructure

```bash
make docker-up
# Starts MySQL and MinIO
```

### 2. Sync a Package

```bash
# Sync specific version
go run ./cmd/npm-sync/main.go sync --package express --version 4.18.2

# Or sync all versions
go run ./cmd/npm-sync/main.go sync --package lodash
```

### 3. Start Registry Server

```bash
go run ./cmd/registry-server/main.go
```

### 4. Use Your Mirror

```bash
# Configure npm
npm config set registry http://localhost:4000

# Install packages
npm install express
```

## 📦 Components

### `registry-server` - HTTP API Service

Long-running stateless HTTP server serving npm-compatible API.

**Features:**
- Fully stateless (scale to 100s of instances)
- npm-compatible endpoints
- Streams tarballs from S3
- Metadata from MySQL

**Endpoints:**
```
GET /:package              - Package metadata (all versions)
GET /:package/:version     - Specific version metadata
GET /:package/-/:tarball   - Download tarball from S3
GET /health                - Health check
```

### `npm-sync` - CLI Sync Tool

Command-line tool for syncing packages from npm registry.

**Features:**
- Age-based filtering (≥30 days)
- File-level hashing (SHA1 + SHA256)
- Blacklist checking
- S3 upload + MySQL logging
- Comprehensive audit trail

**Usage:**
```bash
npm-sync sync --package <name> [--version <version>]
npm-sync list
npm-sync help
```

## 🗄️ Database Schema

- **`packages`** - Package metadata, status, S3 location
- **`package_files`** - Every file with SHA1/SHA256 hashes
- **`hash_blacklist`** - Blocked file hashes with reason
- **`sync_log`** - Complete sync operation audit trail

## 🔧 Configuration

See [`.env.example`](.env.example) for all configuration options.

**Key Settings:**
```bash
# Database
DB_HOST=localhost
DB_USER=npm
DB_PASSWORD=npmpassword

# S3/MinIO
S3_ENDPOINT=http://localhost:9000
S3_BUCKET=npm-mirror

# Sync behavior
MIN_AGE_DAYS=30  # Only mirror packages this old
```

## 📖 Documentation

- **[USAGE.md](USAGE.md)** - Complete usage guide
- **[mysql/schema.sql](mysql/schema.sql)** - Database schema

## 🛠️ Development

```bash
make help              # Show all commands
make docker-up         # Start MySQL + MinIO
make build             # Build binaries
make sync-express      # Test sync
make list-packages     # Show stats
make docker-down       # Stop services
```

## 🚀 Production Deployment

### Build

```bash
make build
# Or build Docker images
make docker-build
```

### Deploy Registry (Stateless)

```bash
# Run multiple instances behind load balancer
./registry-server --addr :4000

# Kubernetes - scale to N replicas
kubectl scale deployment npm-mirror-registry --replicas=10
```

### Schedule Sync Jobs

```bash
# Cron
0 2 * * * /usr/local/bin/npm-sync sync --package express

# Or Kubernetes CronJob (see USAGE.md)
```

## 🔒 Security Features

| Feature | Description |
|---------|-------------|
| **Age Filtering** | Only mirrors packages ≥30 days old |
| **File Hashing** | SHA1 + SHA256 for every file |
| **Blacklist** | Block packages with known bad hashes |
| **Path Sanitization** | Prevents directory traversal |
| **Integrity Checks** | Stores npm's SHA512 integrity |
| **Audit Logging** | Complete sync operation history |

## 📊 Scaling

- **Registry Server**: Fully stateless, scale horizontally to 100+ instances
- **Sync Workers**: Run multiple workers in parallel for different packages
- **Storage**: S3 provides unlimited scalability
- **Database**: MySQL read replicas for high read throughput

## 🤝 Contributing

Built with:
- **Go 1.21+**
- **MySQL 8.0**
- **MinIO / AWS S3**
- Standard library (minimal dependencies)

## 📝 License

MIT License - See LICENSE file for details

## 🙏 Trusted Third-Party Software

- **MySQL** - Trusted open-source database
- **MinIO** - Trusted S3-compatible storage (AGPLv3)
- **AWS SDK for Go** - Official AWS library
- **Gorilla Mux** - Popular Go HTTP router

All sync and filtering logic is custom-written for full transparency.
