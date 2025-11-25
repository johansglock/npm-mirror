#!/bin/bash
# Blacklist Management Script for NPM Mirror

DB_USER="${DB_USER:-npm}"
DB_PASS="${DB_PASS:-npmpassword}"
DB_NAME="${DB_NAME:-npm_mirror}"

function show_help() {
    cat <<EOF
Blacklist Manager - NPM Mirror

Usage: $0 <command> [options]

Commands:
  add <hash> <reason>      Add a hash to the blacklist
  remove <hash>            Remove a hash from the blacklist
  list                     Show all blacklisted hashes
  check <hash>             Check if a hash is blacklisted
  stats                    Show blacklist statistics
  critical                 Show only critical entries
  scan-packages            Find packages with blacklisted files
  import <file>            Import hashes from file (one per line)

Examples:
  $0 add d60ec97... "Malware detected"
  $0 list
  $0 critical
  $0 check d60ec97...
  $0 import malware_hashes.txt

Environment Variables:
  DB_USER    Database user (default: npm)
  DB_PASS    Database password (default: npmpassword)
  DB_NAME    Database name (default: npm_mirror)
EOF
}

function run_query() {
    mysql -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" -e "$1"
}

function add_hash() {
    local hash="$1"
    local reason="$2"
    local severity="${3:-high}"

    if [[ -z "$hash" || -z "$reason" ]]; then
        echo "Error: Hash and reason are required"
        exit 1
    fi

    # Detect if SHA1 (40 chars) or SHA256 (64 chars)
    local hash_type=""
    if [[ ${#hash} -eq 40 ]]; then
        hash_type="sha1_hash"
    elif [[ ${#hash} -eq 64 ]]; then
        hash_type="sha256_hash"
    else
        echo "Error: Invalid hash length. Must be SHA1 (40) or SHA256 (64)"
        exit 1
    fi

    run_query "
        INSERT INTO hash_blacklist ($hash_type, reason, source, severity, created_by)
        VALUES ('$hash', '$reason', 'manual', '$severity', USER())
        ON DUPLICATE KEY UPDATE reason = VALUES(reason);
    "
    echo "✓ Hash added to blacklist"
}

function remove_hash() {
    local hash="$1"

    if [[ -z "$hash" ]]; then
        echo "Error: Hash is required"
        exit 1
    fi

    run_query "
        DELETE FROM hash_blacklist
        WHERE sha1_hash = '$hash' OR sha256_hash = '$hash';
    "
    echo "✓ Hash removed from blacklist"
}

function list_hashes() {
    run_query "
        SELECT
            id,
            COALESCE(sha1_hash, LEFT(sha256_hash, 40)) as hash,
            LEFT(reason, 40) as reason,
            severity,
            source,
            created_at
        FROM hash_blacklist
        ORDER BY severity DESC, created_at DESC;
    "
}

function check_hash() {
    local hash="$1"

    if [[ -z "$hash" ]]; then
        echo "Error: Hash is required"
        exit 1
    fi

    local result=$(run_query "
        SELECT COUNT(*) as count
        FROM hash_blacklist
        WHERE sha1_hash = '$hash' OR sha256_hash = '$hash';
    " | tail -1)

    if [[ "$result" -gt 0 ]]; then
        echo "⚠️  HASH IS BLACKLISTED"
        run_query "
            SELECT sha1_hash, sha256_hash, reason, severity, source
            FROM hash_blacklist
            WHERE sha1_hash = '$hash' OR sha256_hash = '$hash';
        "
    else
        echo "✓ Hash is not blacklisted"
    fi
}

function show_stats() {
    echo "=== Blacklist Statistics ==="
    run_query "
        SELECT
            severity,
            COUNT(*) as count
        FROM hash_blacklist
        GROUP BY severity
        ORDER BY FIELD(severity, 'critical', 'high', 'medium', 'low');
    "

    echo ""
    echo "=== Total Entries ==="
    run_query "
        SELECT COUNT(*) as total_blacklisted_hashes FROM hash_blacklist;
    "
}

function show_critical() {
    echo "=== Critical Blacklist Entries ==="
    run_query "
        SELECT
            COALESCE(sha1_hash, LEFT(sha256_hash, 40)) as hash,
            reason,
            source,
            created_at
        FROM hash_blacklist
        WHERE severity = 'critical'
        ORDER BY created_at DESC;
    "
}

function scan_packages() {
    echo "=== Packages with Blacklisted Files ==="
    run_query "
        SELECT
            p.name,
            p.version,
            p.status,
            pf.file_path,
            COALESCE(pf.sha1_hash, pf.sha256_hash) as hash,
            hb.severity,
            hb.reason
        FROM package_files pf
        JOIN packages p ON pf.package_id = p.id
        JOIN hash_blacklist hb ON (pf.sha1_hash = hb.sha1_hash OR pf.sha256_hash = hb.sha256_hash)
        ORDER BY hb.severity DESC, p.name;
    "
}

function import_hashes() {
    local file="$1"

    if [[ ! -f "$file" ]]; then
        echo "Error: File not found: $file"
        exit 1
    fi

    local count=0
    while IFS= read -r hash; do
        # Skip empty lines and comments
        [[ -z "$hash" || "$hash" =~ ^# ]] && continue

        add_hash "$hash" "Imported from $file" "high"
        ((count++))
    done < "$file"

    echo "✓ Imported $count hashes"
}

# Main command dispatcher
case "${1:-}" in
    add)
        add_hash "$2" "$3" "${4:-high}"
        ;;
    remove)
        remove_hash "$2"
        ;;
    list)
        list_hashes
        ;;
    check)
        check_hash "$2"
        ;;
    stats)
        show_stats
        ;;
    critical)
        show_critical
        ;;
    scan-packages)
        scan_packages
        ;;
    import)
        import_hashes "$2"
        ;;
    help|--help|-h)
        show_help
        ;;
    *)
        echo "Error: Unknown command '${1:-}'"
        echo ""
        show_help
        exit 1
        ;;
esac
