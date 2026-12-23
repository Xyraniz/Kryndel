#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || ! ${3:-5} =~ ^([1-9][0-9]?|100)$ ]]; then
    echo "Usage: bash scripts/benchmark-repeat-reuse.sh BEFORE_KRY AFTER_KRY [samples: 1-100]" >&2
    exit 2
fi
if [[ "$(uname -s)/$(uname -m)" != Linux/x86_64 || ! -x /usr/bin/time ]]; then
    echo "This benchmark requires Linux amd64 and GNU /usr/bin/time." >&2
    exit 2
fi
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d /tmp/kryndel-repeat-benchmark.XXXXXX)"
cleanup() {
    case "$tmp" in
        /tmp/kryndel-repeat-benchmark.*) rm -rf -- "$tmp" ;;
        *) exit 1 ;;
    esac
}
trap cleanup EXIT
source="$root/benchmarks/native/string_repeat_identity.kry"
printf 'version,sample,peak_rss_kib,elapsed_seconds\n'
for version in before after; do
    if [[ "$version" == before ]]; then compiler="$1"; else compiler="$2"; fi
    cp -- "$compiler" "$tmp/kry"
    chmod +x "$tmp/kry"
    "$tmp/kry" run "$source" > "$tmp/expected"
    "$tmp/kry" build "$source" --format=elf-direct --target=linux-x64 -o "$tmp/program" > "$tmp/build.log"
    "$tmp/program" > "$tmp/output"
    cmp "$tmp/expected" "$tmp/output"
    for ((sample=1; sample<=${3:-5}; sample++)); do
        /usr/bin/time -f '%M,%e' -o "$tmp/time" "$tmp/program" > "$tmp/output"
        cmp "$tmp/expected" "$tmp/output"
        printf '%s,%s,%s\n' "$version" "$sample" "$(cat "$tmp/time")"
    done
done
