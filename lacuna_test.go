package tube

import (
	"bytes"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"

	tubeverify "github.com/andradeandrey/tube-verify"
	"github.com/andradeandrey/tube-verify/v4"
)

// série de teste com lacunas: passeio + seno, NaN em rajadas
func serieComLacunas(n int, seed int64) []float64 {
	r := rand.New(rand.NewSource(seed))
	x := make([]float64, n)
	v := 0.0
	for i := range x {
		v += r.NormFloat64() * 0.3
		x[i] = 10 + v + 2*math.Sin(float64(i)/40)
	}
	for i := 0; i < n; {
		i += 1 + r.Intn(30)
		for g := r.Intn(6); g > 0 && i < n; g-- {
			x[i] = math.NaN()
			i++
		}
	}
	return x
}

func provaDe(rel tubeverify.Relatorio, nome string) tubeverify.Prova {
	for _, p := range rel.Provas {
		if p.Nome == nome {
			return p
		}
	}
	return tubeverify.Prova{}
}

func TestPackComLacunas(t *testing.T) {
	data := serieComLacunas(5000, 1)
	p, err := Pack("lac", data, 0.05, Opcoes{Keyframe: 200})
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest
	if !m.TemLacunas() || p.Lacunas == nil || m.N != len(data) || m.NValidas >= m.N {
		t.Fatalf("manifest sem lacunas: %+v", m)
	}
	// relê pelo JSON, como o auditor faria
	m2, err := tubeverify.ParseManifest(p.ManifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	if rel := tubeverify.VerifyLac(m2, p.Stream, p.Index, p.Lacunas, data); !rel.OK {
		t.Fatalf("pacote íntegro reprovado: %+v", rel.Provas)
	}

	// reconstrução: NaN exatamente nas lacunas, bound nas válidas
	rec, err := tubeverify.ReconLac(m2, p.Stream, p.Lacunas)
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		if math.IsNaN(data[i]) != math.IsNaN(rec[i]) {
			t.Fatalf("amostra %d: lacuna não voltou no lugar", i)
		}
		if !math.IsNaN(data[i]) && math.Abs(data[i]-rec[i]) > 0.05 {
			t.Fatalf("amostra %d fora do bound", i)
		}
	}
	// faixa em coordenadas originais, cruzando lacunas e GOPs
	for _, f := range [][2]int{{0, 1}, {0, 5000}, {137, 1203}, {4990, 5000}, {199, 201}} {
		got, err := tubeverify.ReconFaixaLac(m2, p.Stream, p.Lacunas, f[0], f[1])
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range got {
			w := rec[f[0]+k]
			if !(v == w || (math.IsNaN(v) && math.IsNaN(w))) {
				t.Fatalf("faixa %v: posição %d difere", f, f[0]+k)
			}
		}
	}
	// consulta devolve posições originais, nunca lacuna
	res, err := tubeverify.ConsultaLac(m2, p.Stream, p.Index, p.Lacunas, 12, math.Inf(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range res.Definite {
		if math.IsNaN(data[i]) || !(data[i] > 12) {
			t.Fatalf("consulta: posição %d (%v) não é > 12", i, data[i])
		}
	}
	for i, v := range data {
		if !math.IsNaN(v) && v > 12+0.1 && !slices.Contains(res.Definite, i) {
			t.Fatalf("consulta: posição %d (%v) devia estar garantida", i, v)
		}
	}

	// sem a máscara: o verificador recusa, não adivinha
	if rel := tubeverify.Verify(m2, p.Stream, p.Index, data); rel.OK {
		t.Fatal("pacote com lacunas aprovado sem a máscara")
	}
	if _, err := tubeverify.Recon(m2, p.Stream); err == nil {
		t.Fatal("reconstrução sem a máscara aceita")
	}
}

// Os vetores adulterados da tarefa: originais que mostram uma lacuna que o
// pacote apagou (valor inventado) e um valor que o pacote jogou fora (lacuna
// inventada) — os dois têm de reprovar; e máscara trocada com SHA trocado.
func TestPackLacunaAdulterada(t *testing.T) {
	data := serieComLacunas(3000, 2)
	p, err := Pack("lac", data, 0.05, Opcoes{Keyframe: 100})
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest
	iLac, iVal := -1, -1
	for i, v := range data {
		if math.IsNaN(v) && iLac < 0 && i > 10 {
			iLac = i
		}
		if !math.IsNaN(v) && iVal < 0 && i > 10 {
			iVal = i
		}
	}

	// o original TEM valor onde o pacote diz lacuna: amostra jogada fora
	o1 := slices.Clone(data)
	o1[iLac] = 10
	rel := tubeverify.VerifyLac(m, p.Stream, p.Index, p.Lacunas, o1)
	if pv := provaDe(rel, "bound cumprido"); rel.OK || !strings.Contains(pv.Detalhe, "jogada fora") {
		t.Fatalf("lacuna sobre valor real aprovada: %+v", rel.Provas)
	}
	// o original é LACUNA onde o pacote tem valor: amostra inventada
	o2 := slices.Clone(data)
	o2[iVal] = math.NaN()
	rel = tubeverify.VerifyLac(m, p.Stream, p.Index, p.Lacunas, o2)
	if pv := provaDe(rel, "bound cumprido"); rel.OK || !strings.Contains(pv.Detalhe, "inventada") {
		t.Fatalf("valor sobre lacuna aprovado: %+v", rel.Provas)
	}

	// máscara trocada (mesmo número de válidas: lacuna movida uma posição) e
	// SHA do manifest atualizado junto: passa na integridade, cai no bound
	valida, _, err := v4.DecodeLacunas(p.Lacunas, m.N)
	if err != nil {
		t.Fatal(err)
	}
	k := iLac
	for valida[k+1] == false {
		k++
	}
	valida[k], valida[k+1] = true, false // lacuna anda uma casa
	lac2 := v4.EncodeLacunas(valida)
	m2 := m
	m2.LacunasSHA = tubeverify.SHA256Hex(lac2)
	if rel := tubeverify.VerifyLac(m2, p.Stream, p.Index, lac2, data); rel.OK {
		t.Fatal("máscara com lacuna deslocada aprovada")
	}
	// máscara trocada sem atualizar o SHA: integridade
	if rel := tubeverify.VerifyLac(m, p.Stream, p.Index, lac2, data); rel.OK || provaDe(rel, "integridade").Estado != tubeverify.Falhou {
		t.Fatal("máscara trocada passou na integridade")
	}
	// máscara com outra contagem de válidas, SHA atualizado: prova "lacunas"
	valida[k+1] = true
	lac3 := v4.EncodeLacunas(valida)
	m3 := m
	m3.LacunasSHA = tubeverify.SHA256Hex(lac3)
	if rel := tubeverify.VerifyLac(m3, p.Stream, p.Index, lac3, nil); rel.OK || provaDe(rel, "lacunas").Estado != tubeverify.Falhou {
		t.Fatal("máscara com contagem errada aprovada")
	}
}

// Série sem lacuna: o pacote é byte a byte o de antes (sem máscara, manifest
// sem os campos novos).
func TestPackSemLacunaInalterado(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	data := make([]float64, 4000)
	for i := range data {
		data[i] = math.Sin(float64(i)/30) + 0.01*r.NormFloat64()
	}
	p, err := Pack("x", data, 0.01, Opcoes{Keyframe: 300})
	if err != nil {
		t.Fatal(err)
	}
	if p.Lacunas != nil || p.Manifest.TemLacunas() || bytes.Contains(p.ManifestJSON, []byte("lacunas")) {
		t.Fatal("série sem lacuna ganhou máscara")
	}
	enc, _, _, ok := EncodeChannelV4SeekComIndiceGarantido(Channel{Name: "x", Bound: 0.01, Data: data}, 300, false)
	if !ok || !bytes.Equal(enc, p.Stream) {
		t.Fatal("stream sem lacuna mudou")
	}
}

func TestPackLacunaBordas(t *testing.T) {
	nan := math.NaN()
	if _, err := Pack("x", []float64{nan, nan, nan}, 0.1, Opcoes{}); err == nil {
		t.Error("série só de lacunas aceita")
	}
	if _, err := Pack("x", []float64{1, math.Inf(1), 2}, 0.1, Opcoes{}); err == nil {
		t.Error("Inf aceito")
	}
	for _, d := range [][]float64{
		{nan, 1, 2, 3}, {1, 2, 3, nan}, {nan, 1, nan, 2, nan}, {5},
		{nan, nan, 7, nan, nan},
	} {
		p, err := Pack("x", d, 0.1, Opcoes{Keyframe: 2})
		if err != nil {
			t.Fatalf("%v: %v", d, err)
		}
		rec, err := tubeverify.ReconLac(p.Manifest, p.Stream, p.Lacunas)
		if err != nil {
			t.Fatal(err)
		}
		for i := range d {
			if math.IsNaN(d[i]) != math.IsNaN(rec[i]) || (!math.IsNaN(d[i]) && math.Abs(d[i]-rec[i]) > 0.1) {
				t.Fatalf("%v → %v", d, rec)
			}
		}
	}
}
