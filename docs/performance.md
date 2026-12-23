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

| Program | Interpreter | C AOT | Direct ELF | Rust |
| --- | ---: | ---: | ---: | ---: |
| scalar_loop | 19,844 | 1,700 | 392 | 2,248 |
| array_sum | 19,340 | 1,700 | 392 | 2,272 |
| array_reverse | 20,028 | 8,100 | 1,280 | 2,244 |
| string_concat | 14,924 | 2,084 | 392 | 2,248 |
| string_compare | 19,020 | 2,468 | 392 | 2,248 |

The native backends and Rust use their normal optimized builds. Executable
sizes in the CSV retain each compiler's default symbol settings, which differ.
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
