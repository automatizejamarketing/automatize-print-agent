// Package envio grava bytes já prontos (ESC/POS) numa impressora térmica.
package envio

import (
	"errors"
	"net/netip"
	"strings"
	"time"
)

const prefixoRede = "Rede "

// Rede dá o nome com que uma impressora de rede, sem driver no Windows, aparece para a loja.
func Rede(endereco string) string { return prefixoRede + endereco }

// EnderecoRede confere o IP digitado pela pessoa. Sem porta, vale a 9100.
func EnderecoRede(texto string) (string, error) {
	if ip, err := netip.ParseAddr(texto); err == nil {
		return netip.AddrPortFrom(ip, 9100).String(), nil
	}
	endereco, err := netip.ParseAddrPort(texto)
	if err != nil || endereco.Port() == 0 {
		return "", errors.New("o IP tem este formato: 192.168.0.50")
	}
	return endereco.String(), nil
}

// Imprimir manda os bytes para a impressora pelo nome que apareceu na lista.
func Imprimir(nome, documento string, dados []byte) error {
	// "Rede Cozinha" pode ser uma impressora do Windows: só é de rede com IP e porta.
	if endereco, ok := strings.CutPrefix(nome, prefixoRede); ok {
		if _, err := netip.ParseAddrPort(endereco); err == nil {
			return TCP(endereco, dados, 10*time.Second)
		}
	}
	return Windows(nome, documento, dados)
}

// Não são de papel: mandar comanda para elas abre janela pedindo nome de arquivo ou some.
var virtuais = []string{
	"print to pdf",
	"xps document writer",
	"onenote",
	"fax",
	"adobe pdf",
	"pdfcreator",
	"cutepdf",
	"foxit",
	"anydesk",
	"teamviewer",
	"remote desktop easy print",
}

// Fisicas tira da lista as impressoras virtuais.
func Fisicas(nomes []string) []string {
	saida := []string{}
	for _, nome := range nomes {
		if !virtual(nome) {
			saida = append(saida, nome)
		}
	}
	return saida
}

func virtual(nome string) bool {
	nome = strings.ToLower(nome)
	for _, trecho := range virtuais {
		if strings.Contains(nome, trecho) {
			return true
		}
	}
	return false
}
