// Package tube é o CODIFICADOR do TUBE v4: as decisões que o formato não fixa.
//
// O formato (github.com/andradeandrey/tube-verify/v4) diz como ler um stream
// e garante |orig − rec| ≤ bound para qualquer escolha. Aqui mora o que decide
// o TAMANHO: qual preditor por trecho (FitLine, BestLag, Simulate), qual
// tamanho de trecho e estágio de entropia por canal, quando usar ordem alta, e
// a conferência do bound pela letra (…Garantido).
//
// Nada aqui é necessário para verificar um pacote: quem confere usa só o
// tube-verify.
package tube

import (
	"math"
	"math/bits"

	"github.com/andradeandrey/tube-verify/v4"
)

// Channel é uma série com seu bound. Period != 0 marca canal circular
// (ângulo): a distância é medida no círculo de comprimento Period.
type Channel struct {
	Name   string
	Bound  float64
	Data   []float64
	Period float64
}

// custo aproximado de um residual em quintos de bit — proxy INTEIRO para
// ranquear modos: o codec JS precisa reproduzir a escolha exatamente, e um
// proxy com Log2 (transcendental) poderia divergir no último ulp
func ProxyCost(k int64) int {
	if k == 0 {
		return 1 // ~0,2 bit
	}
	a := uint64(k)
	if k < 0 {
		a = uint64(-k)
	}
	return 10 + 10*bits.Len64(a) // ~2 + 2·log2 bits
}

// Simulate devolve o custo proxy do trecho [s,e) sob um candidato,
// reconstruindo localmente (a predição depende das reconstruções).
func Simulate(data []float64, rec []float64, sp v4.SegParams, s, e int, step float64) int {
	local := append([]float64(nil), rec...)
	cost := 0
	for i := s; i < e; i++ {
		p := v4.PredictAt(sp, local, i, s)
		k := v4.Residual(data[i], p, step, sp.Period)
		cost += ProxyCost(k)
		local = append(local, v4.Recon(p, k, step, sp.Period))
	}
	return cost
}

// FitLine ajusta a reta LSQ ao trecho cru e devolve os coeficientes
// quantizados (o que viaja) e os parâmetros reconstruídos deles.
func FitLine(data []float64, rec []float64, s, e int, step float64, period float64) (qa, qb int64, sp v4.SegParams) {
	m := e - s
	// Canal circular: a reta é ajustada no dado DESENROLADO (âncora = rec[s−1]
	// ou data[s]); a predição pode sair do intervalo canônico — o residual
	// circular e o wrap da reconstrução trazem de volta.
	yAt := func(j int) float64 { return data[s+j] }
	if period != 0 {
		u := make([]float64, m)
		anchor := data[s]
		if s > 0 {
			anchor = rec[s-1] + v4.WrapPeriod(data[s]-rec[s-1], period)
		}
		u[0] = anchor
		for j := 1; j < m; j++ {
			u[j] = u[j-1] + v4.WrapPeriod(data[s+j]-data[s+j-1], period)
		}
		yAt = func(j int) float64 { return u[j] }
	}
	// float64(...) em todos os produtos que alimentam somas/subtrações:
	// anti-FMA — os coeficientes resultantes VIAJAM no stream, fusão mudaria bytes
	var sx, sy, sxx, sxy float64
	for j := range m {
		x, y := float64(j), yAt(j)
		sx += x
		sy += y
		sxx += float64(x * x)
		sxy += float64(x * y)
	}
	fm := float64(m)
	den := float64(fm*sxx) - float64(sx*sx)
	var a, b float64
	if den != 0 {
		b = (float64(fm*sxy) - float64(sx*sy)) / den
		a = (sy - float64(b*sx)) / fm
	} else {
		a = sy / fm
	}
	base := 0.0
	if s > 0 {
		base = rec[s-1]
	}
	qa = int64(math.Round((a - base) / (step / 2)))
	qb = int64(math.Round(b * 2 * float64(m) / step))
	pa, pb := v4.RegParams(qa, qb, base, m, step)
	return qa, qb, v4.SegParams{Mode: v4.ModeReg, PA: pa, PB: pb, Period: period}
}

// BestLag procura o período com menor SAD no trecho, usando o dado cru
// como proxy da reconstrução.
func BestLag(data []float64, s, e int, period float64) int {
	maxLag := min(v4.MaxLag, s-1)
	if maxLag < 2 {
		return 0
	}
	best, bestSAD := 0, math.Inf(1)
	for lag := 2; lag <= maxLag; lag++ {
		sad := 0.0
		for i := s; i < e; i++ {
			sad += math.Abs(v4.WrapPeriod(data[i]-data[i-lag], period))
		}
		if sad < bestSAD {
			bestSAD, best = sad, lag
		}
	}
	return best
}

// EncodeSegment escolhe o modo do trecho [s,e), grava header+residuais e
// devolve rec estendido. allowSea=false quando não há histórico antes de s
// (blocos seekable começam do zero).
func EncodeSegment(ms *v4.Models, enc *v4.RCEncoder, data, rec []float64, s, e int, step float64, allowSea bool, period float64) []float64 {
	qa, qb, regSP := FitLine(data, rec, s, e, step, period)
	cands := []v4.SegParams{{Mode: v4.ModeL1, Period: period}, {Mode: v4.ModeL2, Period: period}, regSP}
	if allowSea {
		if lag := BestLag(data, s, e, period); lag > 0 {
			cands = append(cands,
				v4.SegParams{Mode: v4.ModeSea, Lag: lag, Period: period},
				v4.SegParams{Mode: v4.ModeSea0, Lag: lag, Period: period})
		}
	}
	if ms.Alta && period == 0 { // sem parâmetros por trecho; canal circular não usa
		for j := range v4.HighOrders {
			cands = append(cands, v4.SegParams{Mode: v4.ModeH0 + j, Rampa: ms.Rampa})
		}
	}
	best, bestCost := cands[0], int(^uint(0)>>1)
	for _, sp := range cands {
		cost := Simulate(data, rec, sp, s, e, step)
		switch sp.Mode { // custo dos parâmetros no header do trecho (~9 bits/byte × 5)
		case v4.ModeReg:
			cost += 45 * (UvarintLen(v4.Zigzag64(qa)) + UvarintLen(v4.Zigzag64(qb)))
		case v4.ModeSea, v4.ModeSea0:
			cost += 45 * UvarintLen(uint64(sp.Lag))
		}
		if cost < bestCost {
			best, bestCost = sp, cost
		}
	}
	ms.Mode.Encode(enc, best.Mode)
	switch best.Mode {
	case v4.ModeReg:
		ms.PutU(enc, v4.Zigzag64(qa))
		ms.PutU(enc, v4.Zigzag64(qb))
	case v4.ModeSea, v4.ModeSea0:
		ms.PutU(enc, uint64(best.Lag))
	}
	for i := s; i < e; i++ {
		p := v4.PredictAt(best, rec, i, s)
		k := v4.Residual(data[i], p, step, period)
		ms.EncodeSym(enc, k)
		rec = append(rec, v4.Recon(p, k, step, period))
	}
	return rec
}

func EncodeChannelV4Seg(c Channel, segIdx int, useBin bool) []byte {
	return EncodeChannelV4Cfg(c, segIdx, useBin, false)
}

// EncodeChannelV4Cfg: alta=true habilita os modos de ordem alta e marca
// v4.AltaBit no header; alta=false é o v4 de sempre, byte a byte.
func EncodeChannelV4Cfg(c Channel, segIdx int, useBin, alta bool) []byte {
	step := 2 * c.Bound
	seglen := v4.SegLens[segIdx]
	ms := v4.NewModels(useBin)
	if alta {
		ms.EnableAlta()
	}
	enc := v4.NewRCEncoder()
	rec := make([]float64, 0, len(c.Data))
	for s := 0; s < len(c.Data); s += seglen {
		rec = EncodeSegment(ms, enc, c.Data, rec, s, min(s+seglen, len(c.Data)), step, true, c.Period)
	}
	hdr := byte(segIdx)
	if useBin {
		hdr |= 0x80
	}
	if alta {
		hdr |= v4.AltaBit
	}
	return append([]byte{hdr}, enc.Finish()...)
}

func UvarintLen(u uint64) int {
	n := 1
	for u > 127 {
		u >>= 7
		n++
	}
	return n
}

// EncodeChannelV4 escolhe tamanho de trecho e estágio de entropia por canal,
// pelo tamanho final — bitplane ganha onde zeros dominam, alfabeto ganha em
// residuais densos (ECG); a escolha viaja no header do canal.
func EncodeChannelV4(c Channel) []byte {
	var best []byte
	for si := range v4.SegLens {
		for _, binary := range [2]bool{false, true} {
			if cand := EncodeChannelV4Seg(c, si, binary); best == nil || len(cand) < len(best) {
				best = cand
			}
		}
	}
	return best
}
