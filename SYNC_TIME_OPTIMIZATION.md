# Sync Time Optimization

This document explains how to dramatically reduce sync time by limiting the number of versions synced per package.

## The Problem

**Example: React Package**
- Total versions published: 2,378
- Stable versions: 462 (after filtering)
- Most recent 10: **Good enough for 99% of use cases**

**Syncing all 462 stable versions:**
- Downloads: 462 tarballs
- Extracts: ~10,000 files
- Hashes: ~10,000 files × 2 hashes each
- Database: 462 package records + ~10,000 file records
- Time: ~15-20 minutes for React alone

**Reality:** Most users only need the latest 5-10 versions!

---

## Solution: Version Limiting

### Option 1: `max_versions_per_package` (RECOMMENDED)

Sync only the N most recent stable versions of each package.

```yaml
global:
  stable_only: true
  max_versions_per_package: 10  # Keep 10 most recent stable versions
```

**How it works:**
1. Fetches all version metadata
2. Filters out unstable versions
3. Sorts by publish date (newest first)
4. Takes only the first N versions
5. Syncs those

**Example:**
- React: 462 stable → 10 most recent
- Lodash: 114 stable → 10 most recent
- Express: 100 stable → 10 most recent

---

### Option 2: `only_latest` (FASTEST)

Sync ONLY the latest version of each package.

```yaml
global:
  stable_only: true
  only_latest: true  # Sync latest version only
```

**How it works:**
1. Uses npm's dist-tags to get "latest" version
2. Syncs only that one version

**Example:**
- React: 1 version (18.3.1 or latest)
- Lodash: 1 version (4.17.21 or latest)
- Express: 1 version (4.19.2 or latest)

---

## Configuration Presets

### Preset 1: **Minimal** (Latest Only)
**File:** `configs/minimal-latest-only.yaml`
```yaml
global:
  stable_only: true
  only_latest: true
```

**Stats:**
- Versions synced: ~1,000 (1 per package)
- Dependencies: ~5,000 total
- Storage: ~1-2 GB
- Sync time: **~30 minutes**
- Use case: Minimal mirror, latest packages only

---

### Preset 2: **Recommended** (Top 10)
**File:** `configs/recommended-top10.yaml` or `top1000-packages.yaml` (default)
```yaml
global:
  stable_only: true
  max_versions_per_package: 10
```

**Stats:**
- Versions synced: ~10,000 (10 per package)
- Dependencies: ~30,000 total
- Storage: ~10-15 GB
- Sync time: **~2-4 hours**
- Use case: Production mirror with recent version history

---

### Preset 3: **Aggressive** (Top 50)
**File:** `configs/aggressive-top50.yaml`
```yaml
global:
  stable_only: true
  max_versions_per_package: 50
```

**Stats:**
- Versions synced: ~50,000 (50 per package)
- Dependencies: ~150,000 total
- Storage: ~50-60 GB
- Sync time: **~10-20 hours**
- Use case: Comprehensive mirror with deep history

---

### Preset 4: **Complete** (All Stable)
```yaml
global:
  stable_only: true
  max_versions_per_package: 0  # 0 = unlimited
```

**Stats:**
- Versions synced: ~100,000-200,000 (all stable)
- Dependencies: ~500,000+ total
- Storage: ~100-150 GB
- Sync time: **~48-72 hours**
- Use case: Archive mirror, full historical data

---

## Comparison Table

| Preset | Versions | Storage | Sync Time | Use Case |
|--------|----------|---------|-----------|----------|
| Latest Only | 1K | 2 GB | 30 min | Minimal |
| Top 10 (Recommended) | 10K | 15 GB | 2-4 hrs | Production |
| Top 50 | 50K | 60 GB | 10-20 hrs | Comprehensive |
| All Stable | 200K | 150 GB | 48-72 hrs | Archive |

---

## Time Breakdown Example: Top 1000 Packages

### Without Limiting (All Stable Versions)
```
Step 1: Fetch metadata for 1000 packages:    ~5 minutes
Step 2: Queue 100,000+ versions:              ~2 minutes
Step 3: Download 100,000 tarballs:            ~20 hours
Step 4: Extract and hash files:               ~15 hours
Step 5: Check blacklist (500K files):         ~5 hours
Step 6: Upload to S3:                         ~10 hours
Step 7: Write to database:                    ~2 hours
Total: 54 hours (2.25 days)
```

### With max_versions_per_package: 10
```
Step 1: Fetch metadata for 1000 packages:    ~5 minutes
Step 2: Sort and limit to 10,000 versions:   ~1 minute
Step 3: Download 10,000 tarballs:             ~2 hours
Step 4: Extract and hash files:               ~1.5 hours
Step 5: Check blacklist (50K files):          ~30 minutes
Step 6: Upload to S3:                         ~1 hour
Step 7: Write to database:                    ~15 minutes
Total: 5.5 hours
```

**Improvement: 90% faster!**

---

### With only_latest: true
```
Step 1: Fetch metadata for 1000 packages:    ~5 minutes
Step 2: Get latest version tags:              ~30 seconds
Step 3: Download 1,000 tarballs:              ~15 minutes
Step 4: Extract and hash files:               ~10 minutes
Step 5: Check blacklist (5K files):           ~3 minutes
Step 6: Upload to S3:                         ~5 minutes
Step 7: Write to database:                    ~2 minutes
Total: 40 minutes
```

**Improvement: 98% faster!**

---

## Recommended Strategy

### Phase 1: Initial Sync (Latest Only)
Get your mirror operational quickly:
```yaml
global:
  only_latest: true
  stable_only: true
  concurrency: 10
```

**Time:** ~40 minutes
**Result:** Working mirror with latest versions

---

### Phase 2: Add Recent History (Top 10)
Expand to recent version history:
```yaml
global:
  max_versions_per_package: 10
  stable_only: true
  concurrency: 10
```

**Time:** ~4 hours (adds 9 more versions per package)
**Result:** Production-ready with version history

---

### Phase 3: Optional Deep Archive (Top 50+)
If you need historical versions:
```yaml
global:
  max_versions_per_package: 50
  stable_only: true
  concurrency: 5  # Lower to reduce load
```

**Time:** ~12 hours (adds 40 more versions per package)
**Result:** Comprehensive archive

---

## Per-Package Overrides

Override limits for specific packages:

```yaml
global:
  max_versions_per_package: 10
  stable_only: true

packages:
  - name: react
    versions: all
    max_versions_per_package: 50  # Keep more React versions

  - name: legacy-package
    versions: all
    only_latest: true  # Only latest for this one
```

*(Note: Per-package overrides not yet implemented - coming soon)*

---

## Command Examples

### Sync with Latest Only
```bash
./bin/npm-sync sync-config \
  --config configs/minimal-latest-only.yaml \
  --db-user npm --db-password npmpassword \
  --s3-bucket npm-mirror \
  --sync-deps=true
```

### Sync with Top 10 (Recommended)
```bash
./bin/npm-sync sync-config \
  --config top1000-packages.yaml \
  --db-user npm --db-password npmpassword \
  --s3-bucket npm-mirror \
  --sync-deps=true
```

### Sync with Top 50
```bash
./bin/npm-sync sync-config \
  --config configs/aggressive-top50.yaml \
  --db-user npm --db-password npmpassword \
  --s3-bucket npm-mirror \
  --sync-deps=true
```

---

## Monitoring Progress

### Check versions queued
```bash
tail -f /tmp/top1000-sync.log | grep "Queued.*versions for"
```

### Check versions limited
```bash
tail -f /tmp/top1000-sync.log | grep "Limiting.*from"
```

### Database stats
```sql
SELECT
  COUNT(DISTINCT name) as packages,
  COUNT(*) as versions,
  ROUND(SUM(tarball_size)/1024/1024, 2) as mb_total
FROM packages
WHERE status = 'approved';
```

---

## Storage Projections

### Top 1000 Packages

| Config | Packages | Versions | Dependencies | Total Versions | Storage |
|--------|----------|----------|--------------|----------------|---------|
| Latest Only | 1,000 | 1,000 | ~4,000 | ~5,000 | 1-2 GB |
| Top 3 | 1,000 | 3,000 | ~8,000 | ~11,000 | 3-5 GB |
| Top 10 | 1,000 | 10,000 | ~20,000 | ~30,000 | 10-15 GB |
| Top 20 | 1,000 | 20,000 | ~40,000 | ~60,000 | 20-30 GB |
| Top 50 | 1,000 | 50,000 | ~100,000 | ~150,000 | 50-70 GB |
| All Stable | 1,000 | 100,000 | ~400,000 | ~500,000 | 100-150 GB |

---

## Best Practices

1. **Start small** - Use `only_latest: true` for initial testing
2. **Expand gradually** - Move to `max_versions_per_package: 10` for production
3. **Monitor storage** - Check S3 and database size regularly
4. **Adjust based on usage** - If users need more history, increase limit
5. **Clean old versions** - Periodically remove ancient versions
6. **Use stable_only: true** - Always filter out unstable versions

---

## Incremental Updates

After initial sync, run daily to get new versions:

```bash
# Cron job: Daily at 2 AM
0 2 * * * /path/to/bin/npm-sync sync-config --config top1000-packages.yaml ...
```

**Incremental sync time:** ~10-30 minutes (only syncs new versions)

---

## Summary

### Key Takeaways

1. **Latest only:** 40 minutes, 2 GB, perfect for getting started
2. **Top 10:** 4 hours, 15 GB, recommended for production
3. **Top 50:** 12 hours, 60 GB, comprehensive archive
4. **All stable:** 48+ hours, 150 GB, full history

### Recommendation

**Start here:**
```yaml
global:
  min_age_days: 30
  stable_only: true
  max_versions_per_package: 10
  concurrency: 10
```

**Results:**
- ✅ Fast sync (2-4 hours vs 48+ hours)
- ✅ Reasonable storage (15 GB vs 150 GB)
- ✅ Recent version history (10 versions per package)
- ✅ Production ready
- ✅ 90% time savings!
