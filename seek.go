package tube

import (
	"bytes"
	"encoding/binary"
	"sync"

	"github.com/andradeandrey/tube-verify/v4"
)

func EncodeChannelV4SeekEntropy(c Channel, keyframe int, useBin bool) []byte {
	b, _ := EncodeChannelV4SeekEntropyRec(c, keyframe, useBin, false)
	return b
}

// EncodeChannelV4SeekEntropyRec é o encoder com uma torneira: `comRec` faz ele
// devolver também a RECONSTRUÇÃO, que ele já calcula amostra a amostra para
// prever a próxima. Sem isso, quem quer o índice por GOP tem de decodificar o
// stream inteiro de novo — puro desperdício (medido: 12,8× o custo do índice).
//
// O useBin muda só o estágio de entropia (quantos bits o símbolo ocupa), nunca
// o resíduo nem a reconstrução — por isso basta capturar rec de uma passada.
//
// ★ Paralelo por GOP. O bloco é autocontido POR CONSTRUÇÃO — modelos zerados,
// range coder novo, predição que não atravessa a fronteira (é a razão de existir
// do v4s) — então codificar os GOPs em paralelo e concatenar na ordem dá o MESMO
// stream, byte a byte. Determinismo não depende do escalonamento porque nada é
// compartilhado entre blocos: cada goroutine escreve só na sua posição.
func EncodeChannelV4SeekEntropyRec(c Channel, keyframe int, useBin, comRec bool) ([]byte, []float64) {
	step := 2 * c.Bound
	nb := (len(c.Data) + keyframe - 1) / keyframe
	blocos := make([][]byte, nb)
	var recs [][]float64
	if comRec {
		recs = make([][]float64, nb)
	}
	EmParalelo(nb, func(g int) {
		s := g * keyframe
		e := min(s+keyframe, len(c.Data))
		ms := v4.NewModels(useBin)
		enc := v4.NewRCEncoder()
		// bloco = trecho autocontido: rec local, sem sazonal
		blkRec := EncodeSegment(ms, enc, c.Data[s:e], nil, 0, e-s, step, false, c.Period)
		blocos[g] = enc.Finish()
		if comRec {
			recs[g] = blkRec
		}
	})

	hdr := byte(0)
	if useBin {
		hdr = 0x80
	}
	tam := 1
	for _, b := range blocos {
		tam += len(b) + binary.MaxVarintLen64
	}
	out := bytes.NewBuffer(make([]byte, 0, tam))
	tmp := make([]byte, binary.MaxVarintLen64)
	out.WriteByte(hdr)
	for _, blk := range blocos {
		n := binary.PutUvarint(tmp, uint64(len(blk)))
		out.Write(tmp[:n])
		out.Write(blk)
	}
	var rec []float64
	if comRec {
		rec = make([]float64, 0, len(c.Data))
		for _, r := range recs {
			rec = append(rec, r...)
		}
	}
	return out.Bytes(), rec
}

// EncodeChannelV4Seek escolhe o estágio de entropia por canal, como o v4.
// Não constrói índice: quem quer o índice chama EncodeChannelV4SeekComIndice e
// não paga a captura da reconstrução aqui.
func EncodeChannelV4Seek(c Channel, keyframe int) []byte {
	enc, _ := EscolheEntropia(c, keyframe, false)
	return enc
}

// EscolheEntropia roda as duas variantes de estágio de entropia — que também
// são independentes uma da outra — e devolve a menor. `comRec` pede a
// reconstrução da passada não-binária, para o índice sair na mesma varredura.
func EscolheEntropia(c Channel, keyframe int, comRec bool) ([]byte, []float64) {
	var a, b []byte
	var rec []float64
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); a, rec = EncodeChannelV4SeekEntropyRec(c, keyframe, false, comRec) }()
	go func() { defer wg.Done(); b = EncodeChannelV4SeekEntropy(c, keyframe, true) }()
	wg.Wait()
	if len(b) < len(a) {
		return b, rec
	}
	return a, rec
}

// EncodeChannelV4SeekComIndice devolve o stream E o índice por GOP na mesma
// passada. É o caminho que todo produtor deve usar: o índice sai de graça da
// reconstrução que o encoder já produziu, em vez de custar um decode completo.
func EncodeChannelV4SeekComIndice(c Channel, keyframe int) ([]byte, *v4.Index) {
	out, rec := EscolheEntropia(c, keyframe, true)
	if c.Period != 0 {
		return out, nil // índice por GOP não vale para canal circular
	}
	return out, v4.BuildIndexFromRec(rec, keyframe, c.Bound)
}

// EncodeChannelV4Alta: o menor entre o v4 de sempre e o v4 com os modos de
// ordem alta — nunca sai maior que EncodeChannelV4. Ordem de varredura: as
// seis configurações sem alta (como EncodeChannelV4), depois as seis com;
// empate → a primeira vence.
func EncodeChannelV4Alta(c Channel) []byte {
	best := EncodeChannelV4(c)
	if c.Period != 0 {
		return best
	}
	for si := range v4.SegLens {
		for _, binary := range [2]bool{false, true} {
			if cand := EncodeChannelV4Cfg(c, si, binary, true); len(cand) < len(best) {
				best = cand
			}
		}
	}
	return best
}

// EncodeChannelV4SeekAltaCfg: o formato de blocos do v4 seek com os modos de
// ordem alta em rampa habilitados em todo bloco; header com v4.AltaBit.
func EncodeChannelV4SeekAltaCfg(c Channel, keyframe int, useBin bool) []byte {
	step := 2 * c.Bound
	nb := (len(c.Data) + keyframe - 1) / keyframe
	blocos := make([][]byte, nb)
	EmParalelo(nb, func(g int) {
		s := g * keyframe
		e := min(s+keyframe, len(c.Data))
		enc := v4.NewRCEncoder()
		EncodeSegment(v4.NewModelsSeekAlta(useBin), enc, c.Data[s:e], nil, 0, e-s, step, false, 0)
		blocos[g] = enc.Finish()
	})
	hdr := byte(v4.AltaBit)
	if useBin {
		hdr |= 0x80
	}
	var out bytes.Buffer
	out.WriteByte(hdr)
	var tmp [binary.MaxVarintLen64]byte
	for _, blk := range blocos {
		out.Write(tmp[:binary.PutUvarint(tmp[:], uint64(len(blk)))])
		out.Write(blk)
	}
	return out.Bytes()
}

// EncodeChannelV4SeekAlta: o menor entre o v4 seek de sempre e o v4 seek com
// ordem alta — nunca sai maior que EncodeChannelV4Seek. Empate → o de sempre.
// v4.MustDecodeChannelSeek e v4.MustDecodeGOPSeek leem os dois. Não produz índice por
// GOP (EncodeChannelV4SeekComIndice segue sem o modo).
func EncodeChannelV4SeekAlta(c Channel, keyframe int) []byte {
	best := EncodeChannelV4Seek(c, keyframe)
	if c.Period != 0 {
		return best
	}
	for _, useBin := range [2]bool{false, true} {
		if cand := EncodeChannelV4SeekAltaCfg(c, keyframe, useBin); len(cand) < len(best) {
			best = cand
		}
	}
	return best
}
