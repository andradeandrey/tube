# Releases e binários

[English](release.md)

`./build.sh <versão>` gera em `dist/` um binário por plataforma e o arquivo
`SHA256SUMS`.

| arquivo | plataforma |
|---|---|
| `tube-<versão>-linux-amd64` | Linux x86-64 |
| `tube-<versão>-linux-arm64` | Linux ARM de 64 bits |
| `tube-<versão>-linux-armv7` | Linux ARM de 32 bits com FPU (Raspberry Pi 2 em diante) |
| `tube-<versão>-linux-armv6` | Linux ARM de 32 bits (Raspberry Pi 1 e Zero) |
| `tube-<versão>-linux-riscv64` | Linux RISC-V de 64 bits |
| `tube-<versão>-darwin-arm64` | macOS em Apple Silicon |
| `tube-<versão>-darwin-amd64` | macOS em Intel |
| `tube-<versão>-windows-amd64.exe` | Windows x86-64 |
| `tube-<versão>-windows-arm64.exe` | Windows ARM |
| `tube-<versão>-freebsd-amd64` | FreeBSD x86-64 |

## Como reproduzir

Os binários são compilados sem CGO, com `-trimpath` e `-buildid=` vazio. Com a
mesma versão do Go e o mesmo commit, `./build.sh` deve produzir os mesmos
bytes. A versão do Go usada em cada release está nas notas da release.

    git checkout v0.2.0
    ./build.sh v0.2.0
    shasum -a 256 -c dist/SHA256SUMS

Os binários não são assinados. O `SHA256SUMS` protege contra download
corrompido, não contra uma release adulterada na origem: para isso, compile do
código e compare os hashes.
