#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || ! ${3:-5} =~ ^([1-9][0-9]?|100)$ ]]; then
    echo "Usage: bash scripts/benchmark-array-reverse-reuse.sh BEFORE_KRY AFTER_KRY [samples: 1-100]" >&2
    exit 2
fi
if [[ "$(uname -s)/$(uname -m)" != Linux/x86_64 || ! -x /usr/bin/time ]] || ! command -v rustc >/dev/null; then
    echo "This benchmark requires Linux amd64, GNU /usr/bin/time and rustc." >&2
    exit 2
fi

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d /tmp/kryndel-reverse-benchmark.XXXXXX)"
cleanup() {
    case "$tmp" in
        /tmp/kryndel-reverse-benchmark.*) rm -rf -- "$tmp" ;;
        *) exit 1 ;;
    esac
}
trap cleanup EXIT

source="$root/benchmarks/native/array_reverse.kry"
printf 'backend,sample,peak_rss_kib,elapsed_seconds,executable_bytes\n'
for backend in before after rust; do
    if [[ "$backend" == rust ]]; then
        rustc -C opt-level=3 -o "$tmp/$backend" "$root/benchmarks/native/array_reverse.rs"
    else
        if [[ "$backend" == before ]]; then compiler="$1"; else compiler="$2"; fi
        cp -- "$compiler" "$tmp/kry"
        chmod +x "$tmp/kry"
        "$tmp/kry" build "$source" --format=elf-direct --target=linux-x64 -o "$tmp/$backend" > "$tmp/build.log"
    fi
    "$tmp/$backend" > "$tmp/output"
    if [[ "$backend" == before ]]; then cp "$tmp/output" "$tmp/expected"; fi
    cmp "$tmp/expected" "$tmp/output"
    size="$(wc -c < "$tmp/$backend")"
    for ((sample=1; sample<=${3:-5}; sample++)); do
        /usr/bin/time -f '%M,%e' -o "$tmp/time" "$tmp/$backend" > "$tmp/output"
        cmp "$tmp/expected" "$tmp/output"
        printf '%s,%s,%s,%s\n' "$backend" "$sample" "$(cat "$tmp/time")" "$size"
    done
done
