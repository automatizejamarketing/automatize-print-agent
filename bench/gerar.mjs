// Gera em bench/saida/ os arquivos da bancada: bytes (.bin) para mandar à impressora,
// prévia (.svg) e dump hexadecimal (.hex) para conferir os acentos.
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  LARGURAS,
  PEDIDO,
  VARIANTES,
  bytes,
  documentoCaixa,
  documentoProducao,
  documentoVariante,
  folhaCalibracao,
  svg,
} from "./receitas.mjs";

const saida = join(dirname(fileURLToPath(import.meta.url)), "saida");
mkdirSync(saida, { recursive: true });

const hex = (buf) => buf.toString("hex").match(/.{1,2}/g).join(" ");

function gravar(nome, buffer, previa) {
  writeFileSync(join(saida, `${nome}.bin`), buffer);
  writeFileSync(join(saida, `${nome}.hex`), `${hex(buffer)}\n`);
  if (previa) writeFileSync(join(saida, `${nome}.svg`), previa);
  console.log(`${nome}.bin  ${buffer.length} bytes`);
}

for (const [papel, colunas] of Object.entries(LARGURAS)) {
  gravar(`calibracao-${papel}`, folhaCalibracao(colunas));
  VARIANTES.forEach((v, i) => {
    const doc = documentoVariante(i + 1, v, colunas);
    gravar(
      `variante-${i + 1}-${v.command}-${v.encoding}-${papel}`,
      bytes(doc, { cpl: colunas, ...v }),
      svg(doc, colunas, v.encoding),
    );
  });

  // Comandas no perfil mais provável (variante 1). Trocar depois da calibração.
  const perfil = { cpl: colunas, ...VARIANTES[0] };
  const caixa = documentoCaixa(PEDIDO);
  gravar(`comanda-caixa-${papel}`, bytes(caixa, perfil), svg(caixa, colunas, perfil.encoding));
  for (const setor of ["cozinha", "bar"]) {
    const doc = documentoProducao(PEDIDO, setor);
    if (doc) gravar(`comanda-${setor}-${papel}`, bytes(doc, perfil), svg(doc, colunas, perfil.encoding));
  }
}
