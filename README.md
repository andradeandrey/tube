# tube

Encoder for the TUBE v4 format: compresses time series with a **maximum
per-sample error (±ε) that is checked before the package is handed over**.
Anyone can check the resulting package with
[tube-verify](https://github.com/andradeandrey/tube-verify), without trusting
whoever compressed it.

[Português](README.pt-BR.md)

    tube pack exemplo/temperatura.csv 0.1 out/temperatura --limiar 25

    temperatura: 2880 amostras, ε=±0.1 conferido em toda amostra válida
      2850 válidas, 30 lacunas (NaN), máscara 12 B
      limiares exatos [25]: 21 amostras corrigidas, remendo 45 B
      stream 521 B + índice 12 B + máscara 12 B + remendo 45 B = 590 B (39.1× menor que float64 cru)
      erro máximo medido 0.1

The tool prints in Portuguese. That output reads: 2880 samples, ε=±0.1 checked
on every valid sample; 2850 valid, 30 gaps; exact threshold 25 with 21 samples
corrected; 590 bytes in total, 39.1× smaller than raw float64; maximum measured
error 0.1.

The example signal is synthetic and smooth. The compression ratio depends on the
signal and on ε; measure it on your own data.

## What it guarantees

- **Bound to the letter.** `Pack` only returns the package after decoding it and
  checking `|original − reconstruction| ≤ ε` on every valid sample.
- **A gap never becomes data.** NaN in the input goes to a lossless mask
  (`.lac`). Reconstruction returns NaN there, never an interpolated value.
- **Exact threshold, when declared.** With `--limiar θ`, the decision
  "value ≤ θ" gives the same result on the original and on the reconstruction,
  for every sample.
- **Same bytes on every platform.** The stream is a function of the input. The
  tests require byte identity with the frozen vectors in tube-verify.

What it does **not** guarantee is under [Limits](#limits).

## Install

Binaries for Linux, macOS, Windows and FreeBSD are on the
[releases page](https://github.com/andradeandrey/tube/releases), with
`SHA256SUMS`. To check a download:

    shasum -a 256 -c SHA256SUMS --ignore-missing

Or build it (Go 1.23 or newer):

    go install github.com/andradeandrey/tube/cmd/tube@latest

## Usage

    tube pack <csv[.gz]> <bound> <prefix> [--keyframe N] [--col N] [--alta] [--limiar θ1,θ2,…]

| option | what it does |
|---|---|
| `<bound>` | ε: the maximum error accepted per sample, in the unit of the data |
| `--keyframe N` | samples per block (GOP), default 600. Smaller block: a query touches fewer bytes. Larger block: smaller stream |
| `--col N` | CSV column. Without it, the first column that has numbers |
| `--alta` | tries high-order predictors. Only pays off on very smooth signals (ephemerides, computed trajectories) |
| `--limiar θ1,θ2` | thresholds for which the decision "value ≤ θ" must come out exact |

In the CSV, write `NaN` where a sample is missing. A line with no number is
skipped as a header and does not become a gap.

The output is a package:

| file | what it is |
|---|---|
| `<name>.v4s` | stream, in blocks that decode on their own |
| `<name>.idx` | index: minimum and maximum of the reconstruction per block |
| `<name>.manifest.json` | n, ε, block size and the SHA-256 of each piece |
| `<name>.lac` | only with gaps: where they were |
| `<name>.lim` | only with thresholds: the patch that makes the decision exact |

To verify, reconstruct and query:

    tube-verify verify   out/temperatura.manifest.json exemplo/temperatura.csv
    tube-verify recon    out/temperatura.manifest.json back.csv
    tube-verify consulta out/temperatura.manifest.json --acima 27.5
    tube-verify limiar   out/temperatura.manifest.json --theta 25

### As a library

```go
p, err := tube.Pack("temperatura", data, 0.1, tube.Opcoes{Keyframe: 600, Limiares: []float64{25}})
// p.Stream, p.Index, p.ManifestJSON, p.Lacunas, p.Remendo
```

The channel functions (`EncodeChannelV4`, `EncodeChannelV4Seek`,
`EncodeChannelV4AltaGarantido` and the others) are described in
[docs/como-funciona.md](docs/como-funciona.md) (in Portuguese).

### A note on names

Identifiers, flags and code comments are in Portuguese. A short glossary:

| in the code | meaning |
|---|---|
| `lacuna` | gap: a missing sample |
| `limiar` | threshold |
| `remendo` | patch: the side file that makes a threshold decision exact |
| `garantido` | guaranteed: the bound was checked after encoding |
| `alta` | high order (predictor) |
| `consulta`, `acima`, `abaixo`, `entre` | query, above, below, between |

## Why the encoder is open

This repository was private until December 2026. We opened it for two reasons.

1. **Whoever sells measurement as evidence cannot ask for trust in the
   encoder.** The verifier was already open and is enough to check a package.
   But it checks what arrived, not what failed to arrive. To know what the
   encoder decides to record, you have to read the encoder.
2. **The secret was not there.** The open decoder defines the format, and the
   frozen vectors work as an executable specification. In a test of ours, an AI
   agent with access only to the public verifier repository rewrote this
   encoder in about ten minutes: 55 of 55 vectors identical, and 109 of 125
   cases identical on unseen series, all of them valid. It was a single run,
   with isolation by instruction only. That was enough to decide.

## Limits

- **One channel per package**, format v4.
- **Without the originals, ε is a claim by whoever compressed.** Proving the
  bound requires the originals in the hands of whoever checks.
- **A package proves what was delivered, not what was left out.** The gap mask
  declares where there is no data, but nothing here stops a producer from
  cutting the start or the end of a series before packing.
- **Memory on microcontrollers.** The code compiles and passes the vectors on
  32-bit targets with software floating point (ARMv5, ARMv6, ARMv7 and RISC-V
  rv32imac, under emulation). `EncodeChannelV4Seek` does not fit in 64 KB of
  RAM: it runs two entropy coders at once and allocates on every block. It has
  not been tested on physical hardware.
- **Functions without `Garantido` in the name do not check the bound.** On very
  large values (around 10⁷ with ε of 10⁻³), floating-point rounding can exceed
  ε by a tiny fraction. `Pack` and the `…Garantido` functions check and
  correct.
- **No published speed measurements** for machines other than ours.

## Development

    go test ./...
    ./build.sh v0.2.0        # release binaries in dist/

Release binaries are built with `-trimpath`, without CGO and without a build
ID, so that the same Go version produces the same bytes. See
[docs/release.md](docs/release.md) (in Portuguese).

## License

Apache-2.0. See `LICENSE`.
