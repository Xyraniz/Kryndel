#!/usr/bin/env bash
set -euo pipefail

# Measure whole-process peak RSS for equivalent programs on Linux amd64.
root="$(cd "$(dirname "$0")/.." && pwd)"
samples="${1:-5}"
if [[ ! "$samples" =~ ^([1-9][0-9]?|100)$ ]]; then
    echo "Usage: bash scripts/benchmark-memory.sh [samples: 1-100]" >&2
    exit 2
fi
if [[ "$(uname -s)/$(uname -m)" != "Linux/x86_64" ]]; then
    echo "This benchmark requires Linux amd64." >&2
    exit 2
fi
if [[ ! -x /usr/bin/time ]] || ! command -v go >/dev/null || ! command -v cc >/dev/null; then
    echo "This benchmark requires Go, cc, and GNU /usr/bin/time." >&2
    exit 2
fi

tmp="$(mktemp -d /tmp/kryndel-memory.XXXXXX)"
cleanup() {
    case "$tmp" in
        /tmp/kryndel-memory.*) rm -rf -- "$tmp" ;;
        *) exit 1 ;;
    esac
}
trap cleanup EXIT

cd "$root"
go build -buildvcs=false -trimpath -o "$tmp/kry" ./cmd/kry
if command -v rustc >/dev/null; then
    have_rust=1
    rustc --version >&2
else
    have_rust=0
    echo "rustc unavailable, Rust measurements will be skipped." >&2
fi
go version >&2
printf 'program,backend,sample,peak_rss_kib,elapsed_seconds,executable_bytes\n'

for name in scalar_loop array_sum array_reverse string_concat string_compare; do
    source="$root/benchmarks/native/$name.kry"
    "$tmp/kry" run "$source" > "$tmp/expected"
    "$tmp/kry" build "$source" --format=elf-direct --target=linux-x64 -o "$tmp/direct" > "$tmp/build.log"
    backends=(interpreter direct)
    if [[ "$name" != array_sum ]]; then
        "$tmp/kry" build "$source" --format=elf --target=linux-x64 -o "$tmp/c-aot" > "$tmp/build.log"
        backends=(interpreter c-aot direct)
    fi
    if (( have_rust )); then
        rustc -C opt-level=3 -o "$tmp/rust" "$root/benchmarks/native/$name.rs"
        backends+=(rust)
    fi
    for backend in "${backends[@]}"; do
        executable="$tmp/$backend"
        args=()
        if [[ "$backend" == interpreter ]]; then
            executable="$tmp/kry"
            args=(run "$source")
        fi
        "$executable" "${args[@]}" > "$tmp/actual"
        if ! cmp -s "$tmp/expected" "$tmp/actual"; then
            echo "Output differs for $name/$backend" >&2
            exit 1
        fi
        size="$(wc -c < "$executable")"
        for ((sample=1; sample<=samples; sample++)); do
            /usr/bin/time -f '%M %e' -o "$tmp/time" \
                "$executable" "${args[@]}" > "$tmp/actual"
            read -r rss elapsed < "$tmp/time"
            printf '%s,%s,%s,%s,%s,%s\n' "$name" "$backend" "$sample" "$rss" "$elapsed" "$size"
        done
    done
done
