package tube

import (
	"bytes"
	"encoding/hex"
	"math"
	"math/rand"
	"reflect"
	"testing"

	tubeverify "github.com/andradeandrey/tube-verify"
	"github.com/andradeandrey/tube-verify/v4"
	"github.com/andradeandrey/tube-verify/vectors"
)

// O codificador tem de produzir os streams congelados no repositório aberto,
// byte a byte: é o que amarra os dois repositórios.
func TestVetores(t *testing.T) {
	for _, vc := range vectors.Load() {
		c := Channel{Name: vc.Name, Bound: vc.Bound, Data: vc.Data}
		confere := func(nome string, got []byte, want string) {
			t.Helper()
			if hex.EncodeToString(got) != want {
				t.Fatalf("%s/%s: stream difere do vetor congelado", vc.Name, nome)
			}
		}
		confere("v4", EncodeChannelV4(c), vc.V4)
		confere("v4seek", EncodeChannelV4Seek(c, vc.Keyframe), vc.V4Seek)
		confere("v4alta", EncodeChannelV4Alta(c), vc.V4Alta)
		confere("v4seekalta", EncodeChannelV4SeekAlta(c, vc.Keyframe), vc.V4SeekAlta)
		enc, b, ok := EncodeChannelV4AltaGarantido(c)
		if !ok || b != vc.V4GarBound {
			t.Fatalf("%s/v4gar: ok=%v bound=%v, esperava %v", vc.Name, ok, b, vc.V4GarBound)
		}
		confere("v4gar", enc, vc.V4Gar)
	}
}

func series() map[string][]float64 {
	r := rand.New(rand.NewSource(3))
	s := map[string][]float64{}
	walk := make([]float64, 5000)
	for i := 1; i < len(walk); i++ {
		walk[i] = walk[i-1] + r.NormFloat64()*0.3
	}
	s["passeio"] = walk
	seno := make([]float64, 4000)
	for i := range seno {
		seno[i] = 230 + 5*math.Sin(float64(i)/40) + r.NormFloat64()*0.02
	}
	s["rede"] = seno
	degraus := make([]float64, 3000)
	for i := range degraus {
		degraus[i] = float64(i/400) * 12.5
	}
	s["degraus"] = degraus
	grade := make([]float64, 2000) // meio passo exato em valor alto: o caso que passa do bound sem conferência
	for i := range grade {
		grade[i] = 1e7 + float64(r.Intn(40))*0.0005
	}
	s["grade"] = grade
	s["uma"] = []float64{42}
	s["constante"] = make([]float64, 1500)
	return s
}

// Pack → o verificador aberto aceita, o decodificador ESTRITO lê cada byte, o
// bound vale pela letra, e a leitura por faixa bate com a reconstrução.
func TestPack(t *testing.T) {
	for nome, data := range series() {
		for _, bound := range []float64{0.001, 0.05, 1} {
			for _, op := range []Opcoes{{}, {Keyframe: 64}, {Keyframe: 250, Alta: true}} {
				p, err := Pack(nome, data, bound, op)
				if err != nil {
					t.Fatalf("%s ε=%g %+v: %v", nome, bound, op, err)
				}
				rel := tubeverify.Verify(p.Manifest, p.Stream, p.Index, data)
				if !rel.OK || len(rel.Provas) != 3 {
					t.Fatalf("%s ε=%g: verificador recusou: %+v", nome, bound, rel.Provas)
				}
				for _, pv := range rel.Provas {
					if pv.Estado != tubeverify.Passou {
						t.Fatalf("%s ε=%g: prova %q = %s", nome, bound, pv.Nome, pv.Estado)
					}
				}
				rec, err := tubeverify.Recon(p.Manifest, p.Stream)
				if err != nil {
					t.Fatal(err)
				}
				for i, v := range data {
					if !(math.Abs(v-rec[i]) <= bound) {
						t.Fatalf("%s ε=%g: amostra %d fora do bound pela letra", nome, bound, i)
					}
				}
				if len(data) > 700 {
					f, err := tubeverify.ReconFaixa(p.Manifest, p.Stream, 333, 701)
					if err != nil || len(f) != 701-333 {
						t.Fatalf("%s: faixa: %v (%d)", nome, err, len(f))
					}
					for i, v := range f {
						if math.Float64bits(v) != math.Float64bits(rec[333+i]) {
							t.Fatalf("%s: faixa difere da reconstrução na amostra %d", nome, 333+i)
						}
					}
				}
				// manifest sobrevive à ida e volta por JSON
				m2, err := tubeverify.ParseManifest(p.ManifestJSON)
				if err != nil || !reflect.DeepEqual(m2, p.Manifest) {
					t.Fatalf("%s: manifest não relê igual: %v", nome, err)
				}
			}
		}
	}
}

// Adulterar qualquer peça do pacote tem de derrubar alguma prova.
func TestPackAdulterado(t *testing.T) {
	data := series()["rede"]
	p, err := Pack("rede", data, 0.05, Opcoes{Keyframe: 100})
	if err != nil {
		t.Fatal(err)
	}
	falha := func(nome string, m tubeverify.Manifest, s, ix []byte, orig []float64) {
		t.Helper()
		if tubeverify.Verify(m, s, ix, orig).OK {
			t.Fatalf("%s: verificador aceitou", nome)
		}
	}
	s2 := append([]byte(nil), p.Stream...)
	s2[len(s2)/2] ^= 1
	falha("stream com um bit trocado", p.Manifest, s2, p.Index, nil)

	// índice adulterado COM manifest re-hasheado: só a prova 2 pega
	ix, _ := v4.DecodeIndex(p.Index)
	ix.Kmax[3] += 50
	i2 := ix.Encode()
	m2 := p.Manifest
	m2.IndexSHA = tubeverify.SHA256Hex(i2)
	falha("índice adulterado e re-hasheado", m2, p.Stream, i2, nil)
	if bytes.Equal(i2, p.Index) {
		t.Fatal("o teste não adulterou o índice")
	}

	// originais que não são os do pacote
	outro := append([]float64(nil), data...)
	outro[1234] += 0.2
	falha("original diferente", p.Manifest, p.Stream, p.Index, outro)
	falha("original com outro tamanho", p.Manifest, p.Stream, p.Index, data[:len(data)-1])

	// bound do manifest afrouxado para parecer melhor: a reconstrução muda
	m3 := p.Manifest
	m3.Bound = p.Manifest.Bound / 2
	falha("bound trocado no manifest", m3, p.Stream, p.Index, data)
}

func TestPackRecusa(t *testing.T) {
	for nome, c := range map[string]struct {
		d []float64
		b float64
	}{
		"vazia":        {nil, 1},
		"bound zero":   {[]float64{1, 2}, 0},
		"bound NaN":    {[]float64{1, 2}, math.NaN()},
		"só lacunas":   {[]float64{math.NaN(), math.NaN()}, 1}, // NaN isolado agora é lacuna (lacuna_test.go)
		"Inf no dado":  {[]float64{1, math.Inf(-1)}, 1},
		"razão demais": {[]float64{1e18, 1e18 + 4096}, 1e-9},
	} {
		if _, err := Pack("x", c.d, c.b, Opcoes{}); err == nil {
			t.Fatalf("%s: aceito", nome)
		}
	}
}
