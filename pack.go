package tube

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"

	tubeverify "github.com/andradeandrey/tube-verify"
	"github.com/andradeandrey/tube-verify/v4"
)

// Opcoes do empacotamento. O zero é o padrão de sempre.
type Opcoes struct {
	// Keyframe é o tamanho do GOP em amostras (0 ⇒ 600). GOP menor: consulta
	// e leitura por faixa tocam menos bytes; GOP maior: stream menor.
	Keyframe int
	// Alta tenta os modos de ordem alta e fica com o menor. Só paga em sinal
	// muito liso (efemérides, trajetória calculada).
	Alta bool
	// Limiares declarados: a decisão "original ≤ θ" sai EXATA na
	// reconstrução, por um remendo lateral (<nome>.lim) que custa poucos bits
	// (medido: menos de 1% com um limiar). Ordem e repetidos não importam.
	Limiares []float64
}

// Pacote é o que se entrega: stream, índice e manifest, mais o relatório da
// conferência que o próprio Pack roda antes de devolver.
type Pacote struct {
	Manifest     tubeverify.Manifest
	ManifestJSON []byte
	Stream       []byte
	Index        []byte
	// Lacunas: máscara (nome.lac) quando a série tem NaN; nil sem lacuna.
	Lacunas []byte
	// Remendo: nome.lim quando há limiares declarados; nil sem limiar.
	Remendo []byte
	// Trocas: amostras corrigidas pelo remendo, somadas nos limiares.
	Trocas    int
	Relatorio tubeverify.Relatorio
}

// SeparaLacunas tira os NaN da série: devolve as amostras válidas em
// sequência e a máscara codificada (v4.EncodeLacunas). Sem NaN, mascara == nil
// e validas é a própria série. Inf é recusado: não é lacuna, é dado inválido.
func SeparaLacunas(data []float64) (validas []float64, mascara []byte, err error) {
	tem := false
	for i, v := range data {
		if math.IsInf(v, 0) {
			return nil, nil, fmt.Errorf("amostra %d é %v: o codec só garante bound para valores finitos (lacuna é NaN)", i, v)
		}
		if math.IsNaN(v) {
			tem = true
		}
	}
	if !tem {
		return data, nil, nil
	}
	valida := make([]bool, len(data))
	validas = make([]float64, 0, len(data))
	for i, v := range data {
		if !math.IsNaN(v) {
			valida[i] = true
			validas = append(validas, v)
		}
	}
	if len(validas) == 0 {
		return nil, nil, errors.New("série só de lacunas: nada a comprimir")
	}
	return validas, v4.EncodeLacunas(valida), nil
}

// Pack comprime data com |orig − rec| ≤ bound em TODA amostra, conferido pela
// letra, e devolve o pacote já verificado pelo mesmo código que o auditor usa.
// nome vira o prefixo dos arquivos no manifest (nome.v4s, nome.idx).
func Pack(nome string, data []float64, bound float64, op Opcoes) (*Pacote, error) {
	if len(data) == 0 {
		return nil, errors.New("série vazia")
	}
	if !(bound > 0) || math.IsInf(bound, 0) {
		return nil, fmt.Errorf("bound=%g: precisa ser finito e maior que zero", bound)
	}
	// NaN é lacuna: vai na máscara, fora do stream; o bound vale nas válidas.
	validas, lac, err := SeparaLacunas(data)
	if err != nil {
		return nil, err
	}
	kf := op.Keyframe
	if kf <= 0 {
		kf = 600
	}
	enc, ix, boundDec, ok := EncodeChannelV4SeekComIndiceGarantido(
		Channel{Name: nome, Bound: bound, Data: validas}, kf, op.Alta)
	if !ok {
		return nil, fmt.Errorf("float64 não comporta ε=±%g neste dado (valor ÷ ε alto demais)", bound)
	}
	idx := ix.Encode()
	m := tubeverify.Manifest{
		Name: nome, N: len(data), Bound: boundDec, Keyframe: kf,
		Stream: nome + ".v4s", Index: nome + ".idx",
		StreamSHA: tubeverify.SHA256Hex(enc), IndexSHA: tubeverify.SHA256Hex(idx),
	}
	if lac != nil {
		m.NValidas, m.Lacunas, m.LacunasSHA = len(validas), nome+".lac", tubeverify.SHA256Hex(lac)
	}
	var rem []byte
	trocas := 0
	if len(op.Limiares) > 0 {
		th := v4.OrdenaLimiares(op.Limiares)
		if err := v4.ValidaLimiares(th); err != nil {
			return nil, err
		}
		// a mesma reconstrução que o receptor vai ter
		rec, err := v4.DecodeChannelSeek(enc, len(validas), kf, boundDec, 0)
		if err != nil {
			return nil, fmt.Errorf("o stream recém-codificado não decodifica: %w", err)
		}
		tr := v4.RemendoLimiares(validas, rec, th)
		for _, x := range tr {
			for _, t := range x {
				if t {
					trocas++
				}
			}
		}
		rem = v4.EncodeLimiares(len(validas), th, tr)
		m.Limiares, m.Remendo, m.RemendoSHA = th, nome+".lim", tubeverify.SHA256Hex(rem)
	}
	// A promessa é sempre o bound PEDIDO, pela letra: o codificador conferiu
	// toda amostra sem folga. Bound (o do decodificador) só difere dela quando
	// foi preciso encolhê-lo por arredondamento de float.
	m.BoundPrometido = bound
	mj, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	p := &Pacote{Manifest: m, ManifestJSON: mj, Stream: enc, Index: idx, Lacunas: lac, Remendo: rem, Trocas: trocas}
	// O serviço não emite o que o auditor recusaria: mesma verificação, com
	// os originais, antes de devolver.
	p.Relatorio = tubeverify.VerifyLim(m, enc, idx, lac, rem, data)
	if !p.Relatorio.OK {
		return nil, fmt.Errorf("pacote recusado pela própria conferência: %+v", p.Relatorio.Provas)
	}
	return p, nil
}
