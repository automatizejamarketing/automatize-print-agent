// automatize-impressora liga a impressora da loja à fila de pedidos da Automatize.
//
// Aberto com dois cliques, pede o código de /loja/impressora, se instala na pasta do usuário,
// passa a abrir com o Windows e fica imprimindo sem janela. As opções são para o suporte:
//
//	automatize-impressora -codigo ABCD-2345       liga sem perguntar nada
//	automatize-impressora -rede 192.168.0.50:9100 acrescenta uma impressora de rede sem driver
//	automatize-impressora -desinstalar            para de imprimir e sai do início do Windows
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/automatizejamarketing/automatize-print-agent/internal/agente"
	"github.com/automatizejamarketing/automatize-print-agent/internal/config"
	"github.com/automatizejamarketing/automatize-print-agent/internal/envio"
)

// versao é preenchida no build (-ldflags "-X main.versao=...").
var versao = "dev"

const (
	servidorPadrao = "https://www.automatizemarketing.com"
	maxLog         = 1 << 20
)

func main() {
	segundoPlano := flag.Bool("segundo-plano", false, "imprime sem janela (é como o Windows abre o programa)")
	codigo := flag.String("codigo", "", "código da tela da impressora, para ligar sem perguntar")
	servidor := flag.String("servidor", "", "endereço da loja, só para testes")
	rede := flag.String("rede", "", "acrescenta uma impressora de rede, como 192.168.0.50:9100")
	desinstalar := flag.Bool("desinstalar", false, "para de imprimir e sai do início do Windows")
	flag.Parse()

	pasta, err := config.Pasta()
	if err != nil {
		os.Exit(1)
	}
	registro := abrirLog(pasta)
	switch {
	case *segundoPlano:
		err = imprimir(pasta, registro)
	case *desinstalar:
		err = sair(pasta)
	case *rede != "":
		err = acrescentarRede(pasta, *rede)
	case *codigo != "":
		err = ligar(pasta, *servidor, *codigo)
	default:
		conversar(pasta, *servidor)
	}
	if err != nil {
		registro.Print(err)
		os.Exit(1)
	}
}

func abrirLog(pasta string) *log.Logger {
	os.MkdirAll(pasta, 0o700)
	caminho := filepath.Join(pasta, "log.txt")
	if info, err := os.Stat(caminho); err == nil && info.Size() > maxLog {
		os.Rename(caminho, filepath.Join(pasta, "log-anterior.txt"))
	}
	arquivo, err := os.OpenFile(caminho, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return log.New(io.Discard, "", 0)
	}
	return log.New(arquivo, "", log.LstdFlags)
}

// conversar é a janela que a pessoa vê ao abrir o programa.
func conversar(pasta, servidor string) {
	entrada, saida, err := abrirJanela()
	if err != nil {
		return
	}
	leitor := bufio.NewReader(entrada)
	perguntar := func(texto string) (string, bool) {
		fmt.Fprint(saida, texto)
		linha, err := leitor.ReadString('\n')
		return strings.TrimSpace(linha), err == nil
	}

	fmt.Fprintf(saida, "Automatize - impressora da loja (versão %s)\n\n", versao)
	atual, _ := config.Ler(pasta)
	pergunta := "Digite o código que aparece em Loja > Impressora: "
	if atual.Token != "" {
		pergunta = "Este computador já está ligado a uma loja.\nPara trocar de loja, digite o código novo. Para só atualizar o programa, aperte Enter: "
	}
	for {
		codigo, ok := perguntar(pergunta)
		if !ok {
			return
		}
		if codigo == "" && atual.Token == "" {
			continue
		}
		if err := ligar(pasta, servidor, codigo); err != nil {
			fmt.Fprintf(saida, "\nNão deu certo: %v\n\n", err)
			continue
		}
		break
	}

	nomes, _ := envio.Impressoras()
	if len(envio.Fisicas(nomes)) == 0 {
		fmt.Fprint(saida, "\nNenhuma impressora instalada neste Windows.\n")
		for {
			endereco, ok := perguntar("Se ela for de rede, digite o IP dela. Se for USB, instale o driver e aperte Enter: ")
			if !ok || endereco == "" {
				break
			}
			if err := acrescentarRede(pasta, endereco); err != nil {
				fmt.Fprintf(saida, "\nNão deu certo: %v\n\n", err)
				continue
			}
			break
		}
	}
	perguntar("\nPronto. O programa fica ligado e abre junto com o Windows.\nVolte para a tela da loja, escolha a impressora e toque em Imprimir teste.\n\nAperte Enter para fechar.")
}

// ligar instala o programa e troca o código pelo token. Sem código, só atualiza o programa.
func ligar(pasta, servidor, codigo string) error {
	c, err := config.Ler(pasta)
	if err != nil {
		c = config.Config{} // arquivo estragado: começa de novo com o código
	}
	if servidor == "" {
		servidor = servidorPadrao
	}
	if servidor, err = agente.Servidor(servidor); err != nil {
		return err
	}
	// Antes do código: ele vale uma vez só, e não pode se perder numa cópia que falhou.
	programa, err := copiarPrograma(pasta)
	if err != nil {
		return fmt.Errorf("instalar o programa: %w", err)
	}
	if codigo != "" {
		nome, _ := os.Hostname()
		if nome == "" {
			nome = "Computador da loja"
		}
		ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelar()
		if c.Token, err = agente.Parear(ctx, servidor, codigo, nome); err != nil {
			return err
		}
		c.Servidor = servidor
	}
	c.Instancia = rand.Text()
	if err := config.Gravar(pasta, c); err != nil {
		return err
	}
	if err := abrirComWindows(programa); err != nil {
		return fmt.Errorf("abrir junto com o Windows: %w", err)
	}
	return abrirEmSegundoPlano(programa)
}

func acrescentarRede(pasta, endereco string) error {
	endereco, err := envio.EnderecoRede(endereco)
	if err != nil {
		return err
	}
	c, err := config.Ler(pasta)
	if err != nil {
		return err
	}
	if !slices.Contains(c.Rede, endereco) {
		c.Rede = append(c.Rede, endereco)
	}
	return config.Gravar(pasta, c)
}

func sair(pasta string) error {
	if err := abrirComWindows(""); err != nil {
		return err
	}
	return config.Gravar(pasta, config.Config{Instancia: rand.Text()})
}

// imprimir é o programa de verdade: roda até ser trocado por outra instalação.
func imprimir(pasta string, registro *log.Logger) error {
	soltar, err := unicoNoComputador()
	if err != nil {
		return err
	}
	defer soltar()
	inicial, err := config.Ler(pasta)
	if err != nil {
		return err
	}
	registro.Printf("ligado, versão %s", versao)

	var c config.Config
	a := &agente.Agente{
		Versao: versao,
		Impressoras: func() []string {
			nomes, err := envio.Impressoras()
			if err != nil {
				registro.Printf("listar impressoras: %v", err)
			}
			nomes = envio.Fisicas(nomes)
			for _, endereco := range c.Rede {
				nomes = append(nomes, envio.Rede(endereco))
			}
			return nomes
		},
		Imprimir: envio.Imprimir,
		Log:      registro,
	}
	falhas := 0
	ultimoErro := ""
	for {
		// Relê a cada volta: é assim que uma instalação nova ou a desinstalação chega aqui.
		if c, err = config.Ler(pasta); err == nil && c.Instancia != inicial.Instancia {
			registro.Print("trocado por outra instalação")
			return nil
		}
		if err == nil && c.Token == "" {
			return errors.New("este computador ainda não foi ligado a uma loja")
		}
		var espera time.Duration
		if err == nil {
			espera, err = a.Volta(context.Background(), c.Servidor, c.Token)
		}
		if err == nil {
			if falhas > 0 {
				registro.Print("conexão com a loja voltou")
			}
			falhas, ultimoErro = 0, ""
			dormir(espera, pasta, inicial.Instancia)
			continue
		}
		// A mesma falha repetida entra uma vez no log.
		if falhas++; err.Error() != ultimoErro {
			ultimoErro = err.Error()
			registro.Print(err)
		}
		// Internet que volta tem de voltar a imprimir logo: no máximo 15 s entre tentativas.
		dormir(max(espera, min(time.Duration(falhas)*3*time.Second, 15*time.Second)), pasta, inicial.Instancia)
	}
}

// dormir acorda antes se houver outra instalação: ela está esperando este programa sair.
func dormir(espera time.Duration, pasta, instancia string) {
	for fim := time.Now().Add(espera); time.Now().Before(fim); {
		time.Sleep(min(time.Until(fim), time.Second))
		if c, err := config.Ler(pasta); err == nil && c.Instancia != instancia {
			return
		}
	}
}
