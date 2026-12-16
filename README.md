# Automatize Print Agent

Agente para Windows que imprime as comandas dos pedidos da loja própria da
[Automatize](https://www.automatizemarketing.com) em impressoras térmicas.

A nuvem monta a comanda e já gera os bytes da impressora (ESC/POS). O agente só
busca esses bytes, grava na impressora (instalada no Windows ou pela rede, porta
9100) e confirma. Não há layout nem regra de negócio aqui.

## Estado

Fase 0, bancada: testar impressoras reais antes de escrever o agente. Veja
[docs/fase-0.md](docs/fase-0.md).

## Licença

MIT. Veja [LICENSE](LICENSE).
