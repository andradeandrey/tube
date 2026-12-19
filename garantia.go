package tube

import (
	"math"

	"github.com/andradeandrey/tube-verify/v4"
)

// ViolaBound: alguma amostra com |x − x̂| > bound (estrito; circular dobra).
func ViolaBound(data, rec []float64, bound, period float64) bool {
	for i, x := range data {
		d := math.Abs(rec[i] - x)
		if period != 0 {
			d = math.Min(d, period-d)
		}
		if !(d <= bound) { // NaN conta como violação
			return true
		}
	}
	return false
}

// GaranteBound roda `cod` (que codifica com c.Bound) e `dec` (que decodifica
// com o bound dado) até a reconstrução caber em c.Bound pela letra. Devolve o
// stream e o bound a entregar ao decoder; ok=false ⇒ canal recusado.
func GaranteBound(c Channel, cod func(Channel) []byte, dec func(enc []byte, bound float64) []float64) (enc []byte, boundDec float64, ok bool) {
	enc, boundDec, _, ok = GaranteBoundRec(c, cod, dec)
	return
}

// GaranteBoundRec devolve também a reconstrução conferida (a que o decoder vai
// produzir com boundDec) — quem monta índice por GOP não paga outro decode.
func GaranteBoundRec(c Channel, cod func(Channel) []byte, dec func(enc []byte, bound float64) []float64) (enc []byte, boundDec float64, rec []float64, ok bool) {
	enc = cod(c)
	if rec = dec(enc, c.Bound); !ViolaBound(c.Data, rec, c.Bound, c.Period) {
		return enc, c.Bound, rec, true
	}
	for m := GaranteFolga0(c.Data); m <= c.Bound/4; m *= 4 {
		c2 := c
		c2.Bound = c.Bound - m
		enc = cod(c2)
		if rec = dec(enc, c2.Bound); !ViolaBound(c.Data, rec, c.Bound, c.Period) {
			return enc, c2.Bound, rec, true
		}
	}
	return nil, 0, nil, false
}

// GaranteFolga0: primeiro encolhimento tentado — 16 ulp do maior |valor|.
func GaranteFolga0(data []float64) float64 {
	var mx float64
	for _, x := range data {
		mx = math.Max(mx, math.Abs(x))
	}
	return 16 * (math.Nextafter(mx, math.Inf(1)) - mx)
}

func EncodeChannelV4Garantido(c Channel) ([]byte, float64, bool) {
	return GaranteBound(c, EncodeChannelV4,
		func(e []byte, b float64) []float64 { return v4.MustDecodeChannel(e, len(c.Data), b, c.Period) })
}

func EncodeChannelV4AltaGarantido(c Channel) ([]byte, float64, bool) {
	return GaranteBound(c, EncodeChannelV4Alta,
		func(e []byte, b float64) []float64 { return v4.MustDecodeChannel(e, len(c.Data), b, c.Period) })
}

func EncodeChannelV4SeekGarantido(c Channel, keyframe int) ([]byte, float64, bool) {
	return GaranteBound(c, func(x Channel) []byte { return EncodeChannelV4Seek(x, keyframe) },
		func(e []byte, b float64) []float64 {
			return v4.MustDecodeChannelSeek(e, len(c.Data), keyframe, b, c.Period)
		})
}

func EncodeChannelV4SeekAltaGarantido(c Channel, keyframe int) ([]byte, float64, bool) {
	return GaranteBound(c, func(x Channel) []byte { return EncodeChannelV4SeekAlta(x, keyframe) },
		func(e []byte, b float64) []float64 {
			return v4.MustDecodeChannelSeek(e, len(c.Data), keyframe, b, c.Period)
		})
}

// EncodeChannelV4SeekComIndiceGarantido: stream, índice por GOP e o bound do
// decoder, com a reconstrução conferida. alta=true usa os modos de ordem alta
// (o menor entre com e sem). O índice é montado na grade de boundDec, que é o
// bound que o leitor vai ter em mãos. Canal circular não tem índice (nil).
func EncodeChannelV4SeekComIndiceGarantido(c Channel, keyframe int, alta bool) ([]byte, *v4.Index, float64, bool) {
	cod := func(x Channel) []byte { return EncodeChannelV4Seek(x, keyframe) }
	if alta {
		cod = func(x Channel) []byte { return EncodeChannelV4SeekAlta(x, keyframe) }
	}
	enc, b, rec, ok := GaranteBoundRec(c, cod,
		func(e []byte, b float64) []float64 {
			return v4.MustDecodeChannelSeek(e, len(c.Data), keyframe, b, c.Period)
		})
	if !ok || c.Period != 0 {
		return enc, nil, b, ok
	}
	return enc, v4.BuildIndexFromRec(rec, keyframe, b), b, true
}
