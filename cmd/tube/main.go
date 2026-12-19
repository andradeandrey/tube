// tube — empacota uma série com erro limitado e conferido.
//
//	tube pack <csv[.gz]> <bound> <prefixo> [--keyframe 600] [--col N] [--alta] [--limiar θ1,θ2,…]
//
// Gera <prefixo>.v4s, <prefixo>.idx e <prefixo>.manifest.json, mais
// <prefixo>.lac se a coluna tiver lacunas (escreva NaN no CSV: linha sem número
// é pulada como cabeçalho, não vira lacuna) e <prefixo>.lim com --limiar: a
// decisão "valor ≤ θ" sai exata, não só dentro do ε. Para conferir,
// reconstruir e consultar use o tube-verify, que é aberto.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/andradeandrey/tube"
	tubeverify "github.com/andradeandrey/tube-verify"
)

func main() {
	if len(os.Args) < 5 || os.Args[1] != "pack" {
		fmt.Fprintln(os.Stderr, "uso: tube pack <csv[.gz]> <bound> <prefixo> [--keyframe 600] [--col N] [--alta] [--limiar θ1,θ2,…]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("pack", flag.ExitOnError)
	kf := fs.Int("keyframe", 600, "amostras por GOP")
	col := fs.Int("col", -1, "coluna do CSV (-1: a primeira com números)")
	alta := fs.Bool("alta", false, "tenta modos de ordem alta")
	limiar := fs.String("limiar", "", "limiares exatos, separados por vírgula (decisão \"valor ≤ θ\")")
	fs.Parse(os.Args[5:])
	var lims []float64
	if *limiar != "" {
		for _, c := range strings.Split(*limiar, ",") {
			v, err := strconv.ParseFloat(strings.TrimSpace(c), 64)
			if err != nil {
				fmt.Fprintln(os.Stderr, "limiar inválido:", c)
				os.Exit(2)
			}
			lims = append(lims, v)
		}
	}
	path, prefixo := os.Args[2], os.Args[4]
	bound, err := strconv.ParseFloat(os.Args[3], 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bound inválido:", os.Args[3])
		os.Exit(2)
	}
	data, err := tubeverify.LoadColumn(path, *col)
	if err != nil || len(data) == 0 {
		fmt.Fprintln(os.Stderr, "erro lendo", path, ":", err)
		os.Exit(1)
	}
	dir, nome := filepath.Split(prefixo)
	p, err := tube.Pack(nome, data, bound, tube.Opcoes{Keyframe: *kf, Alta: *alta, Limiares: lims})
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
	arqs := map[string][]byte{
		p.Manifest.Stream: p.Stream, p.Manifest.Index: p.Index, nome + ".manifest.json": p.ManifestJSON,
	}
	if p.Lacunas != nil {
		arqs[p.Manifest.Lacunas] = p.Lacunas
	}
	if p.Remendo != nil {
		arqs[p.Manifest.Remendo] = p.Remendo
	}
	for nome, b := range arqs {
		if err := os.WriteFile(filepath.Join(dir, nome), b, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "erro escrevendo:", err)
			os.Exit(1)
		}
	}
	cru := 8 * len(data)
	tam := len(p.Stream) + len(p.Index) + len(p.Lacunas) + len(p.Remendo)
	fmt.Printf("%s: %d amostras, ε=±%g conferido em toda amostra válida\n", nome, len(data), bound)
	if p.Lacunas != nil {
		fmt.Printf("  %d válidas, %d lacunas (NaN), máscara %d B\n", p.Manifest.NValidas, len(data)-p.Manifest.NValidas, len(p.Lacunas))
	}
	if p.Remendo != nil {
		fmt.Printf("  limiares exatos %v: %d amostras corrigidas, remendo %d B\n", p.Manifest.Limiares, p.Trocas, len(p.Remendo))
	}
	fmt.Printf("  stream %d B + índice %d B + máscara %d B + remendo %d B = %d B (%.1f× menor que float64 cru)\n",
		len(p.Stream), len(p.Index), len(p.Lacunas), len(p.Remendo), tam, float64(cru)/float64(tam))
	fmt.Printf("  erro máximo medido %.6g\n", p.Relatorio.MaxErro)
}
