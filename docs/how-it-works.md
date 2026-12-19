# How the encoder works

[Português](como-funciona.pt-BR.md)

The format, that is, how to read a stream, lives in
[tube-verify/v4](https://github.com/andradeandrey/tube-verify/tree/main/v4). The
format guarantees `|original − reconstruction| ≤ ε` for any choice the encoder
makes. This repository only decides the **size**.

## The path of one sample

1. **Closed-loop quantization.** The step is `2ε`. The encoder predicts the
   sample from the previous reconstruction (the same one the decoder will have)
   and stores the integer residual `k = round((value − prediction) / step)`.
2. **Predictor per segment.** The series is cut into segments. For each segment
   the encoder simulates the prediction modes and keeps the one with the lowest
   estimated cost: last value, fitted line (`FitLine`), seasonal with one lag
   (`BestLag`), and the high-order ones when requested.
3. **Entropy.** The residuals go to a range coder with adaptive models. There
   are two flavours (alphabet and binary); the encoder produces both and keeps
   the smaller.
4. **Check.** The `…Garantido` functions and `Pack` decode the result and
   compare it with the original. If any sample exceeds ε because of rounding,
   the encoder redoes the work with a slightly smaller internal ε.

## Files

| file | what is in it |
|---|---|
| `segmento.go` | cost, simulation and choice of the predictor per segment; whole channel (`EncodeChannelV4`) |
| `seek.go` | stream in independent blocks (GOPs), choice of entropy flavour, high order |
| `garantia.go` | checking the bound to the letter, and the internal ε |
| `pack.go` | `Pack`: gaps, thresholds, index, manifest and the final check |
| `paralelo.go` | parallel loop over blocks |
| `cmd/tube` | the command line |

## Channel functions

| function | stream |
|---|---|
| `EncodeChannelV4` | whole channel, no blocks |
| `EncodeChannelV4Seek` | blocks of `keyframe` samples, each decodable on its own |
| `EncodeChannelV4Alta` | whole channel, the smaller of with and without high order |
| `EncodeChannelV4SeekAlta` | blocks, with high order |
| `…Garantido` | the same, with the bound checked; they also return the ε that goes to the decoder |

A non-zero `Channel.Period` marks a circular channel (an angle): distance is
measured on the circle.

## Determinism

The codec uses only addition, multiplication, division and rounding on
`float64`, with no transcendental functions. The vectors in
`tube-verify/vectors` were checked byte for byte on arm64, amd64, WebAssembly,
32-bit ARM with software floating point and RISC-V rv32imac, with the Go
compiler and with TinyGo. The 32-bit targets ran under emulation.

## What is not here

- Signature and receipt: the package leaves unsigned. tube-verify checks
  Ed25519 receipts and Merkle-tree inclusion when they exist.
- Several channels per package.
- An allocation-free encoding path for microcontrollers.
