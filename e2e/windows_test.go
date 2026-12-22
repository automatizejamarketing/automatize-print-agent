//go:build windows

// Package e2e roda o programa de verdade num Windows com uma impressora falsa. Só no CI:
// precisa de PROGRAMA (o .exe) e IMPRESSORA/SAIDA (a impressora falsa e o arquivo em que grava).
package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

type pedido struct {
	Versao      string   `json:"version"`
	Impressoras []string `json:"printers"`
	Resultados  []struct {
		ID   string `json:"id"`
		OK   bool   `json:"ok"`
		Erro string `json:"error"`
	} `json:"results"`
}

func TestProgramaInteiro(t *testing.T) {
	programa, impressora, saida := os.Getenv("PROGRAMA"), os.Getenv("IMPRESSORA"), os.Getenv("SAIDA")
	if programa == "" {
		t.Skip("sem PROGRAMA")
	}
	dados := append([]byte{0x1b, 0x40, 0x87, 0x84, 0x00, 0xff}, bytes.Repeat([]byte("comanda\n"), 200)...)

	var trava sync.Mutex
	var voltas []pedido
	var tokens []string // o token de cada volta, na mesma ordem
	entregue := false
	pareados := 0
	loja := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trava.Lock()
		defer trava.Unlock()
		switch r.URL.Path {
		case "/api/impressora/parear":
			var p map[string]string
			json.NewDecoder(r.Body).Decode(&p)
			if p["code"] != "ABCD-2345" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			pareados++
			json.NewEncoder(w).Encode(map[string]string{"token": fmt.Sprintf("token-%d", pareados)})
		case "/api/impressora/ciclo":
			tokens = append(tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			var p pedido
			json.NewDecoder(r.Body).Decode(&p)
			voltas = append(voltas, p)
			jobs := []map[string]string{}
			if !entregue {
				entregue = true
				jobs = append(jobs, map[string]string{"id": "comanda-1", "data": base64.StdEncoding.EncodeToString(dados)})
			}
			json.NewEncoder(w).Encode(map[string]any{"printer": impressora, "jobs": jobs, "waitSeconds": 1})
		}
	}))
	defer loja.Close()
	total := func() int { trava.Lock(); defer trava.Unlock(); return len(voltas) }

	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	pasta := filepath.Join(local, "Automatize")
	defer func() {
		b, _ := os.ReadFile(filepath.Join(pasta, "log.txt"))
		t.Logf("log do programa:\n%s", b)
	}()

	if err := exec.Command(programa, "-servidor", loja.URL, "-codigo", "ERRADO").Run(); err == nil {
		t.Fatal("código errado devia falhar")
	}
	if err := exec.Command(programa, "-servidor", loja.URL, "-codigo", "ABCD-2345").Run(); err != nil {
		t.Fatalf("ligar: %v", err)
	}
	// Mesmo se o teste falhar, o programa em segundo plano tem de sair.
	defer exec.Command(programa, "-desinstalar").Run()

	ate(t, "a confirmação da comanda", func() bool {
		trava.Lock()
		defer trava.Unlock()
		for _, v := range voltas {
			for _, r := range v.Resultados {
				if r.ID == "comanda-1" && !r.OK {
					t.Fatalf("a comanda falhou: %s", r.Erro)
				}
				if r.ID == "comanda-1" {
					return true
				}
			}
		}
		return false
	})
	if impresso, err := os.ReadFile(saida); err != nil || !bytes.Equal(impresso, dados) {
		t.Fatalf("papel diferente: %d bytes, esperava %d (%v)", len(impresso), len(dados), err)
	}
	trava.Lock()
	primeira := voltas[0]
	trava.Unlock()
	if !slices.Contains(primeira.Impressoras, impressora) || slices.Contains(primeira.Impressoras, "Microsoft Print to PDF") {
		t.Fatalf("lista de impressoras errada: %q", primeira.Impressoras)
	}
	if primeira.Versao == "" || primeira.Versao == "dev" {
		t.Fatalf("versão errada: %q", primeira.Versao)
	}
	if got := inicioDoWindows(t); !strings.Contains(got, pasta) || !strings.HasSuffix(got, "-segundo-plano") {
		t.Fatalf("não abre com o Windows: %q", got)
	}

	// Versão nova com o código errado, duas vezes: a antiga continua imprimindo.
	b, err := os.ReadFile(programa)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		nova := filepath.Join(t.TempDir(), "nova.exe")
		// Bytes sobrando no fim não mudam o programa, só o arquivo.
		if err := os.WriteFile(nova, append(slices.Clone(b), bytes.Repeat([]byte{0}, i+1)...), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command(nova, "-servidor", loja.URL, "-codigo", "ERRADO").Run(); err == nil {
			t.Fatal("código errado devia falhar")
		}
		antes := total()
		ate(t, "a instalação antiga seguir depois do código errado", func() bool { return total() > antes+2 })
	}

	// Agora com o código certo: a nova assume e a antiga nunca mais fala com a loja.
	if err := exec.Command(programa, "-servidor", loja.URL, "-codigo", "ABCD-2345").Run(); err != nil {
		t.Fatalf("instalar por cima: %v", err)
	}
	com := func(token string) int {
		trava.Lock()
		defer trava.Unlock()
		return len(slices.DeleteFunc(slices.Clone(tokens), func(t string) bool { return t != token }))
	}
	ate(t, "as voltas da nova instalação", func() bool { return com("token-2") > 4 })
	trava.Lock()
	troca := slices.Index(tokens, "token-2")
	if slices.ContainsFunc(tokens[troca:], func(t string) bool { return t != "token-2" }) {
		t.Errorf("as duas instalações rodaram juntas: %q", tokens)
	}
	if slices.ContainsFunc(tokens[:troca], func(t string) bool { return t != "token-1" }) {
		t.Errorf("token errado antes da troca: %q", tokens)
	}
	trava.Unlock()

	if err := exec.Command(programa, "-desinstalar").Run(); err != nil {
		t.Fatalf("desinstalar: %v", err)
	}
	if got := inicioDoWindows(t); got != "" {
		t.Fatalf("continua no início do Windows: %q", got)
	}
	time.Sleep(4 * time.Second)
	parado := total()
	time.Sleep(4 * time.Second)
	if total() != parado {
		t.Fatal("continua ligado depois de desinstalar")
	}
}

func inicioDoWindows(t *testing.T) string {
	t.Helper()
	chave, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer chave.Close()
	valor, _, _ := chave.GetStringValue("AutomatizeImpressora")
	return valor
}

func ate(t *testing.T, oque string, pronto func() bool) {
	t.Helper()
	for range 180 {
		if pronto() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("esperei 45 s por: %s", oque)
}
