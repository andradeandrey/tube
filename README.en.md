# tube

Encoder for the TUBE v4 format: compresses time series with a **maximum
per-sample error (±ε) that is checked before the package is handed over**.
Anyone can check the resulting package with
[tube-verify](https://github.com/andradeandrey/tube-verify), without trusting
whoever compressed it.

[Português](README.md) (the Portuguese README is the complete one)

    tube pack exemplo/temperatura.csv 0.1 out/temperatura --limiar 25

## What it guarantees

- **Bound to the letter.** `Pack` only returns after decoding its own output and
  checking `|original − reconstruction| ≤ ε` on every valid sample.
- **A gap never becomes data.** NaN in the input goes to a lossless mask
  (`.lac`); reconstruction returns NaN there, never an interpolated value.
- **Exact threshold, when declared.** With `--limiar θ`, the decision
  "value ≤ θ" is identical on the original and on the reconstruction.
- **Same bytes on every platform.** Tests require byte identity with the frozen
  vectors in tube-verify.

## Install

Binaries for Linux, macOS and Windows are on the
[releases page](https://github.com/andradeandrey/tube/releases) with
`SHA256SUMS`, or:

    go install github.com/andradeandrey/tube/cmd/tube@latest

## Usage

    tube pack <csv[.gz]> <bound> <prefix> [--keyframe N] [--col N] [--alta] [--limiar θ1,θ2,…]

Then verify, reconstruct and query with `tube-verify`.

## Why the encoder is open

This repository was private until December 2026. Two reasons to open it:
whoever sells measurement as evidence cannot ask for trust in the encoder; and
the secret was not there. The open decoder defines the format and the frozen
vectors work as an executable specification. In one test of ours, an AI agent
with access only to the public verifier repository rewrote this encoder in about
ten minutes (55 of 55 vectors identical, 109 of 125 identical on unseen series,
all valid). One run, isolation by instruction only.

## Limits

- One channel per package, format v4.
- Without the originals, ε is a claim by whoever compressed.
- A package proves what was delivered, not what was left out.
- Compiles and passes the vectors on 32-bit soft-float targets (emulated), but
  `EncodeChannelV4Seek` does not fit in 64 KB of RAM. Not tested on physical
  hardware.
- Functions without `Garantido` in the name do not check the bound.

## License

Apache-2.0.
