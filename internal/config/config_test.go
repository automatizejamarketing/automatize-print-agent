package config

import (
	"os"
	"slices"
	"testing"
)

func TestGravarELer(t *testing.T) {
	pasta := t.TempDir()
	if c, err := Ler(pasta); err != nil || c.Token != "" {
		t.Fatalf("sem arquivo devia vir vazia: %+v %v", c, err)
	}
	for _, token := range []string{"um", "dois"} {
		if err := Gravar(pasta, Config{Token: token, Rede: []string{"192.168.0.50:9100"}}); err != nil {
			t.Fatal(err)
		}
		if c, err := Ler(pasta); err != nil || c.Token != token || !slices.Equal(c.Rede, []string{"192.168.0.50:9100"}) {
			t.Fatalf("lido errado: %+v %v", c, err)
		}
	}
	if arquivos, _ := os.ReadDir(pasta); len(arquivos) != 1 {
		t.Fatalf("sobrou rascunho: %v", arquivos)
	}
}

// O programa em segundo plano lê a cada segundo, enquanto a janela grava.
func TestGravarEnquantoOutroLe(t *testing.T) {
	pasta := t.TempDir()
	if err := Gravar(pasta, Config{Token: "um"}); err != nil {
		t.Fatal(err)
	}
	parar, fim := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(fim)
		for {
			select {
			case <-parar:
				return
			default:
				Ler(pasta)
			}
		}
	}()
	for range 50 {
		if err := Gravar(pasta, Config{Token: "dois"}); err != nil {
			t.Error(err)
			break
		}
	}
	close(parar)
	<-fim
}
