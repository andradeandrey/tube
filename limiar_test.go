package tube

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand"
	"strings"
	"testing"

	tubeverify "github.com/andradeandrey/tube-verify"
	"github.com/andradeandrey/tube-verify/v4"
)

// série que passeia em volta dos limiares, na grade de 0,01 (como dado real)
func serieLimiar(n int, seed int64, lacunas bool) []float64 {
	rng := rand.New(rand.NewSource(seed))
	x := make([]float64, n)
	v := 0.0
	for i := range x {
		v += rng.NormFloat64() * 0.08
		v *= 0.999
		x[i] = math.Round(v*100) / 100
		if lacunas && (i%97 < 3 || (i > 500 && i < 540)) {
			x[i] = math.NaN()
		}
	}
	return x
}

func TestPackLimiares(t *testing.T) {
	for _, lac := range []bool{false, true} {
		x := serieLimiar(3000, 5, lac)
		th := []float64{0.3, -0.25, 0} // fora de ordem de propósito
		p, err := Pack("lim", x, 0.1, Opcoes{Keyframe: 200, Limiares: th})
		if err != nil {
			t.Fatal(err)
		}
		if p.Trocas == 0 {
			t.Fatalf("lacunas=%v: nenhuma troca: o teste não exercita o remendo", lac)
		}
		m := p.Manifest
		if len(m.Limiares) != 3 || m.Limiares[0] != -0.25 || m.Limiares[2] != 0.3 {
			t.Fatalf("limiares no manifest: %v", m.Limiares)
		}
		rec, err := tubeverify.ReconLim(m, p.Stream, p.Lacunas, p.Remendo)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range m.Limiares {
			ind, err := tubeverify.Indicador(m, p.Stream, p.Lacunas, p.Remendo, h)
			if err != nil {
				t.Fatal(err)
			}
			for i := range x {
				if ind[i] != (!math.IsNaN(x[i]) && x[i] <= h) {
					t.Fatalf("lacunas=%v θ=%g amostra %d: indicador errado", lac, h, i)
				}
				if !math.IsNaN(x[i]) && math.Abs(rec[i]-x[i]) > 0.1 {
					t.Fatalf("bound violado na amostra %d", i)
				}
			}
		}
		// faixa = recorte da reconstrução inteira, cruzando GOP e lacuna
		for _, f := range [][2]int{{0, 3000}, {150, 260}, {480, 560}, {2999, 3000}} {
			r, err := tubeverify.ReconFaixaLim(m, p.Stream, p.Lacunas, p.Remendo, f[0], f[1])
			if err != nil {
				t.Fatal(err)
			}
			for i, v := range r {
				if math.Float64bits(v) != math.Float64bits(rec[f[0]+i]) {
					t.Fatalf("faixa %v difere na amostra %d", f, f[0]+i)
				}
			}
		}
		// limiar não declarado: recusa, não chuta
		if _, err := tubeverify.Indicador(m, p.Stream, p.Lacunas, p.Remendo, 0.1); err == nil {
			t.Fatal("indicador de limiar não declarado aceito")
		}
		// funções sem remendo recusam pacote com limiares
		if _, err := tubeverify.ReconLac(m, p.Stream, p.Lacunas); err == nil {
			t.Fatal("ReconLac aceitou pacote com limiares sem o remendo")
		}
	}
}

func TestPackLimiarAdulterado(t *testing.T) {
	x := serieLimiar(2000, 9, false)
	p, err := Pack("lim", x, 0.1, Opcoes{Keyframe: 200, Limiares: []float64{-0.2, 0.2}})
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest
	ultima := func(r tubeverify.Relatorio) tubeverify.Prova { return r.Provas[len(r.Provas)-1] }

	// sem os originais: estrutura passa, exatidão não conferida
	r := tubeverify.VerifyLim(m, p.Stream, p.Index, nil, p.Remendo, nil)
	if !r.OK || ultima(r).Nome != "limiares exatos" || ultima(r).Estado != tubeverify.NaoConferido {
		t.Fatalf("sem originais: %+v", r.Provas)
	}
	// sem o remendo: falha
	if r := tubeverify.VerifyLim(m, p.Stream, p.Index, nil, nil, x); r.OK {
		t.Fatal("aprovado sem o remendo")
	}
	// atacante tira uma correção e refaz o SHA no manifest: só os originais pegam
	th, tr, err := v4.DecodeLimiares(p.Remendo, m.N)
	if err != nil {
		t.Fatal(err)
	}
	k, i := -1, -1
	for kk := range tr {
		for ii, t := range tr[kk] {
			if t && k < 0 {
				k, i = kk, ii
			}
		}
	}
	if k < 0 {
		t.Fatal("sem trocas para adulterar")
	}
	tr[k][i] = false
	ruim := v4.EncodeLimiares(m.N, th, tr)
	m2 := m
	m2.RemendoSHA = tubeverify.SHA256Hex(ruim)
	if r := tubeverify.VerifyLim(m2, p.Stream, p.Index, nil, ruim, nil); !r.OK {
		t.Fatalf("remendo adulterado com SHA refeito deveria passar a estrutura: %+v", r.Provas)
	}
	r = tubeverify.VerifyLim(m2, p.Stream, p.Index, nil, ruim, x)
	if r.OK || ultima(r).Estado != tubeverify.Falhou || !strings.Contains(ultima(r).Detalhe, "lado trocado") {
		t.Fatalf("remendo adulterado aprovado com os originais: %+v", r.Provas)
	}
	// manifest declara outro limiar: falha
	m3 := m
	m3.Limiares = []float64{-0.2, 0.25}
	if r := tubeverify.VerifyLim(m3, p.Stream, p.Index, nil, p.Remendo, nil); r.OK {
		t.Fatal("limiar do manifest trocado aprovado")
	}
}

// Sem limiar o pacote é o de antes: sem remendo, sem campo novo no manifest.
func TestPackSemLimiarInalterado(t *testing.T) {
	x := serieLimiar(1500, 3, false)
	a, err := Pack("s", x, 0.1, Opcoes{Keyframe: 200})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Pack("s", x, 0.1, Opcoes{Keyframe: 200, Limiares: []float64{0}})
	if err != nil {
		t.Fatal(err)
	}
	if a.Remendo != nil || bytes.Contains(a.ManifestJSON, []byte("limiar")) || bytes.Contains(a.ManifestJSON, []byte("remendo")) {
		t.Fatalf("pacote sem limiar mudou: %s", a.ManifestJSON)
	}
	if !bytes.Equal(a.Stream, b.Stream) || !bytes.Equal(a.Index, b.Index) {
		t.Fatal("declarar limiar mudou o stream ou o índice (o remendo deveria ser só lateral)")
	}
	var mm map[string]any
	if err := json.Unmarshal(b.ManifestJSON, &mm); err != nil || mm["remendo"] != "s.lim" {
		t.Fatalf("manifest com limiar: %s", b.ManifestJSON)
	}
}

func TestPackLimiarRecusa(t *testing.T) {
	x := serieLimiar(100, 1, false)
	for _, th := range [][]float64{{math.NaN()}, {math.Inf(-1)}} {
		if _, err := Pack("r", x, 0.1, Opcoes{Limiares: th}); err == nil {
			t.Errorf("limiar %v aceito", th)
		}
	}
}
