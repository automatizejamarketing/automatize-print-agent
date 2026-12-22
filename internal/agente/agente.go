// Package agente conversa com a loja na nuvem: troca o código por um token e, a cada volta,
// conta o que imprimiu e busca as próximas comandas.
package agente

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ErrDesligado: a loja removeu este computador, ou o token não vale mais.
var ErrDesligado = errors.New("este computador foi desconectado da loja; gere outro código na tela da impressora")

const (
	maxResposta  = 8 << 20
	maxImpressos = 200
	esperaMinima = time.Second
	esperaMaxima = time.Minute
	// A loja desiste da comanda na terceira falha: estas esperas dão tempo de trocar o papel ou
	// religar o cabo, e ainda cabem nos 45 s sem notícia em que a tela mostra o computador ligado.
	esperaFalha    = 10 * time.Second
	esperaFalhaMax = 20 * time.Second
	// Limites da loja: um nome fora deles faria ela recusar a volta inteira.
	maxImpressoras = 50
	maxNome        = 200
)

var errIncompleta = errors.New("a comanda chegou incompleta")

type resultado struct {
	ID   string `json:"id"`
	OK   bool   `json:"ok"`
	Erro string `json:"error,omitempty"`
}

type volta struct {
	Versao      string      `json:"version"`
	Impressoras []string    `json:"printers"`
	Resultados  []resultado `json:"results"`
}

type resposta struct {
	Impressora string `json:"printer"`
	Comandas   []struct {
		ID    string `json:"id"`
		Dados string `json:"data"`
	} `json:"jobs"`
	Espera float64 `json:"waitSeconds"`
}

// Agente imprime as comandas de uma loja. Não serve para uso em paralelo.
type Agente struct {
	Versao      string
	Impressoras func() []string
	Imprimir    func(impressora, documento string, dados []byte) error
	Log         *log.Logger

	pendentes []resultado
	// Já saíram no papel: se a nuvem mandar de novo porque não ouviu a resposta, só confirma.
	impressos []string
	// Voltas seguidas em que a impressora não respondeu.
	falhas int
}

// Servidor confere o endereço: token e comanda só andam por HTTPS, menos em teste local.
func Servidor(endereco string) (string, error) {
	u, err := url.Parse(endereco)
	if err != nil {
		return "", err
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if u.Hostname() == "" || (u.Scheme != "https" && !(u.Scheme == "http" && local)) {
		return "", fmt.Errorf("endereço inválido: %q", endereco)
	}
	return u.Scheme + "://" + u.Host, nil
}

// Parear troca o código da tela da loja pelo token deste computador.
func Parear(ctx context.Context, servidor, codigo, nome string) (string, error) {
	var r struct {
		Token string `json:"token"`
	}
	servidor, err := Servidor(servidor)
	if err != nil {
		return "", err
	}
	if _, err := postar(ctx, servidor+"/api/impressora/parear", "", map[string]string{"code": codigo, "name": nome}, &r); err != nil {
		return "", err
	}
	if r.Token == "" {
		return "", errors.New("a loja não devolveu a ligação; tente de novo")
	}
	return r.Token, nil
}

// Volta faz uma rodada e diz quanto esperar até a próxima.
func (a *Agente) Volta(ctx context.Context, servidor, token string) (time.Duration, error) {
	// Confere de novo: o endereço vem do arquivo, e o token vai junto.
	servidor, err := Servidor(servidor)
	if err != nil {
		return esperaMaxima, err
	}
	pedido := volta{Versao: a.Versao, Impressoras: aceitas(a.Impressoras()), Resultados: a.pendentes}
	if pedido.Resultados == nil {
		pedido.Resultados = []resultado{}
	}
	var r resposta
	status, err := postar(ctx, servidor+"/api/impressora/ciclo", token, pedido, &r)
	if status == http.StatusUnauthorized {
		return esperaMaxima, ErrDesligado
	}
	if status == http.StatusBadRequest {
		// Repetir o mesmo pedido recusado travaria a impressora para sempre.
		a.pendentes = nil
	}
	if err != nil {
		return 0, err
	}
	a.pendentes = nil

	var falha error
	for _, c := range r.Comandas {
		if slices.Contains(a.impressos, c.ID) {
			a.pendentes = append(a.pendentes, resultado{ID: c.ID, OK: true})
			continue
		}
		// A primeira que não sai já diz que a impressora parou: não prende a volta nas outras.
		erro := falha
		if erro == nil {
			erro = a.imprimir(r.Impressora, c.ID, c.Dados)
		}
		if erro != nil {
			// Comanda estragada é problema só dela: as outras ainda podem sair.
			if !errors.Is(erro, errIncompleta) {
				falha = erro
			}
			a.pendentes = append(a.pendentes, resultado{ID: c.ID, Erro: cortar(erro.Error(), 300)})
			continue
		}
		a.impressos = append(a.impressos, c.ID)
		if len(a.impressos) > maxImpressos {
			a.impressos = a.impressos[1:]
		}
		a.pendentes = append(a.pendentes, resultado{ID: c.ID, OK: true})
	}
	if falha != nil {
		a.falhas++
		return min(time.Duration(a.falhas)*esperaFalha, esperaFalhaMax), nil
	}
	if len(a.pendentes) > 0 {
		a.falhas = 0
		return 0, nil
	}
	return min(max(time.Duration(r.Espera*float64(time.Second)), esperaMinima), esperaMaxima), nil
}

func (a *Agente) imprimir(impressora, id, dados string) error {
	b, err := base64.StdEncoding.DecodeString(dados)
	if err != nil || len(b) == 0 {
		a.Log.Printf("comanda %s: %v", id, errIncompleta)
		return errIncompleta
	}
	if err := a.Imprimir(impressora, "Comanda Automatize", b); err != nil {
		a.Log.Printf("comanda %s não saiu em %q: %v", id, impressora, err)
		return err
	}
	a.Log.Printf("comanda %s impressa em %q", id, impressora)
	return nil
}

func aceitas(nomes []string) []string {
	saida := []string{}
	for _, nome := range nomes {
		if strings.TrimSpace(nome) != "" && len([]rune(nome)) <= maxNome && len(saida) < maxImpressoras {
			saida = append(saida, nome)
		}
	}
	return saida
}

func cortar(s string, limite int) string {
	if r := []rune(s); len(r) > limite {
		return string(r[:limite])
	}
	return s
}

// Não segue redirecionamento: ele poderia levar a comanda e o token para fora do HTTPS conferido.
var cliente = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func postar(ctx context.Context, endereco, token string, corpo, saida any) (int, error) {
	b, err := json.Marshal(corpo)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endereco, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := cliente.Do(req)
	if err != nil {
		return 0, fmt.Errorf("sem conexão com a loja: %w", err)
	}
	defer res.Body.Close()
	lido, err := io.ReadAll(io.LimitReader(res.Body, maxResposta))
	if err != nil {
		return res.StatusCode, fmt.Errorf("sem conexão com a loja: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Erro string `json:"error"`
		}
		if json.Unmarshal(lido, &e) == nil && e.Erro != "" {
			return res.StatusCode, errors.New(e.Erro)
		}
		return res.StatusCode, fmt.Errorf("a loja respondeu %d", res.StatusCode)
	}
	if err := json.Unmarshal(lido, saida); err != nil {
		return res.StatusCode, fmt.Errorf("resposta da loja ilegível: %w", err)
	}
	return res.StatusCode, nil
}
