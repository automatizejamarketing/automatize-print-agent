// Documentos de teste em ReceiptLine (https://github.com/receiptline/receiptline).
// A nuvem da Automatize vai gerar documentos assim e converter em bytes por impressora.
import receiptline from "receiptline";

// Variantes da folha de calibração. O dono imprime a folha e diz qual número saiu certo.
export const VARIANTES = [
  { command: "escpos", encoding: "cp860" },
  { command: "escpos", encoding: "cp858" },
  { command: "escpos", encoding: "multilingual" },
  { command: "generic", encoding: "cp860" },
];

// 48 colunas = papel de 80 mm (576 pontos); 32 colunas = papel de 58 mm (384 pontos).
export const LARGURAS = { "80mm": 48, "58mm": 32 };

export function regua(colunas) {
  let linha = "";
  for (let i = 1; i <= colunas; i++) {
    if (i % 10 === 0) linha += String((i / 10) % 10);
    else if (i % 5 === 0) linha += "+";
    else linha += ".";
  }
  return linha;
}

export function documentoVariante(numero, variante, colunas) {
  return [
    `^^^${numero}`,
    `${variante.command} / ${variante.encoding} / ${colunas} colunas`,
    "-",
    "ação pão coração lição",
    "ÇÃÕÁÉÍÓÚÂÊÔÀ",
    "çãõáéíóúâêôà",
    "R$ 1.234,56   nº 12   1ª via",
    "-",
    regua(colunas),
    "A régua deve caber em uma linha.",
    "",
    `{code:AUTOMATIZE-TESTE-${numero}; option:qrcode,4,m}`,
    "-",
  ].join("\n");
}

// Pedido fictício, só para a bancada.
export const PEDIDO = {
  numero: 57,
  canal: "Cardápio",
  tipo: "Entrega",
  hora: "20:41",
  cliente: "Maria Exemplo",
  endereco: "Rua Exemplo, 123, Centro",
  pagamento: "Pix (pago)",
  itens: [
    { qtd: 2, nome: "X-Burguer", precoCentavos: 3200, obs: "sem cebola" },
    { qtd: 1, nome: "Batata frita média", precoCentavos: 1890 },
    { qtd: 2, nome: "Chope pilsen 500 ml", precoCentavos: 1450, setor: "bar" },
  ],
  taxaEntregaCentavos: 700,
};

const reais = (centavos) =>
  `R$ ${(centavos / 100).toFixed(2).replace(".", ",").replace(/\B(?=(\d{3})+(?!\d))/g, ".")}`;

// Escapa os caracteres especiais da ReceiptLine em texto vindo do pedido. Quebras de linha
// viram espaço (uma quebra começaria outra linha da comanda) e espaços nas pontas somem
// (espaço junto do `|` muda o alinhamento).
export function escapar(texto) {
  return String(texto)
    .replace(/\s+/g, " ")
    .trim()
    .replace(/[\\|{}~_"`^]/g, (c) => `\\${c}`)
    .replace(/^([-=])/, "\\$1");
}

export function documentoProducao(pedido, setor) {
  const itens = pedido.itens.filter((i) => (i.setor ?? "cozinha") === setor);
  if (itens.length === 0) return null;
  const linhas = [
    `^^^#${pedido.numero}`,
    `^^${escapar(setor.toUpperCase())}`,
    `${escapar(pedido.canal)} / ${escapar(pedido.tipo)} / ${pedido.hora}`,
    "-",
  ];
  for (const item of itens) {
    linhas.push(`|^^${item.qtd}x ${escapar(item.nome)}`);
    // `~` é espaço que não muda o alinhamento (espaço depois do `|` alinharia à direita).
    if (item.obs) linhas.push(`|~~~"> ${escapar(item.obs)}"`);
  }
  linhas.push("-");
  return linhas.join("\n");
}

export function documentoCaixa(pedido) {
  const subtotal = pedido.itens.reduce((s, i) => s + i.qtd * i.precoCentavos, 0);
  const total = subtotal + pedido.taxaEntregaCentavos;
  const linhas = [
    `^^^#${pedido.numero}`,
    `${escapar(pedido.canal)} / ${escapar(pedido.tipo)} / ${pedido.hora}`,
    "-",
    // Coluna de valor com largura fixa: sem isso as duas colunas dividem o papel ao meio e,
    // em 58 mm, o nome do item quebra cedo e o valor pode partir no meio.
    "{w:*,12}",
    ...pedido.itens.map((i) => `|${i.qtd}x ${escapar(i.nome)} | ${reais(i.qtd * i.precoCentavos)}|`),
    "-",
    `|Subtotal | ${reais(subtotal)}|`,
    `|Entrega | ${reais(pedido.taxaEntregaCentavos)}|`,
    // Altura dupla, largura normal: em largura dupla o total não cabe em 58 mm.
    `|^^TOTAL | ^^${reais(total)}|`,
    "{w:auto}",
    "-",
    `|Pagamento: ${escapar(pedido.pagamento)}`,
    `|Cliente: ${escapar(pedido.cliente)}`,
    `|${escapar(pedido.endereco)}`,
    "-",
    "Documento sem valor fiscal",
  ];
  return linhas.join("\n");
}

export function bytes(documento, impressora) {
  return Buffer.from(receiptline.transform(documento, impressora), "binary");
}

export function svg(documento, colunas, encoding) {
  return receiptline.transform(documento, { cpl: colunas, encoding });
}

// Uma folha só com todas as variantes: cada uma reinicia a impressora (ESC @) e só a última corta.
export function folhaCalibracao(colunas) {
  return Buffer.concat(
    VARIANTES.map((v, i) =>
      bytes(documentoVariante(i + 1, v, colunas), {
        cpl: colunas,
        ...v,
        cutting: i === VARIANTES.length - 1,
      }),
    ),
  );
}
