# Fase 0: bancada

Objetivo: antes de escrever o agente, provar com impressoras reais que os bytes gerados na
nuvem saem certos. Responder, para cada impressora:

- qual variante de acentos saiu certa;
- se a régua coube em uma linha (largura do papel);
- se o corte e o QR Code funcionaram;
- se o envio direto pelo spooler do Windows e pela rede (porta 9100) funciona.

## O que tem aqui

- `bench/receitas.mjs`: documentos em [ReceiptLine](https://github.com/receiptline/receiptline)
  (folha de calibração e comandas de caixa, cozinha e bar de um pedido fictício) e a conversão
  para bytes. É o mesmo caminho que a nuvem vai usar.
- `bench/gerar.mjs`: grava em `bench/saida/` os `.bin` (bytes para a impressora), as prévias
  `.svg` e um `.hex` para conferir os acentos.
- `cmd/imprimir`: ferramenta de linha de comando que manda um `.bin` para a impressora.
- CI: monta o `imprimir.exe` e, num Windows do GitHub, instala uma impressora falsa que grava
  num arquivo e confere que os bytes chegam idênticos.

## Preparar

1. Baixe os artefatos `imprimir-exe` e `bench-saida` da última execução do CI (aba Actions).
   Ou gere localmente: `cd bench && npm ci && npm run gerar`.
2. No PC com Windows 10 ou 11, instale a impressora com o driver do fabricante e imprima a página
   de teste do Windows.
3. Se a impressora estiver na rede, fixe o IP dela (no roteador ou na própria impressora).

## Rodar

```bat
imprimir.exe -lista
imprimir.exe -impressora "NOME EXATO DA LISTA" calibracao-80mm.bin
imprimir.exe -tcp 192.168.0.50:9100 calibracao-80mm.bin
```

Use `calibracao-58mm.bin` em impressora de 58 mm. Depois imprima as comandas com a variante
que acertou (hoje as comandas saem na variante 1; se outra acertar, troque em `gerar.mjs`):

```bat
imprimir.exe -impressora "NOME" comanda-caixa-80mm.bin comanda-cozinha-80mm.bin comanda-bar-80mm.bin
```

Se nada sair pelo driver do fabricante, instale a mesma impressora uma segunda vez com o driver
"Generic / Text Only" na mesma porta USB e repita.

## Resultados

| Impressora | Conexão | Papel | Variante certa | Régua coube | Corte | QR | Observações |
|---|---|---|---|---|---|---|---|
| Epson TM-T20X | | | | | | | |
| Elgin i9 | | | | | | | |
| Bematech MP-4200 TH | | | | | | | |
| Impressora do piloto | | | | | | | |

Variantes: 1 = escpos/cp860, 2 = escpos/cp858, 3 = escpos/multilingual, 4 = generic/cp860.

## Fora desta fase

Modo imagem (texto impresso como figura, para impressora que erra acentos em todas as
variantes): só se nenhuma variante acertar em alguma impressora da bancada.
