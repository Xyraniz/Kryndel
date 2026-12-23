# Testing

The Go source build requires Go 1.27.1+ and downloads the modules listed in `go.mod`. `make test` builds the CLI, checks the shipped examples, runs the Go tests, and performs a C-backed ELF smoke build; it therefore also requires a C compiler. It checks but does not run `examples/discord_bot.kry`, whose live execution needs `DISCORD_TOKEN` and a Discord connection. `make test-static` checks formatting only for Go files changed from the current branch base, then runs `go vet` and the Go tests; the repository has older files outside that changed-file check. The Linux amd64 bootstrap lock has a separate Go 1.27.1 job. `go test ./...` does not run the C-backed ELF smoke-build commands.

```bash
make test
make test-static
make test-race
make fuzz-smoke
make coverage
make benchmark
make check-docs
```

## Benchmarking and profiling

The production KIR loop benchmark runs `benchmarks/native/scalar_loop.kry`
with a checked, compiled program and verifies its output before timing.
It includes interpreter setup and reports allocations. Run it with

```bash
go test ./internal/kry -run '^$' -bench '^BenchmarkKIRLoopExecution$' -benchmem -count=5
```

Compare results on the same machine and Go version. This measures one loop
workload and does not establish performance for all programs.

`make benchmark` reports time and allocation counts. The phase benchmark uses
`examples/native_features.kry` and separates lexing, parsing, checking, and
interpreter execution. Run it directly when comparing those stages:

```bash
go test -run='^$' -bench='^BenchmarkInterpreterPhases$' -benchmem ./internal/kry
```

After a phase stands out, capture its CPU profile and inspect the hottest Go
functions with the standard pprof viewer:

```bash
go test -run='^$' -bench='^BenchmarkInterpreterPhases$' -benchmem -cpuprofile=cpu.pprof ./internal/kry
go tool pprof -top cpu.pprof
```

For a representative CLI workload, `kry --cpuprofile run.pprof run FILE.kry`
profiles checking and execution together; `kry --cpuprofile check.pprof check
FILE.kry` profiles validation only. Both files can be inspected with
`go tool pprof -top`. The CLI option writes a Go CPU profile and is available
for `run` and `check`; backend-generation benchmarks should use Go's benchmark
profile flags directly.

The native Go tests cover recursive functions, `if`, `while`, mutable bindings, checked operators, homogeneous arrays, Unicode strings including embedded NUL bytes, bytes, assertions, static diagnostics, modules, enums, exhaustive options and results, bounded threads and channels, worker failure propagation, deterministic artifacts, formatter behavior, malformed input, sandbox traversal, resource limits, and REPL state. The race target exercises the worker and channel fixtures. `make fuzz-smoke` runs four real Go fuzz targets for two seconds each over the lexer, parser/checker, artifact decoder, and KIR decoder; longer local runs can use Go's `-fuzztime` flag.

`kry test` runs each `*_test.kry` source under `tests/` recursively. Each file is an independent case whose top-level `assert` and `assert_eq` calls determine its result. Pass a `.kry` file to run one case or a directory to discover cases there. Results are sorted by path; failures do not stop later cases, and the command exits nonzero if any case fails or no cases are found. `kry --json test` emits one JSON document with captured stdout, per-case diagnostics, and the aggregate status.

Native semantic parity runs the same `tests/conformance/native-backend-parity.kry` fixture through the interpreter and each executable backend on its native test host: C AOT and ELF-direct on Linux x64, and C AOT and PE-direct on Windows x64. Separate regressions cover backend-specific runtime errors and limits.

| Area | Required coverage |
| --- | --- |
| Lexer | UTF-8 source, line and block comments, nested comments, escapes, malformed literals, invalid characters, and exact positions. |
| Parser | Incomplete expressions, malformed blocks, declarations, imports, patterns, precedence, and nested scopes. |
| Type checker | Unknown types, mismatched declarations, immutable assignment, invalid operators, non-Boolean conditions, unknown functions, arity, return mismatches, worker resolution, thread transfer types, and stable warning codes with per-rule enable/disable and `-Werror`. |
| Mutability | Immutable rejection, mutable success, shadowing, branch scopes, loop scopes, and function scopes. |
| Runtime | Division by zero, out-of-bounds indexing, invalid UTF-8, embedded NUL values, conversions, assertions, recursion, control-flow misuse, channel transfer, worker joins, shutdown, and worker failures. |
| Numeric safety | Overflow, underflow, minimum integer negation, `abs(Int minimum)`, literal overflow, and allocation-size checks. |
| Builtins | Every registry entry, valid signatures, invalid signatures, conversion edges, and deterministic output. |
| Modules | Relative resolution, public exports, duplicate names, cycles, missing files, traversal rejection, and deterministic behavior. |
| Artifacts | Deterministic KRYNATIVE6 builds, checked KIR embedding and source-to-KIR tamper rejection, package visibility replay, KRYNATIVE5/KRYNATIVE4/KRYNATIVE3 compatibility, exact lengths, SHA-256 hashes, embedded dependencies, path safety, trailing bytes, truncated payloads, version mismatch, invalid payloads, and replay after dependency removal. |
| Security and resources | Restricted-root traversal and symlink checks, NUL paths, invalid UTF-8 environment values, source/artifact input limits, and clean controlled failures. |
| Tooling | Persistent function/type state, 5 KiB REPL lines, formatter idempotence, JSON diagnostics, fuzz-smoke timeouts, coverage generation, and portable benchmark targets. |
| Language server | JSON-RPC framing, initialize/shutdown, unsaved source and imported buffers, diagnostics and document versions, definition, hover, completion, formatting, UTF-16 positions, and file URIs. |
| CLI | Help, version, invalid arguments, exit codes, REPL, formatter, doctor, JSON diagnostics, and missing executable. |
| Memory | Representative success and failure paths, worker-local contexts, channel cleanup, worker joins, and bounded shutdown under the race detector. |
| Documentation | English-only audit and synchronization between documented and implemented commands and builtins. |

Go vet and the race detector are used as the applicable strict and concurrency checks. Fuzz smoke uses bounded inputs, reproducible seeds, and explicit time budgets in CI. Tests do not require network access after the Go module cache is populated. A syntax change must include a positive example and a stable negative assertion where appropriate. An artifact change must include identical builds, dependency removal, version mutation, and a length or payload mutation.
