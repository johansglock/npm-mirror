# Quick Start Guide

Get your npm mirror running in 5 minutes!

## Prerequisites

- Go 1.21+ installed
- Docker and Docker Compose installed
- 2GB free disk space

## Step 1: Clone and Build

```bash
git clone https://github.com/johansglock/npm-mirror.git
cd npm-mirror

# Build binaries
make build
```

## Step 2: Start Infrastructure

```bash
# Start MySQL and MinIO
make docker-up

# Wait ~10 seconds for services to be ready
```

You now have:
- MySQL running on `localhost:3306` (user: `npm`, pass: `npmpassword`)
- MinIO running on `localhost:9000` (user: `minioadmin`, pass: `minioadmin`)
- MinIO Console on `localhost:9001`

## Step 3: Sync Your First Package

```bash
# Sync Express.js v4.18.2 (specific version - recommended for testing)
./bin/npm-sync sync --package express --version 4.18.2

# This will:
# 1. Download the package from npm
# 2. Check if it's at least 30 days old ✓
# 3. Extract and hash all files (SHA1 + SHA256)
# 4. Check hashes against blacklist
# 5. Upload to MinIO
# 6. Log everything to MySQL
```

Expected output:
```
2024/11/25 21:00:00 Starting sync for express@4.18.2
2024/11/25 21:00:01 Downloading tarball for express@4.18.2
2024/11/25 21:00:02 Extracting and hashing files for express@4.18.2
2024/11/25 21:00:03 Checking blacklist for express@4.18.2
2024/11/25 21:00:04 Uploading to S3: express@4.18.2
2024/11/25 21:00:05 Storing file hashes for express@4.18.2
2024/11/25 21:00:05 Successfully synced express@4.18.2
```

## Step 4: Start Registry Server

```bash
# In a new terminal
./bin/registry-server

# Or run in background
./bin/registry-server > registry.log 2>&1 &
```

Expected output:
```
2024/11/25 21:00:10 Connected to database
2024/11/25 21:00:10 Connected to S3 storage
2024/11/25 21:00:10 Starting npm registry server at :4000
```

## Step 5: Test the Mirror

```bash
# Test health endpoint
curl http://localhost:4000/health
# {"status":"ok"}

# Get package metadata
curl http://localhost:4000/express | jq .name
# "express"

# See all versions
curl http://localhost:4000/express | jq '.versions | keys'
# ["4.18.2"]
```

## Step 6: Use with npm

```bash
# Create a test project
mkdir test-project && cd test-project
npm init -y

# Configure npm to use your mirror
npm config set registry http://localhost:4000

# Install the package
npm install express

# Success! The package was installed from your mirror
```

## What Just Happened?

1. **Package Sync**: The `npm-sync` CLI tool:
   - Downloaded express@4.18.2 from npmjs.org
   - Verified it's >30 days old
   - Extracted and hashed **every file** (44 files in express)
   - Checked all hashes against your blacklist (none matched)
   - Uploaded the tarball to MinIO (S3-compatible storage)
   - Logged all file hashes to MySQL

2. **Registry Server**: The `registry-server` HTTP API:
   - Read package metadata from MySQL
   - Served npm-compatible JSON to your npm client
   - Streamed the tarball from MinIO when needed

3. **npm Client**: Your npm install:
   - Queried your mirror for express metadata
   - Downloaded the tarball from your mirror
   - Verified the integrity hash
   - Installed successfully!

## Next Steps

### Sync More Packages

```bash
# Sync a specific version
./bin/npm-sync sync --package lodash --version 4.17.21

# Sync ALL versions of a package (may take time for large packages)
./bin/npm-sync sync --package react

# Sync with custom age requirement (60 days)
./bin/npm-sync sync --package typescript --min-age-days 60
```

### View Statistics

```bash
# Show package statistics
./bin/npm-sync list

# Output:
# === NPM Mirror Statistics ===
# Total packages:  3
# Total versions:  3
# Approved:        3
# Rejected:        0
# Pending:         0
```

### Inspect the Database

```bash
# Open MySQL shell
make db-shell

# Or directly
mysql -h localhost -u npm -pnpmpassword npm_mirror
```

Try these queries:
```sql
-- View all packages
SELECT name, version, status, tarball_size FROM packages;

-- View file hashes for express
SELECT file_path, sha256_hash
FROM package_files pf
JOIN packages p ON pf.package_id = p.id
WHERE p.name = 'express'
LIMIT 10;

-- View sync logs
SELECT package_name, operation, status, message
FROM sync_log
ORDER BY created_at DESC
LIMIT 10;
```

### Add a Hash to Blacklist

```sql
-- Block a specific file hash
INSERT INTO hash_blacklist (sha256_hash, reason, source, severity)
VALUES (
  'abc123...',
  'Known malware - cryptocurrency miner',
  'manual',
  'critical'
);

-- Now if you try to sync a package with that hash, it will be rejected
```

### Scale the Registry

The registry server is fully stateless - run multiple instances:

```bash
# Terminal 1
./bin/registry-server --addr :4000 &

# Terminal 2
./bin/registry-server --addr :4001 &

# Terminal 3
./bin/registry-server --addr :4002 &

# Add a load balancer in front (nginx, haproxy, etc.)
```

### Production Deployment

For production, you'll want to:

1. **Use real S3** instead of MinIO
2. **Deploy to Kubernetes** with multiple replicas
3. **Add monitoring** (Prometheus, Grafana)
4. **Set up automated sync** with CronJobs
5. **Add authentication** to your registry
6. **Use HTTPS** with proper certificates

See [USAGE.md](USAGE.md) for detailed production deployment guide.

## Troubleshooting

### "Package not found" error

The package hasn't been synced yet. Run:
```bash
./bin/npm-sync sync --package <package-name>
```

### "Too new" warning

The package is less than 30 days old. Options:
- Wait until it's older
- Override with `--min-age-days 0` (not recommended)

### MinIO connection error

Check MinIO is running:
```bash
curl http://localhost:9000/minio/health/live
```

### MySQL connection error

Check MySQL is running:
```bash
docker ps | grep mysql
```

## Architecture Recap

```
Your npm CLI
     ↓
Registry Server (Go) ← Stateless, scalable
     ↓
     ├→ MySQL (metadata)
     └→ MinIO/S3 (tarballs)
          ↑
     npm-sync CLI (Go) ← Run periodically
          ↑
     npm Registry (official)
```

## Key Features Enabled

✅ **Age Filtering**: Only packages ≥30 days old (configurable)
✅ **File Hashing**: SHA1 + SHA256 for every file in every package
✅ **Blacklist**: Block packages with known malicious file hashes
✅ **Audit Trail**: Complete logging of all sync operations
✅ **Scalability**: Stateless architecture, scale to 100+ instances
✅ **S3 Compatible**: Works with any S3-compatible storage

## Clean Up

When you're done testing:

```bash
# Stop services
make docker-down

# Remove all data (WARNING: deletes everything)
make docker-clean
```

## Questions?

- Full documentation: [USAGE.md](USAGE.md)
- Database schema: [mysql/schema.sql](mysql/schema.sql)
- Issues: https://github.com/johansglock/npm-mirror/issues
