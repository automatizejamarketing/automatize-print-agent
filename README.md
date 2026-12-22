# Automatize Print Agent

Agente para Windows que imprime as comandas dos pedidos da loja própria da
[Automatize](https://www.automatizemarketing.com) em impressoras térmicas.

A nuvem monta a comanda e já gera os bytes da impressora (ESC/POS). O agente só
busca esses bytes, grava na impressora (instalada no Windows ou pela rede, porta
9100) e confirma. Não há layout nem regra de negócio aqui.

## Instalar na loja

Precisa de Windows 10 ou 11 e da impressora já instalada, imprimindo a página de teste do Windows.

1. Na loja, abra **Impressora** e toque em **Gerar código**.
2. Baixe `automatize-impressora.exe` em
   [Releases](https://github.com/automatizejamarketing/automatize-print-agent/releases) e abra.
   O Windows avisa que não conhece o programa, porque ele ainda não tem assinatura digital:
   **Mais informações > Executar assim mesmo**.
3. Digite o código.
4. Volte para a tela da loja, escolha a impressora e toque em **Imprimir teste**.

Ele se copia para `%LOCALAPPDATA%\Automatize`, abre junto com o Windows e imprime sem janela.
Não precisa de administrador. Para atualizar, abra a versão nova e aperte Enter.

Impressora de rede sem driver no Windows: o programa pergunta o IP quando não acha nenhuma
instalada. Com outra já instalada, use `automatize-impressora.exe -rede 192.168.0.50`.

## Quando algo não sai

- A tela da loja mostra se o computador está ligado e se a comanda saiu.
- O motivo fica em `%LOCALAPPDATA%\Automatize\log.txt`, sem dado de cliente.
- O programa espera 15 s o papel sair. Se a impressora estiver desligada, tira a comanda da fila do
  Windows e avisa a loja, em vez de imprimir pedido velho quando ela voltar.
- Para tirar do computador: `automatize-impressora.exe -desinstalar`.

## Estado

Fase 1. O CI roda o programa inteiro num Windows com uma impressora falsa. **Falta testar em
impressora de verdade**: veja a bancada em [docs/fase-0.md](docs/fase-0.md).

## Licença

MIT. Veja [LICENSE](LICENSE).
