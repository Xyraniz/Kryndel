# Performance and memory

Kryndel aims to make programs fast and economical with memory. Measure the
portable interpreter and native backends separately. Their execution models
and supported features differ.

## Reproducing the interpreter benchmark

From the repository root, run

```sh
go test ./internal/kry -run '^$' -bench '^BenchmarkKIRLoopExecution$' -benchtime=3x -count=5 -benchmem
```

The benchmark runs the checked `benchmarks/native/scalar_loop.kry` program
through the KIR interpreter. It checks the output before timing. Parsing,
checking, and MIR compilation occur outside the timed loop. Each timed
iteration includes interpreter setup and execution. Compare medians on the
same machine and Go version.

`B/op` and `allocs/op` describe cumulative Go heap allocations per
iteration. They do not measure peak resident memory. To measure the peak
resident set on Linux, build the test executable and run it from the package
directory, where the benchmark can find its source file.

```sh
go test -c -o /tmp/kryndel-kir-bench ./internal/kry
cd internal/kry
/usr/bin/time -f 'peak_rss_kib=%M elapsed_seconds=%e' \
  /tmp/kryndel-kir-bench -test.run='^$' \
  -test.bench='^BenchmarkKIRLoopExecution$' -test.benchtime=1x -test.benchmem
```

Repeat the last command several times. Peak RSS includes the Go runtime,
benchmark harness, and untimed setup. It can vary with garbage collection
and the operating system. Measure application executables separately when
evaluating deployment memory.

## Interpreting results

For the December 2026 single-binding scope change, the Windows scalar-loop
benchmark median went from about 706 ms to 612 ms, from 387 MB to 205 MB
allocated per iteration, and from 1.8 million to 0.8 million allocations.
Three Linux test-process samples per version had median peak RSS of about
21.3 MiB before and 21.5 MiB after. This run provides no evidence of a
reduction in peak RSS.

These figures cover one interpreter workload. Claims about native program
memory or comparisons with Rust require separately built programs with
equivalent behavior, comparable optimization settings, and measurements of
both peak RSS and executable size.

## Comparing complete programs

### Reusing an unchanged repeated string

The direct Linux and Windows backends reuse the input string when
`string_repeat` has a count of one or the input is empty. The count and size
limits are checked first. The returned `Result` still needs its own allocation.

The `string_repeat_identity.kry` workload repeats an 8 KiB UTF-8 string 5,000
times. On WSL2 Linux amd64, five direct ELF samples had median peak RSS of
60,032 KiB before reuse and 19,968 KiB after reuse. Median elapsed time was
0.11 s and 0.05 s respectively. The script checks each native output against
the interpreter before measuring. These results cover this workload only.

To compare two Linux amd64 compiler builds, run

```sh
bash scripts/benchmark-repeat-reuse.sh /path/to/before/kry /path/to/after/kry 5
```

The script prints one CSV row per sample. Build both compilers with the same
Go version and build flags for a comparable measurement.

### Interpreter, C, direct ELF and Rust

On Linux amd64, install Go, a C compiler accessible as `cc`, GNU
`/usr/bin/time`, and optionally `rustc`. Run

```sh
bash scripts/benchmark-memory.sh 5 > memory.csv
```

The script builds the interpreter and the C AOT and direct ELF versions of
each program in `benchmarks/native`. When available, Rust is built with
`-C opt-level=3`. It verifies output against the interpreter before measuring
each backend in a separate process. The CSV contains peak RSS in KiB,
elapsed seconds, and executable size in bytes. Interpreter size refers to the
CLI, which also contains the compiler. The script reports when Rust is
unavailable and skips those samples.

Small programs can produce very low or zero RSS readings on some systems.
Repeat measurements on the same machine and inspect individual samples.
The scalar and collection programs exercise different allocation patterns,
and results for these programs cannot establish memory usage for all
Kryndel applications.

### Linux amd64 sample

The [December 2026 samples](../benchmarks/native/memory-linux-amd64-20261223.csv)
were collected on WSL2 with Go 1.27.1, GCC 15.2.0, and Rust 1.100.1.
The table shows the median of five peak RSS readings in KiB.

| Program | Interpreter | C AOT (historical) | Direct ELF | Rust |
| --- | ---: | ---: | ---: | ---: |
| scalar_loop | 19,844 | 1,700 | 392 | 2,248 |
| array_sum | 19,340 | 1,700 | 392 | 2,272 |
| array_reverse | 20,028 | 8,100 | 1,280 | 2,244 |
| string_concat | 14,924 | 2,084 | 392 | 2,248 |
| string_compare | 19,020 | 2,468 | 392 | 2,248 |

The native backends and Rust use their normal optimized builds. Executable
sizes in the CSV retain each compiler's default symbol settings, which differ.
The `array_sum` C AOT sample predates retirement of its C implementation; new
measurements use the direct backend for that program.
The direct backend supports a limited language subset. In particular, the
high C AOT reading for `array_reverse` is a useful workload for investigating
allocation lifetimes. These short runs provide a starting point for further
measurement and do not establish a general memory advantage over Rust.

### Repeated array reversal

The C AOT runtime reuses the most recent reversal of the same immutable array
storage. For `array_reverse`, the median C AOT peak fell from 8,100 KiB to
1,700 KiB across five WSL2 samples per version. Rust's median in both runs
was 2,244 KiB. The [new samples](../benchmarks/native/memory-linux-amd64-20261223-array-reverse.csv)
include all four backends. The earlier samples are in the table above.

The reuse applies to consecutive reversals of the same storage. Arrays with
different storage still allocate a new result, and the C runtime's allocation
budget remains cumulative. Other workloads need separate measurements.

### Reusing a native array reversal

The direct ELF backend retains the most recent reversal of immutable array
storage for the duration of the invocation. Arrays with different storage
replace the cached entry.

On WSL2 Linux amd64, five samples of the `array_reverse` corpus produced the
following median peak RSS readings.

| Direct ELF before | Direct ELF after | Rust |
| ---: | ---: | ---: |
| 1,280 KiB | 392 KiB | 2,284 KiB |

The [individual samples](../benchmarks/native/memory-linux-amd64-20261223-reverse-cache.csv)
include executable sizes. Rust 1.100.1 was built with `-C opt-level=3` and its
default symbol settings. The samples were collected while other validation
jobs were running. Elapsed times rounded to 0.00 seconds, so these readings
provide no useful speed comparison.

To repeat the comparison with two Linux compiler builds, run

```sh
bash scripts/benchmark-array-reverse-reuse.sh BEFORE_KRY AFTER_KRY 5
```

The script checks program output across both native builds and Rust before
collecting each sample. These measurements cover this corpus only.


### Reusing the Linux temporary directory

The direct ELF backend caches the immutable temporary-directory string in the
execution context. The first call reads the process entry environment and
subsequent calls reuse the same string. An absent or empty TMPDIR still yields
/tmp. The direct backend currently has no operation that changes its environment.

On WSL2 Linux amd64, the one-million-call corpus used TMPDIR=/tmp. Five samples
produced these medians.

| Backend | Peak RSS | Elapsed |
| --- | ---: | ---: |
| Direct ELF before | 15,616 KiB | 0.34 s |
| Direct ELF after | 7,840 KiB | 0.05 s |
| Rust | 7,844 KiB | 0.04 s |

The [individual samples](../benchmarks/native/memory-linux-amd64-20261223-temp-dir-cache.csv)
include executable sizes. Rust used opt-level 3 with default symbol settings.
Other validation jobs were running during measurement. GNU time rounds elapsed
seconds to hundredths. The measurements cover this corpus only and do not
establish a general advantage over Rust.

To reproduce with two Linux compiler builds and rustc, run

```sh
bash scripts/benchmark-temp-dir-cache.sh BEFORE_KRY AFTER_KRY 5
```

### Streaming Linux file copies

The direct ELF backend copies files through a fixed 64 KiB buffer and
publishes the destination with the atomic file writer. The buffered comparison
reads the entire input with fs_read_bytes before calling fs_write_bytes.

On WSL2 Linux amd64, five samples copying an 8 MiB input gave a median peak
RSS of 392 KiB for streaming and 16,384 KiB for the buffered program. The
[individual measurements](../benchmarks/native/memory-linux-amd64-20261223-fs-copy.json)
include elapsed times. Other validation jobs were running during measurement.
Both programs produced the same SHA-256 output. These results cover this
workload and do not establish a general comparison with Rust.

To repeat the measurement on Linux with GNU time, run

```sh
python3 scripts/benchmark-fs-copy-streaming.py /path/to/kry
```
