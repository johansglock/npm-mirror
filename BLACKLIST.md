# Hash Blacklist Management

The npm mirror includes a hash-based blacklist system to prevent malicious files from being synced.

## How It Works

1. **During Sync**: Every file in every package is extracted and hashed (SHA1 + SHA256)
2. **Blacklist Check**: Each hash is checked against the `hash_blacklist` table
3. **Automatic Rejection**: If ANY file matches the blacklist, the entire package is rejected
4. **Logging**: Rejection is logged with the reason in the `sync_log` table

## Adding Hashes to Blacklist

### Method 1: Direct SQL

```sql
INSERT INTO hash_blacklist (sha1_hash, reason, source, severity, created_by)
VALUES (
  'd60ec97eea19fffb4809bc35b91033b52490ca11',
  'Malware detected in bun_environment.js',
  'security-team',
  'critical',
  'admin'
);
```

### Method 2: Using MySQL Command

```bash
mysql -u npm -pnpmpassword npm_mirror <<EOF
INSERT INTO hash_blacklist (sha1_hash, reason, source, severity)
VALUES ('YOUR_SHA1_HASH', 'Your reason here', 'manual', 'high');
EOF
```

### Method 3: Batch Import from File

Create a file `hashes.txt` with one hash per line:
```
d60ec97eea19fffb4809bc35b91033b52490ca11
3d7570d14d34b0ba137d502f042b27b0f37a59fa
d1829b4708126dcc7bea7437c04d1f10eacd4a16
```

Then import:
```bash
while read hash; do
  mysql -u npm -pnpmpassword npm_mirror -e \
    "INSERT INTO hash_blacklist (sha1_hash, reason, source, severity)
     VALUES ('$hash', 'Malware detected', 'batch-import', 'critical')
     ON DUPLICATE KEY UPDATE reason = VALUES(reason);"
done < hashes.txt
```

## Severity Levels

- **critical**: Confirmed malware, ransomware, or severe security threat
- **high**: Suspicious code, likely malicious
- **medium**: Potentially unwanted programs (PUP)
- **low**: Test entries, suspicious patterns

## Viewing Blacklisted Hashes

### All Entries
```sql
SELECT * FROM hash_blacklist ORDER BY created_at DESC;
```

### By Severity
```sql
SELECT sha1_hash, sha256_hash, reason, severity
FROM hash_blacklist
WHERE severity = 'critical';
```

### Recent Additions
```sql
SELECT sha1_hash, reason, severity, created_at
FROM hash_blacklist
WHERE created_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)
ORDER BY created_at DESC;
```

## Finding Affected Packages

### View Packages with Blacklisted Files
```sql
SELECT * FROM v_packages_with_blacklisted_files;
```

This view shows:
- Package name and version
- File path containing the malicious hash
- Hash value
- Blacklist reason
- Severity level

### Find Specific Package
```sql
SELECT p.name, p.version, p.status, p.rejection_reason
FROM packages p
WHERE p.id IN (
  SELECT DISTINCT pf.package_id
  FROM package_files pf
  JOIN hash_blacklist hb ON (pf.sha1_hash = hb.sha1_hash OR pf.sha256_hash = hb.sha256_hash)
);
```

## Current Blacklist

### Malware Hashes (As of November 2024)

```
SHA1: d60ec97eea19fffb4809bc35b91033b52490ca11
File: bun_environment.js
Packages Affected:
  - axios-builder@1.2.1 (unpublished by npm 2025-11-24 14:43:58 UTC)
  - axios-cancelable@1.0.1 (published 2025-11-24 10:05:38 UTC, STILL LIVE)
  - axios-cancelable@1.0.2 (published 2025-11-24 10:21:07 UTC, STILL LIVE)
Reason: Malware detected in compromised packages
Severity: CRITICAL

SHA1: 3d7570d14d34b0ba137d502f042b27b0f37a59fa
File: bun_environment.js
Packages Affected:
  - axios-builder@1.2.1 (unpublished by npm 2025-11-24 14:43:58 UTC)
Reason: Malware detected in compromised package variant
Severity: CRITICAL

SHA1: d1829b4708126dcc7bea7437c04d1f10eacd4a16
File: setup_bun.js
Packages Affected:
  - axios-builder@1.2.1 (unpublished by npm 2025-11-24 14:43:58 UTC)
Reason: Malware detected in compromised package
Severity: CRITICAL
```

## Removing Hashes from Blacklist

**⚠️ Only remove hashes if you're certain they're false positives!**

```sql
-- Remove specific hash
DELETE FROM hash_blacklist WHERE sha1_hash = 'YOUR_HASH_HERE';

-- Or by ID
DELETE FROM hash_blacklist WHERE id = 3;
```

## Testing Blacklist

### Check if a Hash is Blacklisted
```sql
SELECT * FROM hash_blacklist
WHERE sha1_hash = 'd60ec97eea19fffb4809bc35b91033b52490ca11'
   OR sha256_hash = 'YOUR_SHA256_HASH';
```

### Simulate Package Check
```sql
-- Check if any files in a package match the blacklist
SELECT pf.file_path, pf.sha1_hash, hb.reason, hb.severity
FROM package_files pf
JOIN packages p ON pf.package_id = p.id
LEFT JOIN hash_blacklist hb ON (pf.sha1_hash = hb.sha1_hash OR pf.sha256_hash = hb.sha256_hash)
WHERE p.name = 'express' AND p.version = '4.18.2'
  AND hb.id IS NOT NULL;
```

## Sync Behavior

When a package is synced:

1. **Match Found**: Package status set to `rejected`, logged in `sync_log`
   ```
   Status: rejected
   Reason: "package contains blacklisted file: bun_environment.js"
   ```

2. **No Match**: Package status set to `approved`, uploaded to S3

## Automatic Scanning Integration

You can integrate automated malware scanning:

```bash
#!/bin/bash
# scan_and_blacklist.sh

# Run your scanner (ClamAV, YARA, etc.)
clamscan --database=/var/lib/clamav /path/to/extracted/files

# Extract malicious hashes from scan results
# Add them to blacklist automatically
```

## Export Blacklist

Export for sharing or backup:

```bash
mysql -u npm -pnpmpassword npm_mirror -e \
  "SELECT sha1_hash, sha256_hash, reason, severity, source, created_at
   FROM hash_blacklist" > blacklist_export.csv
```

## Best Practices

1. **Always Include Reason**: Document why the hash is blacklisted
2. **Use Severity Correctly**: Critical for confirmed malware only
3. **Track Source**: Note where the blacklist entry came from
4. **Regular Review**: Audit blacklist entries periodically
5. **Test First**: Verify hashes before adding to production
6. **Document CVEs**: Link to CVE IDs when available
7. **Share Intelligence**: Export and share with team/community

## Sources for Blacklist Updates

- **npm Security Advisories**: https://github.com/advisories
- **Snyk Vulnerability Database**: https://security.snyk.io/
- **Package Analysis**: https://github.com/ossf/package-analysis
- **Community Reports**: Security researchers, users
- **Internal Scanning**: Your own malware detection tools

## Emergency Response

If you discover a compromised package in your mirror:

```bash
# 1. Add hash to blacklist immediately
mysql -u npm -pnpmpassword npm_mirror -e \
  "INSERT INTO hash_blacklist (sha1_hash, reason, source, severity)
   VALUES ('HASH', 'Emergency: Active threat', 'incident-response', 'critical');"

# 2. Mark affected packages as rejected
mysql -u npm -pnpmpassword npm_mirror -e \
  "UPDATE packages
   SET status = 'rejected', rejection_reason = 'Emergency blacklist - malware detected'
   WHERE id IN (
     SELECT DISTINCT pf.package_id
     FROM package_files pf
     WHERE pf.sha1_hash = 'HASH' OR pf.sha256_hash = 'HASH'
   );"

# 3. Alert your team
echo "CRITICAL: Malware detected in package XYZ" | mail -s "NPM Mirror Alert" team@company.com
```

## Verification

After adding hashes, verify they're active:

```bash
./bin/npm-sync list --db-user npm --db-password npmpassword

# Check specific package (will show rejection)
mysql -u npm -pnpmpassword npm_mirror -e \
  "SELECT name, version, status, rejection_reason
   FROM packages
   WHERE status = 'rejected';"
```
