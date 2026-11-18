# Bootstrap contract

**Current status (18 November 2026):** the current Go 1.27.1 Stage 0 build
emitted the locked 200,830,345-byte source compiler KIR and regenerated the
checked-in Stage 1 seed through the typed source path. The standalone
`scripts/bootstrap-stage3.sh` passes on Linux amd64: Stage 1, 2, and 3 run the
smoke and enum-match fixtures, and their compiler ELFs have the same SHA-256
recorded in the lock. This establishes the documented compiler subset. Stage 4,
full language support, and complete cross-target self-hosting remain unimplemented;
the dedicated Go provenance test and GitHub CI run are still useful independent
checks after this change is published.

This document names the compiler stages and the proof required at each
boundary. The numbered `Stage 14` through `Stage 38` notes in
[`README.md`](README.md) describe incremental features; they are not the
bootstrap stage numbers below.

Every accepted stage must record: the source revision anchor, exact rebuild
command, target triple, expected artifact names, SHA-256 hashes, and whether the
command invoked Go, C, an assembler, a linker, or the previous compiler. The
revision anchor must be an ancestor of the checkout; the lock's source hashes
bind the exact current input bytes without requiring a commit to contain its
own hash. A stage is not reproducible until a second clean build produces
identical hashes.

The source frontend fills `KIRTypedArena` directly, validates it through
`validate_kir_typed_arena`, and passes `ValidatedKIR` to the lowerer. Portable
KIR decoding and optional `--emit-kir` output remain boundary operations. The
regenerated lock records the current source files, including
`kir_typed_arena.kry`, the measured Stage 0 KIR, and Stage 1–3 compiler hashes.
The checks establish the current bounded chain; they do not prove unsupported
language constructs or host targets.

| Bootstrap stage | Compiler and job | Expected output | Required independence proof | Current evidence |
| --- | --- | --- | --- | --- |
| 0 | Go reference compiler built from `cmd/kry` and `internal/kry`. | Linux amd64 host `kry` executable. | This is the trusted reference used only to regenerate the checked-in Stage 1 seed. Record its exact build command, executable hash, and Go version. | Schema 3 of `selfhost/bootstrap.lock.json` records Go 1.27.1, `CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-s -w' -o <tmp>/kry ./cmd/kry`, and the executable SHA-256. The provenance test builds that executable, verifies its hash, emits and hashes portable KIR as a separate output-boundary check, then runs `source_kir_compiler.kry` on its own source file to build Stage 1 through `compile_path` and the typed arena. It does not feed that JSON back through `kir_backend.kry`. Resource bounds are recorded in the lock. Ordinary CLI commands retain their 256 MiB memory, 64 MiB JSON, and 1,000,000-element defaults. Input hashes bind the exact source files, while `source_revision` is a history anchor required to precede the checkout. |
| 1 | Checked-in Stage 1 compiler, reproducible from Stage 0. | `source-kir-compiler-stage1.elf` Linux amd64 executable built directly from `source_kir_compiler.kry`. | The normal Stage 1–3 bootstrap starts from this Kryndel compiler seed and does not require Go. Regenerating and validating the seed may use Stage 0. | The measured Stage 0 build regenerated this seed through the typed source path; its hash matches the checked-in file and lock. The standalone script compiles and runs smoke and enum-match fixtures with the checked-in seed. `scripts/build-selfhost-pe.sh` produced a Windows PE from `examples/fibonacci.kry`; the PE ran natively on Windows and printed `55`. |
| 2 | Stage 1 uses the source compiler's import resolver on the checked-in `source_kir_compiler.kry` → `dynamic_backend.kry` → `validated_kir.kry`/`kir_typed_arena.kry` → `elf_backend.kry`/`native_image.kry`/`pe_backend.kry` module graph. `kir_arena.kry` remains a standalone generic JSON arena test utility. | Second-level source compiler ELF and its source modules. | Stage 1 itself must compile the module graph and fixtures without launching Go, C, an assembler, a linker, or its earlier Stage 0 host. | The second half of `TestStage36KryndelSecondCompilerBootstrap` covers smoke, enums, modules, and Windows PE. The local locked bootstrap also rebuilt Stage 2 and ran smoke and enum fixtures without Go, C, an assembler, or a linker. This proves the tested subset, not complete language support. |
| 3 | Rebuild the second-level source compiler from the same checked-in module graph using that compiler itself. | Rebuilt compiler ELF with byte-identical SHA-256. | The rebuild must succeed without Stage 0 and without Go, C, an assembler, a linker, or an earlier compiler. | The local `scripts/bootstrap-stage3.sh` verified input and artifact hashes, ran smoke at every stage and enum-match at Stages 1–3, and required Stage 2 and Stage 3 to match byte-for-byte. Both hashes are `20db3049d5e09ecfd6c17f8857d7ae1a9cea4e861261be82069b981e34c02eae`. The independent Go provenance test remains the CI gate. This claim remains limited to the tested compiler subset. |
| 4 | Compile the complete published language specification for every declared target. | Release compiler artifacts and the compatibility fixture results for every target. | The compiler must accept the full language and all its targets; every target build must honor the target's declared external-toolchain policy. | Not implemented. General heap values, linker/object-file support, full Windows language parity, and other documented unsupported features remain outstanding. |

## Reproducing the current Stage 1–3 probe

On Linux amd64 with Bash and coreutils, run from the repository root:

```bash
./scripts/bootstrap-stage3.sh
```

The standalone script verifies the checked-in Stage 1 ELF seed, runs a fixture
with it, builds Stage 2 from the checked-in Kryndel module graph, and has Stage 2
rebuild itself as Stage 3. It verifies the seed, source, and compiler hashes and
requires byte-identical Stage 2 and Stage 3 ELFs. This path does not invoke Go,
C, an assembler, or a linker.

Every source listed by the script must have an observed normalized LF SHA-256
in the lock. Stage 0 KIR size and hash and Stage 1–3 ELF hashes are measured
outputs of the complete regeneration run; do not substitute unverified
expected values to make the checks pass.

To regenerate the seed and prove it matches the checked-in executable, use the
locked Go 1.27.1 reference build:

```bash
go test ./internal/kry -run '^TestStage36KryndelSecondCompilerBootstrap$' -count=1 -timeout=90m -v
```

That provenance check creates Stage 0, emits and verifies portable KIR, then
runs the self-host source compiler on its own Kryndel source to regenerate
Stage 1 through the typed arena path. It continues through Stage 2 and Stage 3.
The normal bootstrap does not need this Go-based seed regeneration. Both paths
cover the bounded Linux amd64 compiler subset; neither claims full-language
or cross-target parity.

The repeated cross-platform Go verification matrix may set
KRY_SKIP_STAGE36_BOOTSTRAP=1 to avoid regenerating the Linux compiler in every
test invocation. The dedicated bootstrap job sets
KRY_REQUIRE_LOCKED_BOOTSTRAP=1, which overrides that skip and makes the full
Stage 0-to-Stage 3 provenance test mandatory.

## Windows host boundary

Stage 1, Stage 2, and Stage 3 compiler artifacts are Linux amd64 ELFs. The
current Windows CI route builds the Stage 2 compiler on Linux, asks that
compiler to serialize one supported Kryndel program as PE32+, then passes the
PE to a Windows amd64 runner. During this source-to-PE invocation the Stage 2
process receives a `PATH` pointing to a newly created empty directory. The
Windows test checks the PE machine, format, console subsystem, exit status,
and exact output. The probe covers
imported scalar-field structs, struct function passing/return, a fieldless enum
match, and printing. It does not run the Stage 2 ELF on Windows or establish a
native Windows Stage 2/Stage 3 bootstrap.

The current PE subset also prevents emitting the complete source compiler as a
Windows-hosted compiler: attempting to compile `source_kir_compiler.kry` for
`windows-amd64` is rejected because the internal
`@kry_type_module_2_ChunkedInts.pages` field is not scalar or enum typed. The
native Windows test therefore consumes the PE produced by Stage 2 on Linux;
it does not claim that a Windows PE compiler can yet compile other Kryndel
sources.

## Release gate

A future bootstrap lock file must bind each row to exact command arguments,
inputs, tool versions, target, output paths, and SHA-256 values. CI must rebuild
each claimed stage in a clean directory and fail if hashes differ or a
forbidden compiler process is launched after the stage boundary. Do not mark
Stage 3 or Stage 4 complete based only on the current Stage 36 bootstrap and
Stage 39 FFI probes.
