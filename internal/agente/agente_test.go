package agente

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type loja struct {
	*httptest.Server
	recebidos []volta
	respostas []func(http.ResponseWriter)
}

func novaLoja(t *testing.T, respostas ...func(http.ResponseWriter)) *loja {
	t.Helper()
	l := &loja{respostas: respostas}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/impressora/ciclo" || r.Header.Get("Authorization") != "Bearer token-da-loja" {
			t.Errorf("chamada errada: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		var v volta
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			t.Error(err)
		}
		l.recebidos = append(l.recebidos, v)
		resposta := l.respostas[0]
		l.respostas = l.respostas[1:]
		resposta(w)
	}))
	t.Cleanup(l.Close)
	return l
}

func comandas(ids ...string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		jobs := []map[string]string{}
		for _, id := range ids {
			jobs = append(jobs, map[string]string{"id": id, "data": base64.StdEncoding.EncodeToString([]byte("papel " + id))})
		}
		json.NewEncoder(w).Encode(map[string]any{"printer": "POS-80", "jobs": jobs, "waitSeconds": 3})
	}
}

func falha(status int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		io.WriteString(w, `{"error":"motivo da loja"}`)
	}
}

func novoAgente(imprimir func(string, string, []byte) error) *Agente {
	return &Agente{
		Versao:      "teste",
		Impressoras: func() []string { return []string{"POS-80"} },
		Imprimir:    imprimir,
		Log:         log.New(io.Discard, "", 0),
	}
}

func rodar(t *testing.T, a *Agente, l *loja, voltas int) (espera time.Duration, err error) {
	t.Helper()
	for range voltas {
		espera, err = a.Volta(t.Context(), l.URL, "token-da-loja")
	}
	return espera, err
}

func TestImprimeEConfirmaNaVoltaSeguinte(t *testing.T) {
	l := novaLoja(t, comandas("a", "b"), comandas())
	papel := []string{}
	a := novoAgente(func(impressora, _ string, dados []byte) error {
		papel = append(papel, impressora+": "+string(dados))
		return nil
	})
	if espera, err := rodar(t, a, l, 1); espera != 0 || err != nil {
		t.Fatalf("devia confirmar na hora: %v %v", espera, err)
	}
	if espera, err := rodar(t, a, l, 1); espera != 3*time.Second || err != nil {
		t.Fatalf("espera errada: %v %v", espera, err)
	}
	if got := strings.Join(papel, "; "); got != "POS-80: papel a; POS-80: papel b" {
		t.Fatalf("papel errado: %s", got)
	}
	if got := l.recebidos[1].Resultados; len(got) != 2 || !got[0].OK || !got[1].OK || got[1].ID != "b" {
		t.Fatalf("confirmação errada: %+v", got)
	}
	if l.recebidos[0].Impressoras[0] != "POS-80" || l.recebidos[0].Resultados == nil {
		t.Fatalf("primeira volta errada: %+v", l.recebidos[0])
	}
}

func TestConfirmacaoPerdidaNaoImprimeDuasVezes(t *testing.T) {
	// A loja cai ao ouvir a confirmação e manda a mesma comanda de novo.
	l := novaLoja(t, comandas("a"), falha(503), comandas("a"), comandas())
	vezes := 0
	a := novoAgente(func(string, string, []byte) error { vezes++; return nil })
	if _, err := rodar(t, a, l, 4); err != nil {
		t.Fatal(err)
	}
	if vezes != 1 {
		t.Fatalf("imprimiu %d vezes", vezes)
	}
	for i := 1; i < 4; i++ {
		if got := l.recebidos[i].Resultados; len(got) != 1 || !got[0].OK {
			t.Fatalf("volta %d sem confirmação: %+v", i, got)
		}
	}
}

func TestImpressoraParadaAvisaENaoPrendeAsOutras(t *testing.T) {
	l := novaLoja(t, comandas("a", "b"), comandas("a"), comandas())
	tentativas := 0
	a := novoAgente(func(string, string, []byte) error {
		tentativas++
		if tentativas == 1 {
			return errors.New("sem papel")
		}
		return nil
	})
	if espera, err := rodar(t, a, l, 1); err != nil || tentativas != 1 || espera != esperaFalha {
		t.Fatalf("tentou %d vezes, espera %v: %v", tentativas, espera, err)
	}
	// A que falhou pode voltar: aí imprime.
	if _, err := rodar(t, a, l, 2); err != nil || tentativas != 2 {
		t.Fatalf("tentou %d vezes: %v", tentativas, err)
	}
	if got := l.recebidos[1].Resultados; len(got) != 2 || got[0].OK || got[1].OK || got[0].Erro != "sem papel" {
		t.Fatalf("falha não avisada: %+v", got)
	}
	if got := l.recebidos[2].Resultados; len(got) != 1 || !got[0].OK {
		t.Fatalf("nova tentativa não confirmada: %+v", got)
	}
}

func TestFalhaRapidaNaoGastaAsTentativasDeUmaVez(t *testing.T) {
	l := novaLoja(t, comandas("a"), comandas("a"), comandas("a"), comandas("a"), comandas("a"))
	saiu := false
	a := novoAgente(func(string, string, []byte) error {
		if saiu {
			return nil
		}
		return errors.New("conexão recusada")
	})
	for i, certa := range []time.Duration{esperaFalha, esperaFalhaMax, esperaFalhaMax} {
		if espera, err := rodar(t, a, l, 1); espera != certa || err != nil {
			t.Fatalf("volta %d: esperou %v, devia %v (%v)", i, espera, certa, err)
		}
	}
	saiu = true
	if espera, err := rodar(t, a, l, 1); espera != 0 || err != nil {
		t.Fatalf("impresso confirma na hora: %v %v", espera, err)
	}
	if a.falhas != 0 {
		t.Fatalf("a impressora voltou e ainda conta %d falhas", a.falhas)
	}
}

func TestComandaEstragadaNaoSeguraAsOutras(t *testing.T) {
	l := novaLoja(t, func(w http.ResponseWriter) {
		io.WriteString(w, `{"printer":"POS-80","jobs":[{"id":"vazia","data":""},{"id":"ruim","data":"***"},{"id":"boa","data":"cGFwZWw="}],"waitSeconds":3}`)
	}, comandas())
	vezes := 0
	a := novoAgente(func(string, string, []byte) error { vezes++; return nil })
	if espera, err := rodar(t, a, l, 1); espera != 0 || err != nil || vezes != 1 {
		t.Fatalf("%v %v, imprimiu %d vezes", espera, err, vezes)
	}
	if _, err := rodar(t, a, l, 1); err != nil {
		t.Fatal(err)
	}
	if got := l.recebidos[1].Resultados; len(got) != 3 || got[0].OK || got[1].OK || !got[2].OK {
		t.Fatalf("resultado errado: %+v", got)
	}
}

func TestNomeForaDoLimiteNaoVai(t *testing.T) {
	l := novaLoja(t, comandas())
	a := novoAgente(nil)
	a.Impressoras = func() []string { return []string{"", "  ", strings.Repeat("x", 201), "POS-80"} }
	if _, err := rodar(t, a, l, 1); err != nil {
		t.Fatal(err)
	}
	if got := l.recebidos[0].Impressoras; len(got) != 1 || got[0] != "POS-80" {
		t.Fatalf("lista errada: %q", got)
	}
}

func TestTokenNaoSegueRedirecionamentoNemHTTP(t *testing.T) {
	outra := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("seguiu o redirecionamento")
	}))
	defer outra.Close()
	l := novaLoja(t, func(w http.ResponseWriter) {
		w.Header().Set("Location", outra.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	if _, err := rodar(t, novoAgente(nil), l, 1); err == nil {
		t.Fatal("redirecionamento não é resposta da loja")
	}
	if _, err := novoAgente(nil).Volta(t.Context(), "http://loja.example", "token-da-loja"); err == nil {
		t.Fatal("aceitou HTTP")
	}
	if _, err := Parear(t.Context(), "http://loja.example", "ABCD-2345", "CAIXA"); err == nil {
		t.Fatal("pareou por HTTP")
	}
}

func TestComputadorDesconectado(t *testing.T) {
	l := novaLoja(t, falha(401))
	if espera, err := rodar(t, novoAgente(nil), l, 1); !errors.Is(err, ErrDesligado) || espera != esperaMaxima {
		t.Fatalf("%v %v", espera, err)
	}
}

func TestParear(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]string
		json.NewDecoder(r.Body).Decode(&p)
		if p["code"] != "ABCD-2345" || p["name"] != "CAIXA" {
			falha(401)(w)
			return
		}
		io.WriteString(w, `{"token":"novo"}`)
	}))
	defer s.Close()
	if token, err := Parear(t.Context(), s.URL, "ABCD-2345", "CAIXA"); token != "novo" || err != nil {
		t.Fatalf("%q %v", token, err)
	}
	if _, err := Parear(t.Context(), s.URL, "ERRADO", "CAIXA"); err == nil || err.Error() != "motivo da loja" {
		t.Fatalf("a pessoa precisa ver o motivo: %v", err)
	}
}

func TestServidorSoPorHTTPS(t *testing.T) {
	for endereco, certo := range map[string]bool{
		"https://www.automatizemarketing.com/loja": true,
		"http://127.0.0.1:3000":                    true,
		"http://www.automatizemarketing.com":       false,
		"www.automatizemarketing.com":              false,
		"https://:443":                             false,
	} {
		if _, err := Servidor(endereco); (err == nil) != certo {
			t.Errorf("%s: %v", endereco, err)
		}
	}
}
