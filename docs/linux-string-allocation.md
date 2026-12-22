# Linux direct String allocation

The Linux x64 direct runtime grows the process break for immutable String
objects. Allocations are aligned to eight bytes and remain valid for the
process lifetime. If `brk` is denied or cannot extend the break, the runtime
falls back to anonymous `mmap`. The Windows backend is unchanged.

The same allocator also serves immutable arrays. Their length and elements remain
valid for the lifetime of the process, including when allocation falls back to
`mmap`.

## Corpus measurement

On WSL 2, an AMD Ryzen 5 5600GT, and Go 1.27.1, the baseline was commit
`1477f26`. The same command ran against the baseline and the updated runtime
sequentially.

```sh
go test ./internal/kry -run '^$' \
  -bench '^BenchmarkNativeBackendCorpus/string_(concat|compare)$' \
  -benchtime=10x -count=3 -v
```

The table gives the median of three runs for the direct ELF backend. Each
operation includes process startup and execution. The harness verifies output
against the interpreter before timing.

| Corpus | Baseline | Process break | Speedup |
| --- | ---: | ---: | ---: |
| `string_concat` | 12.89 ms | 1.63 ms | 7.9× |
| `string_compare` | 25.43 ms | 3.01 ms | 8.4× |

These measurements cover this machine and corpus. Rust was unavailable in
the WSL environment. C AOT medians were 1.08 ms and 1.61 ms respectively on
the updated checkout. The Linux fallback test denies `brk` in a subprocess
using seccomp and verifies execution through `mmap` when seccomp is available.

## Array allocation measurement

The `array_reverse` process-level corpus copies and reverses a 16-element array
10,000 times. On the same WSL 2 machine, three single-iteration runs gave a
median of 34.50 ms with per-array `mmap` and 5.09 ms with the shared heap.
The comparison ran while a bootstrap was active. C AOT measured 5.10 ms on the
baseline and 6.02 ms on the updated checkout. Rust was unavailable in WSL.
The benchmark verifies output before timing and includes process startup.
