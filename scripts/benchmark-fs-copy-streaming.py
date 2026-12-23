#!/usr/bin/env python3
"""Compare streaming and buffered native file copies on Linux."""
import argparse
import hashlib
import json
from pathlib import Path
import statistics
import subprocess
import tempfile
import time

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("compiler", type=Path)
    parser.add_argument("--mib", type=int, default=8)
    parser.add_argument("--samples", type=int, default=5)
    args = parser.parse_args()
    if not 1 <= args.mib <= 16 or args.samples < 1:
        parser.error("--mib must be 1..16 and --samples must be positive")
    compiler = args.compiler.resolve()
    with tempfile.TemporaryDirectory(prefix="kryndel-copy-bench-") as temp:
        root = Path(temp)
        source = root / "input.bin"
        dest = root / "output.bin"
        block = bytes(range(256)) * 4096
        with source.open("wb") as f:
            for _ in range(args.mib):
                f.write(block)
        expected = hashlib.sha256(source.read_bytes()).digest()
        quote = lambda path: json.dumps(str(path), ensure_ascii=False)
        expressions = {
            "stream": f'fs_copy_file({quote(source)}, {quote(dest)})',
            "buffered": f'fs_read_bytes({quote(source)})',
        }
        bodies = {
            "stream": f'match {expressions["stream"]} {{ ok(x) => {{ println("ok") }} err(e) => {{ println(e) }} }}',
            "buffered": f'match {expressions["buffered"]} {{ ok(data) => {{ match fs_write_bytes({quote(dest)}, data) {{ ok(x) => {{ println("ok") }} err(e) => {{ println(e) }} }} }} err(e) => {{ println(e) }} }}',
        }
        for name, body in bodies.items():
            program = root / (name + ".kry")
            program.write_text("fn main() -> Nil {\n" + body + "\n}\n", encoding="utf-8")
            subprocess.run([str(compiler), "build", str(program), "--format=elf-direct", "--target=linux-x64", "-o", str(root/name)], check=True, capture_output=True)
        samples = {name: [] for name in bodies}
        for iteration in range(args.samples):
            for name in (("stream", "buffered") if iteration % 2 == 0 else ("buffered", "stream")):
                measurement = root / "time.txt"
                start = time.perf_counter()
                run = subprocess.run(["/usr/bin/time", "-f", "%M", "-o", str(measurement), str(root/name)], capture_output=True, check=True)
                elapsed = time.perf_counter() - start
                if run.stdout != b"ok\n" or hashlib.sha256(dest.read_bytes()).digest() != expected:
                    raise RuntimeError(f"{name} produced an incorrect copy: {run.stdout!r} {run.stderr!r}")
                samples[name].append({"peak_rss_kib": int(measurement.read_text().strip()), "elapsed_seconds": round(elapsed, 6)})
                dest.unlink()
        print(json.dumps({"input_mib": args.mib, "samples": samples, "median_peak_rss_kib": {
            name: statistics.median(row["peak_rss_kib"] for row in rows) for name, rows in samples.items()
        }}, indent=2))

if __name__ == "__main__":
    main()
