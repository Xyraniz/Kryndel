# Build and release guide

Kryndel can be built from source with Go 1.27.1 or newer and the modules listed in `go.mod`. The supported release targets are Linux amd64/arm64, macOS amd64/arm64, and Windows amd64; distributed binaries are built with `CGO_ENABLED=0` and include their Go dependencies, so they require no external runtime:

```bash
make
./tools/kry version
```

The launcher does not detect or invoke C, Python, Rust, or Node.js. When `build/kry` is missing it exits with `69` and instructs the developer to run `make build`. Numeric operations, channels, workers, filesystem checks, and serialization use Go code; host integrations also use the Go modules declared in `go.mod`.

A reproducible verification build uses the following targets:

```bash
make clean
make test
make test-static
make test-race
make coverage
make check-docs
make release
```

Artifacts are created only by `kry build`. The `KRYNATIVE6` container records the format version, compiler version, language version, target-neutral identity, package visibility scopes, a deterministic source-entry order, exact source bytes, canonical typed KIR, and SHA-256 hashes. The decoder also accepts KRYNATIVE5, KRYNATIVE4, and KRYNATIVE3; older artifacts are checked from source and have KIR regenerated at load time. Imported source modules are embedded, while timestamps, host paths, random identifiers, and generated binaries are excluded from the content. Writes are atomic and the decoder validates metadata, lengths, paths, hashes, duplicates, embedded KIR, source-to-KIR equality, and trailing bytes before execution. Release automation should build on each supported platform and publish only binaries that actually completed that platform's build.

The repository CI uses `go vet`, race detection, fuzz smoke tests, coverage, documentation audits, cross-compilation, reproducible artifact comparisons, and a clean-environment execution job. Go's race detector is the applicable concurrency sanitizer for this implementation; no C/ASan/UBSan job is required because production C is absent. For each release target, the GitHub release workflow creates an SPDX 2.3 SBOM from the built release executables with Syft, validates that it contains Go module records, and records target/compiler identity. After collecting all targets, the publish job writes one `SHA256SUMS` covering each `kry-*` binary, installer, SBOM, and provenance file; it does not hash itself.

## Windows installer and Discord scope

Releases also publish `kry-installer-windows-amd64.exe`. It verifies the CLI against the release's `SHA256SUMS` (or an explicitly supplied `KRY_EXPECTED_SHA`), installs it under the current user's configuration directory, and persists that directory in the user's `PATH` without requiring administrator rights. The checksum is downloaded from the same release and is not a digital signature. The `discord` package supports bot accounts and moderation endpoints such as ban, unban, and kick. A separate `discord-self` experiment supports a small user-account API surface, but Discord prohibits automating normal user accounts; bot accounts remain the supported choice.
