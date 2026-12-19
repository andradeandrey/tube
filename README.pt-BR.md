# tube

Codificador do formato TUBE v4: comprime séries temporais com **erro máximo por
amostra (±ε) conferido antes de entregar**. O pacote que sai daqui é conferido
por qualquer pessoa com o [tube-verify](https://github.com/andradeandrey/tube-verify),
sem confiar em quem comprimiu.

[English](README.md)

    tube pack exemplo/temperatura.csv 0.1 saida/temperatura --limiar 25

    temperatura: 2880 amostras, ε=±0.1 conferido em toda amostra válida
      2850 válidas, 30 lacunas (NaN), máscara 12 B
      limiares exatos [25]: 21 amostras corrigidas, remendo 45 B
      stream 521 B + índice 12 B + máscara 12 B + remendo 45 B = 590 B (39.1× menor que float64 cru)
      erro máximo medido 0.1

O sinal do exemplo é sintético e liso. A razão de compressão depende do sinal e
do ε; meça no seu dado.

## O que ele garante

- **Bound pela letra.** `Pack` só devolve o pacote depois de decodificá-lo e
  conferir `|original − reconstrução| ≤ ε` em toda amostra válida.
- **Lacuna não vira dado.** NaN no original vai para uma máscara sem perda
  (`.lac`). A reconstrução devolve NaN ali, nunca um valor interpolado.
- **Limiar exato, se declarado.** Com `--limiar θ`, a decisão "valor ≤ θ" dá o
  mesmo resultado no original e na reconstrução, em toda amostra.
- **Mesmos bytes em qualquer plataforma.** O stream é função da entrada. Os
  testes exigem identidade byte a byte com os vetores congelados do tube-verify.

O que ele **não** garante está em [Limites](#limites).

## Instalar

Binários para Linux, macOS e Windows estão na
[página de releases](https://github.com/andradeandrey/tube/releases), com
`SHA256SUMS`. Para conferir o download:

    shasum -a 256 -c SHA256SUMS --ignore-missing

Ou compile (Go 1.23 ou mais novo):

    go install github.com/andradeandrey/tube/cmd/tube@latest

## Usar

    tube pack <csv[.gz]> <bound> <prefixo> [--keyframe N] [--col N] [--alta] [--limiar θ1,θ2,…]

| opção | o que faz |
|---|---|
| `<bound>` | o ε: erro máximo aceito por amostra, na unidade do dado |
| `--keyframe N` | amostras por bloco (GOP), padrão 600. Bloco menor: consulta toca menos bytes. Bloco maior: stream menor |
| `--col N` | coluna do CSV. Sem a opção, usa a primeira coluna com números |
| `--alta` | tenta preditores de ordem alta. Só compensa em sinal muito liso (efeméride, trajetória calculada) |
| `--limiar θ1,θ2` | limiares em que a decisão "valor ≤ θ" tem de sair exata |

No CSV, escreva `NaN` onde falta amostra. Linha sem número é pulada como
cabeçalho e não vira lacuna.

Sai um pacote:

| arquivo | o que é |
|---|---|
| `<nome>.v4s` | stream, em blocos decodificáveis isoladamente |
| `<nome>.idx` | índice: mínimo e máximo da reconstrução por bloco |
| `<nome>.manifest.json` | n, ε, tamanho do bloco e SHA-256 de cada peça |
| `<nome>.lac` | só com lacunas: onde elas estavam |
| `<nome>.lim` | só com limiares: o remendo que deixa a decisão exata |

Para conferir, reconstruir e consultar:

    tube-verify verify   saida/temperatura.manifest.json exemplo/temperatura.csv
    tube-verify recon    saida/temperatura.manifest.json volta.csv
    tube-verify consulta saida/temperatura.manifest.json --acima 27.5
    tube-verify limiar   saida/temperatura.manifest.json --theta 25

### Como biblioteca

```go
p, err := tube.Pack("temperatura", dados, 0.1, tube.Opcoes{Keyframe: 600, Limiares: []float64{25}})
// p.Stream, p.Index, p.ManifestJSON, p.Lacunas, p.Remendo
```

As funções de canal (`EncodeChannelV4`, `EncodeChannelV4Seek`,
`EncodeChannelV4AltaGarantido` e as outras) estão documentadas em
[docs/como-funciona.pt-BR.md](docs/como-funciona.pt-BR.md).

## Por que o codificador é aberto

Este repositório foi privado até dezembro de 2026. Abrimos por dois motivos.

1. **Quem vende medição como prova não pode pedir confiança no codificador.**
   O verificador já era aberto e basta para conferir um pacote. Mas ele confere
   o que chegou, não o que deixou de chegar. Para saber o que o codificador
   decide registrar, é preciso ler o codificador.
2. **O segredo não existia.** O decodificador aberto define o formato e os
   vetores congelados funcionam como especificação executável. Num teste nosso,
   um agente de IA com acesso só ao repositório público do verificador
   reescreveu este codificador em cerca de dez minutos: 55 de 55 vetores
   idênticos e 109 de 125 casos idênticos em séries novas, todos válidos. Foi
   uma execução só, com isolamento por instrução. Bastou para decidir.

## Limites

- **Um canal por pacote**, formato v4.
- **Sem os originais, ε é afirmação de quem comprimiu.** A prova do bound exige
  os originais na mão de quem confere.
- **O pacote prova o que foi entregue, não o que foi omitido.** A máscara de
  lacunas declara onde não há dado, mas nada aqui impede um produtor de cortar
  o começo ou o fim de uma série antes de empacotar.
- **Memória em microcontrolador.** O código compila e passa nos vetores em
  alvos de 32 bits com ponto flutuante por software (ARMv5, ARMv6, ARMv7 e
  RISC-V rv32imac, em emulador). `EncodeChannelV4Seek` não cabe em 64 KB de
  RAM: ele roda dois codificadores de entropia ao mesmo tempo e aloca a cada
  bloco. Não foi testado em hardware físico.
- **As funções sem `Garantido` no nome não conferem o bound.** Em valores muito
  altos (por volta de 10⁷ com ε de 10⁻³), o arredondamento de ponto flutuante
  pode passar do ε por uma fração ínfima. `Pack` e as funções `…Garantido`
  conferem e corrigem.
- **Sem medição de velocidade publicada** para outras máquinas além da nossa.

## Desenvolvimento

    go test ./...
    ./build.sh v0.2.0        # binários de release em dist/

Os binários de release são compilados com `-trimpath`, sem CGO e sem
identificador de build, para que a mesma versão do Go produza os mesmos bytes.
Veja [docs/release.pt-BR.md](docs/release.pt-BR.md).

## Licença

Apache-2.0. Veja `LICENSE`.
