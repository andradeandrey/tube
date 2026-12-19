# Como o codificador funciona

[English](how-it-works.md)

O formato, isto é, como ler um stream, está em
[tube-verify/v4](https://github.com/andradeandrey/tube-verify/tree/main/v4). O
formato garante `|original − reconstrução| ≤ ε` para qualquer escolha do
codificador. Este repositório decide só o **tamanho**.

## O caminho de uma amostra

1. **Quantização em malha fechada.** O passo é `2ε`. O codificador prediz a
   amostra a partir da reconstrução anterior (a mesma que o decodificador terá)
   e guarda o resíduo inteiro `k = round((valor − predição) / passo)`.
2. **Preditor por trecho.** A série é cortada em trechos. Para cada trecho o
   codificador simula os modos de predição e fica com o de menor custo
   estimado: último valor, reta ajustada (`FitLine`), sazonal com um atraso
   (`BestLag`), e os de ordem alta quando pedidos.
3. **Entropia.** Os resíduos vão para um range coder com modelos adaptativos.
   Há dois sabores (alfabeto e binário); o codificador gera os dois e fica com
   o menor.
4. **Conferência.** As funções `…Garantido` e o `Pack` decodificam o resultado
   e comparam com o original. Se alguma amostra passa do ε por arredondamento,
   o codificador refaz com um ε interno um pouco menor.

## Arquivos

| arquivo | o que tem |
|---|---|
| `segmento.go` | custo, simulação e escolha do preditor por trecho; canal inteiro (`EncodeChannelV4`) |
| `seek.go` | stream em blocos independentes (GOPs), escolha do sabor de entropia, ordem alta |
| `garantia.go` | conferência do bound pela letra e o ε interno |
| `pack.go` | `Pack`: lacunas, limiares, índice, manifest e a conferência final |
| `paralelo.go` | laço paralelo por bloco |
| `cmd/tube` | a linha de comando |

## Funções de canal

| função | stream |
|---|---|
| `EncodeChannelV4` | canal inteiro, sem blocos |
| `EncodeChannelV4Seek` | blocos de `keyframe` amostras, cada um decodificável sozinho |
| `EncodeChannelV4Alta` | canal inteiro, o menor entre com e sem ordem alta |
| `EncodeChannelV4SeekAlta` | blocos, com ordem alta |
| `…Garantido` | as mesmas, com o bound conferido; devolvem também o ε que vai ao decodificador |

`Channel.Period` diferente de zero marca canal circular (ângulo): a distância é
medida no círculo.

## Determinismo

O codec usa só soma, multiplicação, divisão e arredondamento em `float64`, sem
funções transcendentais. Os vetores de `tube-verify/vectors` foram conferidos
byte a byte em arm64, amd64, WebAssembly, ARM de 32 bits com ponto flutuante
por software e RISC-V rv32imac, com o compilador Go e com TinyGo. Os alvos de
32 bits rodaram em emulador.

## O que não está aqui

- Assinatura e recibo: o pacote sai sem assinatura. O tube-verify confere
  recibos Ed25519 e inclusão em árvore de Merkle quando eles existem.
- Vários canais por pacote.
- Um caminho de codificação sem alocação, para microcontrolador.
