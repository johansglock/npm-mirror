# NPM Mirror - Usage Guide

## Quick Start

### 1. Start Infrastructure

```bash
# Start MySQL and MinIO
make docker-up

# Or manually
docker-compose up -d
```

### 2. Sync Your First Package

```bash
# Sync a specific version (recommended for testing)
go run ./cmd/npm-sync/main.go sync --package express --version 4.18.2

# Sync all versions of a package
go run ./cmd/npm-sync/main.go sync --package lodash
```

### 3. Start the Registry Server

```bash
# In another terminal
go run ./cmd/registry-server/main.go
```

### 4. Use the Registry

```bash
# Test health endpoint
curl http://localhost:4000/health

# Fetch package metadata
curl http://localhost:4000/express | jq .

# Configure npm to use your mirror
npm config set registry http://localhost:4000

# Install packages
npm install express
```

## Architecture Overview

```
┌────────────────┐
│  npm Registry  │  (Official registry)
└────────┬───────┘
         │
         ▼
   ┌───────────┐
   │ npm-sync  │  (CLI tool - run periodically)
   │  - Fetch  │
   │  - Filter │
   │  - Hash   │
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
│ registry-server  │  (HTTP API - always running)
│  - Serves npm    │
│    compatible    │
│    API           │
└────────┬─────────┘
         │
         ▼
  ┌──────────────┐
  │ npm clients  │
  └──────────────┘
```

## Components

### 1. registry-server (HTTP Service)

Long-running HTTP server that serves npm-compatible package metadata.

**Features:**
- Fully stateless (can scale horizontally)
- npm-compatible API endpoints
- Streams tarballs from S3
- Metadata from MySQL

**Endpoints:**
- `GET /:package` - Package metadata (all versions)
- `GET /:package/:version` - Specific version metadata
- `GET /:package/-/:tarball.tgz` - Download tarball
- `GET /health` - Health check

**Running:**
```bash
# Development
go run ./cmd/registry-server/main.go

# With custom config
go run ./cmd/registry-server/main.go \
  --addr :8080 \
  --base-url http://my-mirror.com \
  --db-host mysql.example.com \
  --db-user npm \
  --db-password secret

# Production (built binary)
./registry-server --addr :4000
```

### 2. npm-sync (CLI Tool)

Command-line tool for syncing packages from npm registry.

**Features:**
- Age-based filtering (only packages ≥30 days old)
- Complete file-level hashing (SHA1 + SHA256)
- Blacklist checking before approval
- S3 upload with MySQL logging

**Commands:**

```bash
# Sync specific version
npm-sync sync --package express --version 4.18.2

# Sync all versions
npm-sync sync --package lodash

# Sync with custom age requirement (60 days)
npm-sync sync --package react --min-age-days 60

# List statistics
npm-sync list

# Help
npm-sync help
```

## Configuration

### Environment Variables

Create a `.env` file (copy from `.env.example`):

```bash
# Database
DB_HOST=localhost
DB_PORT=3306
DB_USER=npm
DB_PASSWORD=npmpassword
DB_NAME=npm_mirror

# S3/MinIO
S3_ENDPOINT=http://localhost:9000
S3_REGION=us-east-1
S3_BUCKET=npm-mirror
S3_ACCESS_KEY=minioadmin
S3_SECRET_KEY=minioadmin

# NPM
NPM_REGISTRY=https://registry.npmjs.org

# Server
SERVER_ADDR=:4000
SERVER_BASE_URL=http://localhost:4000
```

### Command-line Flags

Both tools support flags that override environment variables:

```bash
# Database flags
--db-host <host>
--db-port <port>
--db-user <user>
--db-password <pass>
--db-name <name>

# S3 flags
--s3-endpoint <url>
--s3-region <region>
--s3-bucket <bucket>
--s3-access-key <key>
--s3-secret-key <key>

# Sync-specific
--package <name>
--version <version>
--registry <url>
--min-age-days <days>

# Server-specific
--addr <:port>
--base-url <url>
```

## Hash-Based Blacklist Filtering

### Adding Blacklist Entries

```sql
-- Add a blacklisted SHA256 hash
INSERT INTO hash_blacklist (sha256_hash, reason, source, severity)
VALUES (
  'abc123...',
  'Known malware - cryptocurrency miner',
  'manual',
  'critical'
);

-- Add a blacklisted SHA1 hash
INSERT INTO hash_blacklist (sha1_hash, reason, source, severity)
VALUES (
  'def456...',
  'Suspicious obfuscated code',
  'scanner',
  'high'
);
```

### Checking Blacklisted Packages

```sql
-- View packages with blacklisted files
SELECT * FROM v_packages_with_blacklisted_files;

-- Find rejected packages
SELECT name, version, rejection_reason, synced_at
FROM packages
WHERE status = 'rejected'
ORDER BY synced_at DESC;
```

## Database Management

### Viewing Statistics

```bash
# Use CLI
make list-packages

# Or directly query
make db-stats
```

### SQL Queries

```sql
-- Package statistics
SELECT * FROM v_package_stats;

-- Recent syncs
SELECT package_name, package_version, operation, status, message
FROM sync_log
ORDER BY created_at DESC
LIMIT 20;

-- Largest packages
SELECT name, version, tarball_size / 1024 / 1024 as size_mb
FROM packages
ORDER BY tarball_size DESC
LIMIT 10;

-- File hash lookup
SELECT p.name, p.version, pf.file_path, pf.sha256_hash
FROM package_files pf
JOIN packages p ON pf.package_id = p.id
WHERE pf.sha256_hash = 'abc123...';
```

### Database Shell

```bash
# Open MySQL shell
make db-shell

# Or manually
mysql -h localhost -u npm -pnpmpassword npm_mirror
```

## Production Deployment

### 1. Build Binaries

```bash
# Build locally
make build

# Or build Docker images
make docker-build
```

### 2. Deploy Registry Server

**Docker:**
```bash
docker run -d \
  --name npm-mirror-registry \
  -p 4000:4000 \
  -e DB_HOST=mysql.prod \
  -e DB_USER=npm \
  -e DB_PASSWORD=secret \
  -e S3_ENDPOINT=https://s3.amazonaws.com \
  -e S3_BUCKET=npm-mirror-prod \
  npm-mirror-registry:latest
```

**Kubernetes:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: npm-mirror-registry
spec:
  replicas: 3  # Scale horizontally
  selector:
    matchLabels:
      app: npm-mirror-registry
  template:
    metadata:
      labels:
        app: npm-mirror-registry
    spec:
      containers:
      - name: registry
        image: npm-mirror-registry:latest
        ports:
        - containerPort: 4000
        env:
        - name: DB_HOST
          value: mysql.prod
        - name: S3_ENDPOINT
          value: https://s3.amazonaws.com
```

### 3. Schedule Sync Jobs

**Cron:**
```bash
# Add to crontab
# Sync popular packages daily
0 2 * * * /usr/local/bin/npm-sync sync --package express
0 3 * * * /usr/local/bin/npm-sync sync --package react
```

**Kubernetes CronJob:**
```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: npm-sync-express
spec:
  schedule: "0 2 * * *"  # Daily at 2 AM
  jobTemplate:
    spec:
      template:
        spec:
          containers:
          - name: sync
            image: npm-mirror-sync:latest
            args: ["sync", "--package", "express"]
            env:
            - name: DB_HOST
              value: mysql.prod
          restartPolicy: OnFailure
```

## Monitoring and Logging

### Sync Logs

All sync operations are logged to the `sync_log` table:

```sql
-- Recent errors
SELECT * FROM sync_log
WHERE status = 'failure'
ORDER BY created_at DESC
LIMIT 10;

-- Sync duration analysis
SELECT operation, AVG(duration_ms) as avg_ms, MAX(duration_ms) as max_ms
FROM sync_log
WHERE status = 'success'
GROUP BY operation;

-- Packages by status
SELECT status, COUNT(*) as count
FROM packages
GROUP BY status;
```

### Health Monitoring

```bash
# Health check endpoint
curl http://localhost:4000/health

# Or npm's ping endpoint
curl http://localhost:4000/-/ping
```

### Metrics (Future Enhancement)

Consider adding Prometheus metrics:
- Request count/duration
- Package download count
- Cache hit/miss rates
- Sync success/failure rates

## Scaling

### Registry Server

The registry server is **fully stateless** and can be scaled horizontally:

```bash
# Run multiple instances behind a load balancer
./registry-server --addr :4000 &
./registry-server --addr :4001 &
./registry-server --addr :4002 &

# Or use Kubernetes HPA
kubectl autoscale deployment npm-mirror-registry --min=3 --max=10 --cpu-percent=70
```

### Sync Workers

Run multiple sync workers in parallel:

```bash
# Sync different packages concurrently
npm-sync sync --package express &
npm-sync sync --package react &
npm-sync sync --package lodash &
npm-sync sync --package webpack &
```

Or use a job queue (BullMQ, etc.) for coordinated work distribution.

## Security Considerations

1. **Hash Verification**: All files are hashed with SHA1 + SHA256
2. **Age Filtering**: Only packages ≥30 days old (configurable)
3. **Blacklist Checking**: Files checked against hash blacklist before approval
4. **Path Sanitization**: Directory traversal attempts are blocked
5. **Integrity Verification**: npm's SHA512 integrity stored for verification

## Troubleshooting

### Package Not Found

```bash
# Check if package is synced
npm-sync list

# Check database
mysql -e "SELECT * FROM packages WHERE name='express';" npm_mirror

# Check sync logs
mysql -e "SELECT * FROM sync_log WHERE package_name='express' ORDER BY created_at DESC LIMIT 5;" npm_mirror
```

### S3 Connection Issues

```bash
# Test MinIO connection
curl http://localhost:9000/minio/health/live

# Test S3 access
aws s3 ls s3://npm-mirror --endpoint-url http://localhost:9000
```

### Database Connection Issues

```bash
# Test MySQL connection
mysql -h localhost -u npm -pnpmpassword -e "SELECT 1;"

# Check if schema exists
mysql -h localhost -u npm -pnpmpassword npm_mirror -e "SHOW TABLES;"
```

## Examples

### Example 1: Sync and Use Express

```bash
# Start infrastructure
make docker-up

# Sync express
go run ./cmd/npm-sync/main.go sync --package express --version 4.18.2

# Start registry
go run ./cmd/registry-server/main.go &

# Configure npm
npm config set registry http://localhost:4000

# Install
npm install express
```

### Example 2: Batch Sync Popular Packages

```bash
#!/bin/bash
packages=(
  "express"
  "react"
  "lodash"
  "axios"
  "typescript"
)

for pkg in "${packages[@]}"; do
  echo "Syncing $pkg..."
  npm-sync sync --package "$pkg"
done
```

### Example 3: Check for Vulnerabilities

```bash
# Add known bad hashes to blacklist
cat known_malware_hashes.txt | while read hash; do
  mysql npm_mirror -e "INSERT INTO hash_blacklist (sha256_hash, reason, source, severity)
    VALUES ('$hash', 'Known malware', 'security-scanner', 'critical');"
done

# Re-scan existing packages
mysql npm_mirror -e "SELECT * FROM v_packages_with_blacklisted_files;"
```

## Next Steps

1. **Add More Packages**: Sync packages you need
2. **Automate Sync**: Set up cron jobs or Kubernetes CronJobs
3. **Monitor**: Set up logging and alerting
4. **Scale**: Add more registry-server replicas
5. **Secure**: Add authentication, rate limiting, etc.
