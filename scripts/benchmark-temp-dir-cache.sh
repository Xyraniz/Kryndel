#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || ! ${3:-5} =~ ^([1-9][0-9]?|100)$ ]]; then
    echo "Usage: bash scripts/benchmark-temp-dir-cache.sh BEFORE_KRY AFTER_KRY [samples: 1-100]" >&2
    exit 2
fi
if [[ "$(uname -s)/$(uname -m)" != Linux/x86_64 || ! -x /usr/bin/time ]] || ! command -v rustc >/dev/null; then
    echo "This benchmark requires Linux amd64, GNU /usr/bin/time and rustc." >&2
    exit 2
fi

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d /tmp/kryndel-temp-dir-benchmark.XXXXXX)"
cleanup() {
    rm -f -- "$tmp/kry-before" "$tmp/kry-after" "$tmp/before" "$tmp/after" "$tmp/rust" "$tmp/output" "$tmp/expected" "$tmp/time" "$tmp/build.log"
    rmdir -- "$tmp"
}
trap cleanup EXIT

for version in before after; do
    if [[ "$version" == before ]]; then compiler="$1"; else compiler="$2"; fi
    cp -- "$compiler" "$tmp/kry-$version"
    chmod +x "$tmp/kry-$version"
    "$tmp/kry-$version" --max-instructions 20000000 build "$root/benchmarks/native/temp_dir_lookup.kry" --format=elf-direct --target=linux-x64 -o "$tmp/$version" > "$tmp/build.log"
done
rustc -C opt-level=3 -o "$tmp/rust" "$root/benchmarks/native/temp_dir_lookup.rs"
printf '4000000\n' > "$tmp/expected"
for version in before after rust; do
    env TMPDIR=/tmp "$tmp/$version" > "$tmp/output"
    cmp "$tmp/expected" "$tmp/output"
done
printf 'backend,sample,peak_rss_kib,elapsed_seconds,executable_bytes\n'
for ((sample=1; sample<=${3:-5}; sample++)); do
    for version in before after rust; do
        /usr/bin/time -f '%M,%e' -o "$tmp/time" env TMPDIR=/tmp "$tmp/$version" > "$tmp/output"
        cmp "$tmp/expected" "$tmp/output"
        printf '%s,%s,%s,%s\n' "$version" "$sample" "$(cat "$tmp/time")" "$(wc -c < "$tmp/$version")"
    done
done
