import assert from "node:assert/strict";
import { test } from "node:test";
import {
  PEDIDO,
  VARIANTES,
  bytes,
  documentoCaixa,
  documentoProducao,
  escapar,
  folhaCalibracao,
  regua,
} from "./receitas.mjs";

const ESC_AT = Buffer.from([0x1b, 0x40]); // inicializa a impressora
const CORTE = Buffer.from([0x1d, 0x56]); // GS V
const tabela = (n) => Buffer.from([0x1b, 0x74, n]); // ESC t n

function ocorrencias(buffer, trecho) {
  let total = 0;
  for (let i = buffer.indexOf(trecho); i !== -1; i = buffer.indexOf(trecho, i + 1)) total++;
  return total;
}

test("cp860 seleciona a tabela 3 e grava ç, ã, õ nos códigos do português", () => {
  const b = bytes("ação ÇÃÕ õ", { cpl: 48, command: "escpos", encoding: "cp860" });
  assert.ok(b.includes(tabela(3)));
  assert.ok(b.includes(Buffer.from([0x61, 0x87, 0x84, 0x6f]))); // a ç ã o
  assert.ok(b.includes(Buffer.from([0x80, 0x8e, 0x99]))); // Ç Ã Õ
  assert.ok(b.includes(Buffer.from([0x94]))); // õ
});

test("cp858 seleciona a tabela 19 e usa outros códigos para ã", () => {
  const b = bytes("ã", { cpl: 48, command: "escpos", encoding: "cp858" });
  assert.ok(b.includes(tabela(19)));
  assert.ok(b.includes(Buffer.from([0xc6])));
});

test("a folha de calibração tem todas as variantes e corta só no fim", () => {
  for (const colunas of [48, 32]) {
    const folha = folhaCalibracao(colunas);
    assert.equal(ocorrencias(folha, ESC_AT), VARIANTES.length);
    assert.equal(ocorrencias(folha, CORTE), 1);
    assert.ok(folha.lastIndexOf(CORTE) > folha.lastIndexOf(ESC_AT));
  }
});

test("a régua tem exatamente a largura pedida", () => {
  assert.equal(regua(48).length, 48);
  assert.equal(regua(32).length, 32);
  assert.equal(regua(32).slice(-3), "3..");
  assert.equal(regua(48).slice(-9), "4....+...");
});

test("a comanda de produção não leva preço e separa por setor", () => {
  const cozinha = documentoProducao(PEDIDO, "cozinha");
  const bar = documentoProducao(PEDIDO, "bar");
  assert.ok(!cozinha.includes("R$"));
  assert.ok(cozinha.includes("X-Burguer"));
  assert.ok(!cozinha.includes("Chope"));
  assert.ok(bar.includes("Chope"));
  assert.equal(documentoProducao({ ...PEDIDO, itens: [] }, "bar"), null);
});

test("o caixa soma itens e entrega", () => {
  // 2 x 32,00 + 18,90 + 2 x 14,50 + 7,00 de entrega = 118,90
  assert.ok(documentoCaixa(PEDIDO).includes("^R$ 118,90"));
});

test("texto do pedido não vira comando da ReceiptLine", () => {
  assert.equal(escapar('Sem "molho" | extra {x}'), 'Sem \\"molho\\" \\| extra \\{x\\}');
  assert.equal(escapar("---"), "\\---");
  assert.equal(escapar("==="), "\\===");
});
