# Releases and binaries

[Português](release.pt-BR.md)

`./build.sh <version>` writes one binary per platform and a `SHA256SUMS` file
to `dist/`.

| file | platform |
|---|---|
| `tube-<version>-linux-amd64` | Linux x86-64 |
| `tube-<version>-linux-arm64` | 64-bit ARM Linux |
| `tube-<version>-linux-armv7` | 32-bit ARM Linux with FPU (Raspberry Pi 2 and later) |
| `tube-<version>-linux-armv6` | 32-bit ARM Linux (Raspberry Pi 1 and Zero) |
| `tube-<version>-linux-riscv64` | 64-bit RISC-V Linux |
| `tube-<version>-darwin-arm64` | macOS on Apple Silicon |
| `tube-<version>-darwin-amd64` | macOS on Intel |
| `tube-<version>-windows-amd64.exe` | Windows x86-64 |
| `tube-<version>-windows-arm64.exe` | Windows on ARM |
| `tube-<version>-freebsd-amd64` | FreeBSD x86-64 |

## How to reproduce

The binaries are built without CGO, with `-trimpath` and an empty `-buildid=`.
With the same Go version and the same commit, `./build.sh` should produce the
same bytes. The Go version used for each release is in the release notes.

    git checkout v0.2.0
    ./build.sh v0.2.0
    shasum -a 256 -c dist/SHA256SUMS

The binaries are not signed. `SHA256SUMS` protects against a corrupted
download, not against a release tampered with at the source: for that, build
from the code and compare the hashes.

## What was actually run

For v0.2.0, the Linux amd64, arm64, armv7, armv6 and riscv64 binaries and the
macOS arm64 binary were executed and produced the same stream for the example.
The Windows, FreeBSD and macOS Intel binaries were only compiled.
