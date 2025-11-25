# Version Filtering

This document explains how to filter which package versions get synced to your npm mirror.

## Problem

NPM packages often have hundreds or thousands of versions, including:
- **Experimental builds**: 0.0.0-experimental-abc123
- **Canary releases**: 19.3.0-canary-def456
- **Alpha/Beta/RC**: 2.0.0-alpha.1, 3.0.0-beta.2, 4.0.0-rc.1
- **Nightly builds**: 1.0.0-nightly-20251023
- **Old deprecated versions**: Ancient versions from 2010

**Example:** React has 2,378 versions, but 1,916 (80%) are unstable/experimental!

Syncing all these wastes:
- Database storage (millions of unnecessary records)
- S3 storage (gigabytes of tarballs)
- Sync time (hours of processing)
- Bandwidth (downloading/uploading unstable releases)

---

## Solution: Version Filters

### Global Filters

Add filters to `global:` section in your config file:

```yaml
global:
  min_age_days: 30
  registry: https://registry.npmjs.org
  concurrency: 5

  # Filter options
  stable_only: true        # Exclude unstable versions
  exclude_patterns:        # Custom patterns to exclude
    - "legacy"
    - "deprecated"
    - "old"
```

---

## Filter Options

### 1. `stable_only: true`

Excludes versions containing these patterns (case-insensitive):
- `alpha` - Alpha releases (1.0.0-alpha.1)
- `beta` - Beta releases (2.0.0-beta.3)
- `rc` - Release candidates (3.0.0-rc.2)
- `canary` - Canary builds (19.3.0-canary-abc123)
- `experimental` - Experimental builds (0.0.0-experimental-def456)
- `dev` - Development versions (1.0.0-dev)
- `next` - Next channel releases (5.0.0-next.1)
- `pre` - Pre-releases (1.0.0-pre.1)
- `preview` - Preview releases (2.0.0-preview.1)
- `snapshot` - Snapshot builds (1.0.0-snapshot)
- `nightly` - Nightly builds (1.0.0-nightly-20251023)
- `insider`/`insiders` - Insider builds

**Example:**
```yaml
stable_only: true
```

**Result:** Only syncs stable production releases like `4.17.21`, `18.2.0`, `1.0.0`

---

### 2. `exclude_patterns: []`

Additional custom patterns to exclude. Checks if version contains the pattern (case-insensitive).

**Example:**
```yaml
exclude_patterns:
  - "legacy"      # Excludes: 1.0.0-legacy, legacy-1.0.0
  - "deprecated"  # Excludes: 2.0.0-deprecated
  - "old"         # Excludes: old-1.0.0
  - "test"        # Excludes: 1.0.0-test
```

---

## Configuration Examples

### Minimal - Only Stable Versions

```yaml
global:
  min_age_days: 30
  stable_only: true
```

**Result:** Syncs only stable versions 30+ days old

---

### Conservative - Very Strict

```yaml
global:
  min_age_days: 90       # 3 months old
  stable_only: true
  exclude_patterns:
    - "legacy"
    - "deprecated"
    - "old"
```

**Result:** Only syncs proven, stable, 90+ day old versions

---

### Aggressive - Sync Everything

```yaml
global:
  min_age_days: 0
  stable_only: false
  # No exclude_patterns
```

**Result:** Syncs ALL versions (not recommended)

---

### Recommended for Production

```yaml
global:
  min_age_days: 30       # 30 days maturity
  stable_only: true      # Exclude unstable
  concurrency: 5
```

---

## Impact Analysis

### React Example (without filtering)
```
Total versions: 2,378
Unstable: 1,916 (80%)
Stable: 462 (20%)

Storage wasted:
- Database: ~1,916 package records + ~50,000 file records
- S3: ~500 MB of experimental tarballs
- Sync time: ~2 hours processing unstable versions
```

### React Example (with stable_only: true)
```
Total versions: 462
Unstable: 0
Stable: 462 (100%)

Storage saved:
- Database: 80% reduction in records
- S3: 500 MB saved
- Sync time: 2 hours saved
```

### Top 1000 Packages Projection

**Without filtering:**
- Estimated versions: 50,000-100,000
- Unstable: ~40,000-80,000 (80%)
- Storage: 50-100 GB
- Sync time: 48-72 hours

**With stable_only: true:**
- Estimated versions: 10,000-20,000
- Unstable: 0
- Storage: 10-20 GB
- Sync time: 10-15 hours
- **80% reduction in everything!**

---

## Per-Package Override

You can override filters per package (future feature):

```yaml
packages:
  - name: react
    versions: all
    stable_only: true    # Override global setting

  - name: next
    versions: all
    stable_only: false   # Allow canary for Next.js
    exclude_patterns:
      - "legacy"
```

---

## Testing Filters

Test what versions would be synced:

```bash
# Get all React versions
curl -s https://registry.npmjs.org/react | jq -r '.versions | keys[]' > /tmp/react-all.txt

# Count totals
wc -l /tmp/react-all.txt

# Count unstable (that would be filtered)
grep -iE 'alpha|beta|rc|canary|experimental|dev|next|pre|preview|snapshot|nightly|insider' /tmp/react-all.txt | wc -l

# See what would be synced (stable only)
grep -viE 'alpha|beta|rc|canary|experimental|dev|next|pre|preview|snapshot|nightly|insider' /tmp/react-all.txt
```

---

## Database Cleanup

Remove already-synced unstable versions:

```sql
-- Show unstable versions
SELECT name, COUNT(*) as unstable_count
FROM packages
WHERE version REGEXP '(alpha|beta|rc|canary|experimental|dev|next|pre|preview|snapshot|nightly|insider)'
GROUP BY name
ORDER BY unstable_count DESC
LIMIT 20;

-- Delete unstable versions (CAREFUL!)
DELETE FROM packages
WHERE status = 'approved'
  AND version REGEXP '(alpha|beta|rc|canary|experimental|dev|next|pre|preview|snapshot|nightly|insider)';

-- Reclaim space
OPTIMIZE TABLE packages;
OPTIMIZE TABLE package_files;
```

---

## Monitoring

Check filtering effectiveness:

```sql
-- Versions synced per package
SELECT name, COUNT(*) as version_count
FROM packages
WHERE status = 'approved'
GROUP BY name
ORDER BY version_count DESC
LIMIT 20;

-- Sync log for filtered versions
SELECT package_name, COUNT(*) as filtered_count
FROM sync_log
WHERE message LIKE '%Skipping filtered version%'
GROUP BY package_name
ORDER BY filtered_count DESC
LIMIT 20;
```

---

## Best Practices

1. **Always use stable_only: true** for production mirrors
2. **Set min_age_days >= 30** to avoid immature versions
3. **Monitor storage usage** before/after filtering
4. **Test with a small package set first** (e.g., top 10)
5. **Document exceptions** if you need unstable versions

---

## Future Enhancements

Possible additional filters:
- Semver range: `>= 2.0.0, < 3.0.0`
- Date range: Only versions from 2020-present
- Download threshold: Only versions with 1000+ weekly downloads
- Specific tag: Only versions tagged as "latest"
- Max versions per package: Keep only latest N versions

---

## Summary

**Without Filtering:**
- Syncs 50,000-100,000 versions for top 1000 packages
- 80% are unstable/experimental
- Wastes storage, time, bandwidth

**With stable_only: true:**
- Syncs 10,000-20,000 versions
- 100% are stable production releases
- **80% reduction in cost and time**
- **Cleaner, more maintainable mirror**

**Recommendation:** Always enable `stable_only: true` unless you have a specific need for unstable versions.
