//go:build windows

package envio

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Precisa das impressoras falsas do CI: IMPRESSORA imprime, PAUSADA nunca imprime.
func impressoraDoCI(t *testing.T, variavel string) string {
	t.Helper()
	nome := os.Getenv(variavel)
	if nome == "" {
		t.Skip("sem " + variavel)
	}
	return nome
}

func TestVariasSeguidasSaemTodas(t *testing.T) {
	nome := impressoraDoCI(t, "IMPRESSORA")
	for i := range 20 {
		if err := Imprimir(nome, fmt.Sprintf("teste %d", i), []byte("comanda\n")); err != nil {
			t.Fatalf("comanda %d: %v", i, err)
		}
	}
}

func TestImpressoraParadaFalhaETiraDaFila(t *testing.T) {
	nome := impressoraDoCI(t, "PAUSADA")
	if err := Imprimir(nome, "teste", []byte("comanda\n")); !errors.Is(err, errSemPapel) {
		t.Fatalf("devia avisar que não saiu: %v", err)
	}
	fila, err := exec.Command("powershell", "-NoProfile", "-Command", "@(Get-PrintJob -PrinterName '"+nome+"').Count").Output()
	if err != nil || strings.TrimSpace(string(fila)) != "0" {
		t.Fatalf("a comanda velha ficou na fila: %q %v", fila, err)
	}
}

func TestErroDoSpoolerNaoContaComoImpressa(t *testing.T) {
	if _, saiu := situacao(windows.InvalidHandle, 1); saiu {
		t.Fatal("sem resposta do spooler não dá para dizer que saiu")
	}
}
