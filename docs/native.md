# Native implementation

The shipped toolchain is implemented completely in Go under `cmd/kry` and `internal/kry`. `tools/kry` is only a launcher for an already-built executable; it never searches for or invokes another compiler.

```bash
make
./tools/kry --version
./tools/kry check examples/control_flow.kry
./tools/kry run examples/fibonacci.kry
```

Kryndel exposes three distinct products. `kry run` checks source and enters the portable Go runtime through validated `ValidatedMIR`. `kry build --format=kexe` writes a portable `KRYNATIVE6` bundle containing checked source files and canonical typed KIR; it is not a machine-code executable. The loader validates the KIR and requires it to match the KIR regenerated from the embedded sources. `kry build --format=elf-direct` lowers its supported KIR subset directly to Linux amd64 machine code and rejects unsupported constructs before emission; there is no AST fallback. The native AOT formats (`elf`, `exe`, `pe`, and `macho`) use the generated-C backend. On a Windows amd64 target, `kry build --format=exe --no-external-toolchain` selects the C-free `pe-direct` machine backend; `--format=pe-direct` requests it explicitly. This backend has an explicit bounded language subset and fails on unsupported constructs. C AOT accepts Linux amd64/arm64, Windows amd64, and Darwin amd64/arm64 targets; Mach-O builds require a matching native macOS host. `--format=c` emits C source without invoking a compiler. To compile a supported Windows PE with the Kryndel-authored compiler rather than the Go direct backend, run `bash scripts/build-selfhost-pe.sh SOURCE.kry [OUTPUT.exe]` from Linux amd64 or WSL; this invokes the checked-in Stage 1 ELF directly, without Go, C, an assembler, or a linker.

The executable does not require C, Python, Rust, Node.js, or an equivalent runtime to execute interpreted Kryndel programs. Building the Go toolchain requires Go and the modules listed in `go.mod`; Go builds include those dependencies in the resulting executable. Windows webcam capture additionally uses the external `ffmpeg` executable. Host integrations that need Go libraries or platform frameworks are rejected by native backends with their builtin name instead of embedding or invoking the VM.

## C AOT retirement

C AOT is a transition backend slated for complete removal. Do not add new language features or builtins to `codegen.go` or `internal/cruntime`. Port one builtin or feature at a time to Kryndel's direct machine-code backends, extend the Kryndel-authored self-host compiler toward Stage 4, and remove each C implementation after native behavior matches. Keep direct support for every target we retain; if a target cannot be ported, retire that target explicitly as part of the same migration decision. Compare successful results, diagnostics, resource limits, and memory/performance benchmarks. Once no retained capability depends on C, remove the C generator, runtime, compiler discovery, `--format=c` and C AOT routes, and their CI/docs.

First retired family: `Shared[T]` cells and actor mailboxes now lower directly to Linux amd64 ELF and Windows amd64 PE. Their generated-C lowering, runtime tags, and helper functions have been removed after both direct backends gained support.

Second retired family: `array_sum`, `array_min`, and `array_max` now lower directly for `Array[Int]` on Linux amd64 ELF and Windows amd64 PE. Their generated-C lowering and runtime helpers have been removed after both direct backends gained checked sum overflow and empty-array option behavior.

Third retired family: `abs`, `min`, `max`, and `sqrt` now lower directly for matching `Int`, unsigned integer, and `Float` operands where each builtin accepts them, on Linux amd64 ELF and Windows amd64 PE. Their generated-C lowering and runtime helpers have been removed after both direct backends gained the same numeric type coverage.

Fourth retired family: `int`, `u8`, `u16`, `u32`, `u64`, and `assert` now lower directly on Linux amd64 ELF and Windows amd64 PE. Their generated-C lowering and runtime helpers have been removed after both direct backends gained the same conversion and assertion behavior.

Fifth retired family: the direct ELF and PE backends now own `floor`, `ceil`, `round`, `trunc`, `sign`, `pow`, `log`, `log10`, `log2`, `exp`, `sin`, `cos`, `tan`, `atan`, `atan2`, `is_nan`, and `is_finite` for their declared `Int` and `Float` signatures. Their generated-C lowering and helpers have been removed.

Sixth retired family: `clamp` now lowers directly for matching `Int` and `Float` values on ELF and PE. Float bounds are checked before the value is clamped, with the same lower-bound error and left-to-right argument evaluation as the Int path.

Seventh retired family: `contains`, `starts_with`, `ends_with`, `trim`, `string_to_upper`, `string_to_lower`, `string_repeat`, `string_index_of`, `string_pad_start`, `string_pad_end`, `string_lines`, and `string_chars` now use the direct ELF and PE string implementations. Their Unicode behavior, empty-search cases, and argument evaluation match the interpreter; the C lowering and helpers are removed.

Eighth retired family: direct ELF and PE now own `substring`, `string_slice`, `split`, `replace`, `codepoints`, `byte_at`, `base64_encode`, `base64_decode`, and the URL-safe base64 pair. Their C routes and helper functions are removed, and the Unicode substring differential now compiles through the direct backend.

Ninth retired family: both direct backends now own all 20 filesystem builtins, including reads and writes, directory operations, metadata, path helpers, and temporary files. The C lowering and its filesystem runtime have been removed, and filesystem differentials now build direct ELF or PE.

Tenth retired family: `env_get` now uses the direct ELF and PE implementations. Its C lowering and helper are removed.

Eleventh retired family: `sleep_ms` and `yield_now` now use direct ELF and PE lowerings. Their generated-C routes and timing helpers are removed; the zero-wall-clock-limit differential now runs on the direct backend.

Twelfth retired family: `crypto_constant_time_equal`, `crypto_hkdf_sha256`, `crypto_hmac_sha256`, `crypto_md5`, `crypto_pbkdf2_sha256`, `crypto_random_bytes`, `crypto_sha1`, `crypto_sha256`, `crypto_sha384`, `crypto_sha512`, and `crypto_xor` now use direct ELF and PE implementations. Their C lowerings and helper implementations are removed.

Thirteenth retired family: `process_run` now uses direct ELF process and wait syscalls on Linux and the Windows UCRT `_spawnvp` interface on PE. Its C lowering and helper are removed after both direct targets gained argument, search-path, and exit-code handling.

Fourteenth retired family: `crypto_aes_gcm_encrypt` and `crypto_aes_gcm_decrypt` now lower directly to Linux amd64 ELF and Windows amd64 PE. The C lowering, AES implementation, and C runtime fragment are removed. Direct AES-256-GCM uses AES-NI and returns an explicit error on CPUs without that instruction set.

Fifteenth retired family: both direct backends now own `array_concat`, `array_contains`, `array_drop`, `array_get`, `array_index_of`, `array_indices`, `array_join`, `array_pop`, `array_push`, `array_reverse`, `array_slice`, `array_slice_range`, `array_sort`, `array_take`, and `array_zip`. Their C lowering and array helpers are removed.

Sixteenth retired family: `poly_register`, `poly_reorder`, and `poly_dispatch` now use the direct ELF and PE implementations. The generated-C lowering, handler tables, and dispatch runtime are removed.

Seventeenth retired family: `hex_encode` and `hex_decode` now use direct ELF and PE implementations. Their generated-C lowering and helper functions are removed.

Eighteenth retired family: direct ELF and PE now own the `bool`, `float`, and `assert_eq` builtins. Their generated-C lowering and conversion/assertion helpers are removed.

Nineteenth retired family: direct ELF and PE now own `is_some`, `is_none`, `is_ok`, `is_err`, and `unwrap_or`. Their generated-C lowering and accessor helpers are removed; Result pattern matching remains available for C host integrations.

On Windows, Linux/amd64 native builds use `x86_64-linux-gnu-gcc` and Linux/arm64 builds use `aarch64-linux-gnu-gcc` when the selected compiler is on `PATH`. If it is missing and WSL2 has the `Ubuntu` distribution with that compiler, the builder automatically invokes it and translates temporary paths into `/mnt/<drive>/...`; `KRY_WSL_DISTRO` selects another distribution. Windows PE builds currently support amd64 and use the configured MinGW-capable `gcc` on Windows. The test suite executes the ELF AOT parity tests on Linux/amd64 and validates PE/ELF headers on Windows.

Darwin amd64 and arm64 builds use `--format=macho` with the generated-C AOT subset and require a matching native macOS host. Cross-compiling Mach-O is not configured.

The Windows direct PE backend supports arrays of `Int`, `Bool`, `String`,
`UInt8`, `UInt16`, `UInt32`, and `UInt64`. These arrays can be passed to
and returned from functions, indexed, measured with `len`, and copied in
reverse order with `array_reverse`. `array_sum` accepts only `Array[Int]`.
Use `array_push` and `array_concat` to create new arrays without changing
their inputs. `array_indices` returns an `Array[Int]` of the valid indices.
Use `array_slice` for a start and count, or `array_take` and `array_drop`
for a count from the beginning. Invalid ranges produce a runtime error.
Printing an entire array and nested arrays remain unsupported by this backend.

## Command contract

| Invocation | Behavior | Success code |
| --- | --- | ---: |
| `check source.kry` | Read, lex, parse, resolve modules, and type-check without effects. | `0` |
| `run source.kry` | Check and execute source. | `0` |
| `run file.kexe` | Validate embedded KIR against the checked source payload, then execute the program. | `0` |
| `build source.kry` | Check and write a deterministic `KRYNATIVE6` bundle with checked source and typed KIR. | `0` |
| `build source.kry --format=kexe` | Write a portable source-and-KIR bundle; no external compiler is invoked. | `0` |
| `build source.kry --format=exe --target=windows-x64` | Check and write a real PE32+ entrypoint for the selected target. | `0` |
| `build source.kry --format=elf --target=linux-x64` | Check and write an ELF64 executable with the generated-C AOT backend; an external C compiler is required. | `0` |
| `build source.kry --format=macho --target=darwin-arm64` | Check and write a Mach-O executable with the generated-C AOT backend on a matching macOS host. | `0` |
| `build source.kry --format=elf-direct --target=linux-x64` | Use the dependency-free direct machine backend for the documented scalar-output, immutable String-pointer, dynamic String-concatenation, immutable qword-Array literal/index/push/get/concat, tagged Option/Result construction and inspection, Int/Bool/UInt assignment/control-flow, and scalar/pointer-function slice; no C compiler is invoked. | `0` |
| `build source.kry --format=elf-direct --target=linux-x64 --no-external-toolchain` | Require the direct backend and forbid builds that need an external compiler. | `0` |
| `build source.kry --format=elf --no-external-toolchain` | Reject before backend code generation; the C AOT backend requires an external C compiler. | `2` |
| `build source.kry --format=c` | Check and emit the generated C source without compiling. | `0` |
| `emit source.kry --format=kry-ir [--target=TARGET]` | Emit deterministic, versioned checked KIR JSON without executing source; `TARGET` defaults to the host. | `0` |
| `inspect binary` | Inspect PE, ELF, and Mach-O headers and reject unknown binary formats. | `0` |
| `fmt [--check\|-w] source.kry` | Check and format valid source deterministically. | `0` |
| `lsp` | Serve LSP requests over standard input/output until the client exits. | `0` after `shutdown` and `exit` |
| `repl` | Run the interactive read-evaluate-print loop. | `0` |
| `doctor` | Report native installation readiness. | `0` |
| `version` | Print the compiler version. | `0` |
| Invalid usage or a forbidden external toolchain | Print a categorized CLI error naming the requested format and required dependency. | `2` |
| Source, type, runtime, artifact, or I/O failure | Print a categorized diagnostic. | `1` |
| Missing built executable | Print an actionable build message. | `69` |

Diagnostics use the stable form `error[category]: file:line:column`, followed by a short message, source excerpt, and caret when source is available. `--json` emits one machine-readable object with a stable `KRY001`–`KRY008` code, category, severity, source, line, column, and message.

`--format=llvm-ir` is rejected explicitly until Kryndel has a real lowering to LLVM's typed SSA model. It never emits placeholder IR.

## KRYNATIVE6 format

The artifact is a deterministic, self-contained bundle. It is written through a temporary file, flushed and synchronized, then renamed atomically:

```text
KRYNATIVE6\0

u32 format version (=6)
u64 compiler-identity length, UTF-8 bytes
u64 language-version length, UTF-8 bytes (currently `1.0.0`)
three-byte header tag `KRY`
u64 target identity length, UTF-8 bytes (`portable/any` in KRYNATIVE6)
u32 source-entry count
repeat source-entry count:
  u64 logical path length, UTF-8 bytes
  u64 package visibility scope length, UTF-8 bytes
  u64 source length, exact UTF-8 source bytes
  32-byte SHA-256 of those source bytes
u64 canonical KIR length
32-byte SHA-256 of those KIR bytes
exact canonical KIR JSON bytes
```

The `<root>` entry is always first; all remaining entries are sorted by canonical UTF-8 logical path. Module paths and visibility scopes are relative, traversal-safe identifiers. KRYNATIVE6 uses a target-neutral KIR so the same checked artifact can run across supported operating systems and architectures; older versions retain their recorded host target. The decoder rejects incompatible compiler or target metadata, truncated fields, integer-size inconsistencies, duplicate entries, invalid hashes, unsafe paths, trailing bytes, and source artifacts masquerading as modules. It decodes and validates the typed KIR, then the engine checks that it is byte-for-byte the canonical KIR regenerated from the embedded source files. Missing external modules therefore cannot alter execution. Package visibility metadata preserves private access between the source files of the same manifest-backed package.

The reader also accepts KRYNATIVE5 version 5, KRYNATIVE4 version 4, and legacy KRYNATIVE3 version 3 files; v3 uses compiler identity `kryndel-go-1.2.0` and language version 1.0.0. V3–v5 artifacts are rechecked from their source entries and have KIR regenerated at load time. KRYNATIVE4 and earlier artifacts retain file-local module visibility because they predate package-scope metadata. The former `KRYNATIVE1` single-source container is rejected.

## Native binary formats

`internal/kry/native.go` produces real, runnable executables through a C-based
ahead-of-time backend. Validated MIR is lowered to C by
`internal/kry/codegen.go`, linked against the ordered runtime fragments from
the independent leaf package `internal/cruntime`, and compiled by the host C
toolchain:

| Target | Compiler | Output |
| --- | --- | --- |
| `linux-x64` | `cc`/`gcc`/`clang` | ELF64 executable |
| `linux-arm64` | `aarch64-linux-gnu-gcc` | ELF64 executable |
| `windows-x64` | MinGW-capable `gcc` | PE32+ executable |

Windows arm64 PE output is not supported by the C AOT backend yet. A target
alias being accepted by the CLI does not imply that every output format can
produce it; unsupported format/target pairs fail before C generation.

`kry capabilities` prints the canonical output-format and target matrix;
`kry --json capabilities` emits the same rows as JSON. The matrix is generated
from the target policy used by native build validation. `supported` means the
backend implements that format/target pair, while `toolchain` names any
external compiler requirement; it does not claim that compiler is installed
on the current host. `partial` marks a bounded backend subset.
The `feature_scope` field summarizes the backend, but this matrix does not yet
probe every language construct and builtin independently.

Use `kry capabilities --builtins` for a generated row for each registered
builtin and declared target, with interpreter, C AOT, direct ELF, direct PE,
and current self-hosted subset status. JSON consumers can run `kry --json capabilities
--builtins`. Native statuses are derived from generated backend dispatch
inventories; `partial` marks bounded implementations such as the direct
machine-code subsets, plain-HTTP C AOT, and the current self-hosted frontend.
The direct ELF `str` subset covers the scalar output types plus `Nil`; direct
PE `str` covers `Int`, unsigned integers, `Bool`, and `String`. Both remain
`partial` because they do not implement every type accepted by interpreter
`str`.

> [!IMPORTANT]
> `supported` describes backend support for a format and target; it does not
> confirm that the required external compiler is installed. Run `kry doctor`
> to check the current host.

Use `kry capabilities --features` for the combined language matrix. It lists
every registered builtin, expression kind, statement kind, pattern kind,
unary and binary operator, and declared language type for every native target.
The JSON form is `kry --json capabilities --features`. The generator reads the
Go backend dispatch and the Stage 3 source compiler's syntax and builtin
recognition; native builds consult the same generated inventories before
emitting C or machine-code output. `supported` means the backend has a lowering
or runtime handler for that item and the target is allowed; `partial` means a
bounded implementation exists; `unsupported` means no handler is advertised
for that backend/target. These inventories describe dispatch coverage and do
not by themselves prove semantic parity across all input combinations.

`tests/conformance/native-backend-parity.kry` is run unchanged against the
interpreter, C AOT, Linux x64 ELF-direct, and Windows x64 PE-direct. It checks
scalar and string output, function returns, the signed Int minimum, mutable
values, and the `print`, `println`, and `str` capability rows. Runtime
error edges have backend-specific differential regressions alongside this
fixture, including bounded HTTP, Option/Result diagnostics, and PE conversion
failures.

The `KRY_CC` environment variable overrides the compiler. Successful builds
print the selected backend and build-time toolchain dependency. Use
`--no-external-toolchain` to make a no-compiler requirement explicit; `elf`,
`exe`, and `pe` fail before C generation or process execution. `elf-direct` is
available only for its documented subset and rejects unsupported source before
emitting an executable. `--format=c` emits C source for inspection or later use
with a separately managed toolchain; this command itself does not invoke one.

Direct ELF and PE own `Shared[T]` cells and actor mailboxes. They now also lower
the deterministic worker handles and task groups used by `thread_spawn`,
`task_spawn`, `await`, `await_timeout`, and the `task_group_*` builtins. A spawn
stores a worker entry in a native handle; `await` and `task_group_wait` invoke
each worker at most once, on demand. `await_timeout` rejects negative durations
and returns `Result[T,String]`; because these handles preserve the previous
deterministic backend model, it does not interrupt an already-running worker.
Cancelling a group marks it cancelled and `task_group_wait` returns
`err("task group cancelled")` after running its children. The C AOT route no
longer lowers Shared, actor, worker, or task-group builtins. The C AOT runtime
implements immutable values with an arena budget, checked arithmetic, and
per-block `defer` unwinding for its accepted subset. Those implementation
choices do not establish parity for every interpreter input; the capability
matrix reports lowering coverage, and parity still depends on the targeted
regression tests for each operation. The C AOT backend supports functions,
recursion, `if`/`else`, `while`, `for`, `match`, structs, enums, arrays, maps,
sets, strings, bytes, `Option`, `Result`, `defer`, and closed generic
monomorphization. Its builtin subset is reported by the capability matrix.
C AOT no longer lowers the `?` operator. Host-integrated builtins are added to
the native support matrix only when the generated C runtime has an
implementation for the selected target; until then they are rejected with a
categorized diagnostic instead of silently degrading.

Twentieth retired feature: `?` now lowers directly for Linux amd64 ELF and Windows
amd64 PE. It returns the original `none` or `err` on failure, unwraps the
success payload, and preserves the wrapper for `return value?`. Its generated-C
lowering has been removed. `defer` remains C-only.

Direct ELF and PE own filesystem access on their supported hosts. The C AOT
backend rejects `fs_*` builtins; use `--format=elf-direct` on Linux amd64 or
`--format=pe-direct` on Windows amd64. Both direct backends provide reads and
writes, directory listing and creation, removals, copies and moves, file type
and metadata queries, path joining and normalization, and temporary paths.

Both direct backends support `len(String)` as a count of Unicode code points
and `len` for scalar arrays. ELF also supports `len(Bytes)`.

Direct ELF and PE lower `abs`, `min`, and `max` for matching `Int`, unsigned
integer, and `Float` operands. They evaluate arguments from left to right.
`abs` reports a runtime error for the minimum `Int`, whose positive value
cannot be represented.

Both direct backends implement `contains`, `starts_with`, and `ends_with`
for String operands using the same byte comparisons. Empty search strings
match, and arguments are evaluated from left to right.

Direct PE also supports `int` for Int, unsigned integers, Bool, and complete
decimal Strings. It supports `assert` and `assert_eq` for Bool, integer,
and String values as appropriate. Decimal overflow, out-of-range unsigned
conversion, and failed assertions report runtime errors.

Direct PE supports `Option` with integer, Bool, and String payloads through
`some`, `none`, `is_some`, `is_none`, and `unwrap_or`. It also supports
`array_get` for scalar arrays and `array_min` and `array_max` for Int arrays.
Out-of-range lookups and empty extrema return `none`.

Both direct backends implement `set_contains`, `set_insert`, `set_len`,
`set_remove`, and `set_to_array`. C AOT no longer lowers these set builtins.

Both direct backends implement `map_contains_key`, `map_get`, `map_insert`,
`map_keys`, `map_values`, and `map_remove`. C AOT no longer lowers these map
builtins.

Direct PE also supports `Result` with integer, Bool, and String payloads.
`ok`, `err`, `is_ok`, `is_err`, `result_error`, and `result_unwrap` use
the same tagged values as ELF. Unwrapping an error prints its payload to
standard error and exits with status 1.

Both direct backends support `array_contains` and `array_index_of` for
matching scalar elements. The index is the first matching position and is
absent when no element matches. String elements are compared by value.

Direct PE supports `array_set` for scalar arrays. It returns a new array
on success and a String error for an out-of-range index. The original array
remains unchanged.

Both direct backends sort Int, unsigned integer, and String arrays by
creating a copy and sorting it in place. String ordering uses byte order,
matching the interpreter. The heap sort uses constant additional storage
besides the copied array.

The Linux String allocator and its corpus measurements are documented in
[Linux direct String and array allocation](linux-string-allocation.md).

Output is never mislabeled as native merely because a file has a native-looking
suffix. ELF-direct samples its wall-clock deadline every 64 KIR steps while
checking the instruction limit on each step.

Direct ELF and PE lower `json_array_get`, `json_array_len`, `json_bool`,
`json_int`, `json_is_null`, `json_kind`, `json_object_fields_empty_except`,
`json_object_get`, `json_object_keys`, `json_object_keys_allowed`, `json_string`,
`json_stringify`, and `json_uint` from validated `Json` slices.
`json_stringify` returns the validated serialized slice. `json_array_len` counts
root items without building a tree; `json_object_fields_empty_except` streams
object keys, accepts missing or null candidate fields, and permits an empty
array for names listed in `empty_array_fields`. Escaped keys are decoded before
comparison and the last duplicate value decides the result. `json_int` and
`json_uint` parse decimal integers with checked overflow, with `json_uint`
retaining the full UInt64 range. The scalar checks skip surrounding JSON
whitespace and preserve the interpreter's type and range errors.
`json_object_keys` decodes keys, sorts them by UTF-8 byte order, removes
duplicate decoded names, and applies the configured array-element limit before
allocating its result.

The C AOT implementation of `json_object_keys` remains until native parity is
verified. C AOT still owns `json_parse` and `json_float`; these are the
remaining JSON builtins without direct ELF or PE lowering. Its parser
canonicalizes output, replaces invalid UTF-8 and unpaired surrogate escapes
with U+FFFD, keeps the last duplicate object key, and rejects documents nested
deeper than 256 containers. Native `json_parse` must preserve this canonical
`Json` representation so object-key limits count distinct names before
allocation. Direct builds still reject `json_parse` and `json_float` with a
builtin-specific diagnostic until their native lowering is complete.

C AOT also implements the TCP client builtins `tcp_connect`, `tcp_send`,
`tcp_receive`, and `tcp_close` for Linux amd64/arm64 and Windows amd64.
Connections use nonblocking sockets; connect, send, and receive wait against a
single absolute deadline captured once at the start of each operation. Partial
writes and readiness retries reuse that deadline, so they cannot extend a send;
`tcp_send` returns the full byte count on success and an error if the deadline
expires. Receive sizes use the configured source-size limit. Closed-handle
operations, invalid ports, EOF, and unclosed-socket diagnostics are explicit;
the C runtime closes remaining sockets on exit. Operating-system connection
errors retain their broad cause but can differ in detail from Go's resolver and
socket messages. Host lookup uses synchronous `getaddrinfo`/WinSock resolution,
which the native deadline cannot interrupt. `tcp_listen`, `tcp_accept`,
`tcp_local_port`, UDP, and WebSockets remain unsupported by C AOT; the direct
ELF and direct PE backends still reject all TCP builtins. C AOT implements
`http_request` for plain `http://` URLs on Linux amd64/arm64 and Windows amd64.
It shares one `MaxWallTimeMS` deadline across connect, send, and response read,
limits response bodies to `MaxSourceBytes`, handles Content-Length and chunked
bodies, and matches the interpreter's HTTP status, invalid UTF-8, size-limit,
and timeout results. HTTPS, URL user information, custom headers, and the
separate `http_get` and `http_request_auth` builtins are not supported by this
subset; HTTPS is returned as an explicit error. Redirect responses are returned
as HTTP status errors instead of being followed. Hostname resolution is
synchronous and cannot be interrupted by the deadline. Differential execution
tests cover Linux amd64 and Windows amd64, not Linux arm64. Windows C output
links WinSock (`ws2_32`); add `-lws2_32` when compiling emitted C source
manually.

### SQLite in C AOT

The generated-C AOT backend implements `sqlite_open`, `sqlite_exec`,
`sqlite_query`, and `sqlite_close` on Linux amd64/arm64 and Windows amd64. It
loads SQLite at program startup and does not need SQLite development headers:

- Linux tries `libsqlite3.so.0`, then `libsqlite3.so`; manually compiling
  emitted C should link with `-ldl` on systems where `dlopen` is not in libc.
- Windows tries `winsqlite3.dll`, then `sqlite3.dll`.
- If neither library is available, `sqlite_open` returns an `Err` that names
  the missing runtime library. Programs can still be built without SQLite
  installed, but need one of these libraries to open a database.

`:memory:` databases and file paths are supported. Relative file paths resolve
from the process working directory and remain subject to host file permissions.
Queries return `Array[Array[String]]`: `NULL` becomes an empty string, integers
use decimal text, floats use shortest round-trip text, and TEXT/BLOB values
preserve their bytes in a Kryndel `String`. Result row count and columns per row
are each bounded by `MaxArrayElements`; allocations for rows, cells, and copied
values count against `MaxMemoryBytes`. SQLite's own internal allocations are
managed by the loaded SQLite library. A 5-second SQLite busy timeout is set on
each handle. SQLite diagnostics discard the driver's class prefix and trailing
numeric result-code suffix. The remaining message comes from the loaded SQLite
library, so wording can still vary between SQLite versions and platforms.

The C runtime finalizes active statements and closes open database handles on
runtime errors, and reports an unclosed handle at normal exit. Direct ELF and
direct PE do not implement SQLite and reject these builtins before emitting an
executable. SQLite file access is not confined by a native-runtime sandbox;
restricted interpreter mode continues to deny SQLite because database
`ATTACH` paths cannot be safely confined by the current authorizer.
Differential execution tests cover Windows amd64 and Linux amd64/WSL; Linux
arm64 is listed as a supported C AOT target but is not runtime-tested by this
matrix.

### Cryptography in native backends

Direct ELF and PE implement SHA-256/384/512/1, MD5, HMAC-SHA-256,
PBKDF2-HMAC-SHA-256, HKDF-SHA-256, random bytes, constant-time comparison,
XOR, base64/base64url, and AES-256-GCM. Their C lowering and duplicate runtime
code have been removed after direct parity coverage was in place. AES-GCM
uses AES-NI and returns an explicit error on CPUs without that instruction set.

### String-literal obfuscation

`kry build --obfuscate` lowers string literals through `k_obf_str`, which
reverses a position-dependent XOR mask at startup. The plaintext literal never
appears in the binary, so a `strings` scan does not reveal messages or secrets,
while the program's observable output is unchanged. Obfuscation complements
encryption; it does not replace it.

### Sealed artifacts

A sealed artifact (`KRYSEAL1`) is the plain `KRYNATIVE6` byte stream wrapped in
AES-256-GCM with a PBKDF2-HMAC-SHA-256 key derived from a passphrase. The
container is self-describing (magic, version, iteration count, salt, nonce,
length) so the KDF or cipher can be revised without breaking old files. The
engine decrypts a sealed artifact in memory before decoding it, so the plaintext
artifact is never written to disk. A wrong passphrase, a truncated file, or any
tampering fails the GCM tag check and is reported as a categorized artifact
diagnostic.

## Portability

The implementation uses Go fixed-width arithmetic helpers, explicit bounds checks, standard-library filesystem and process APIs, and deterministic locale-independent output. The release workflow cross-builds Linux amd64/arm64, macOS amd64/arm64, and Windows amd64 binaries with `CGO_ENABLED=0`; each artifact receives a SHA-256 manifest.

## Linux recursive removal

The direct ELF backend supports fs_remove_dir_all using descriptor-relative
Linux operations. It unlinks symbolic links without traversing them and
continues removing siblings after a failure. The first failure is reported
with its path. An attempt to remove the filesystem root returns an error.

The worker is embedded in the compiler. Its assembly source and generated
Go bytes are kept together for review. To verify or regenerate them on Linux
with GNU binutils and Go installed, run

```sh
python3 scripts/generate-fs-remove-all.py --check
python3 scripts/generate-fs-remove-all.py
```

Building and running Kryndel programs requires no assembler. The generation
tools are needed only when changing the worker.
