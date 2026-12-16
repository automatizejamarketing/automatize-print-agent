//go:build windows

package envio

import (
	"fmt"

	"github.com/alexbrainman/printer"
)

// Impressoras lista as impressoras instaladas no Windows.
func Impressoras() ([]string, error) {
	return printer.ReadNames()
}

// Windows grava os bytes direto na impressora instalada, sem passar pelo driver
// (RAW, ou XPS_PASS em drivers v4).
func Windows(nome, documento string, dados []byte) error {
	p, err := printer.Open(nome)
	if err != nil {
		return fmt.Errorf("abrir %q: %w", nome, err)
	}
	defer p.Close()

	if err := p.StartRawDocument(documento); err != nil {
		return fmt.Errorf("iniciar documento em %q: %w", nome, err)
	}
	if err := p.StartPage(); err != nil {
		p.EndDocument()
		return fmt.Errorf("iniciar página em %q: %w", nome, err)
	}
	for len(dados) > 0 {
		n, err := p.Write(dados)
		if err != nil {
			p.EndPage()
			p.EndDocument()
			return fmt.Errorf("gravar em %q: %w", nome, err)
		}
		dados = dados[n:]
	}
	if err := p.EndPage(); err != nil {
		p.EndDocument()
		return fmt.Errorf("terminar página em %q: %w", nome, err)
	}
	if err := p.EndDocument(); err != nil {
		return fmt.Errorf("terminar documento em %q: %w", nome, err)
	}
	return nil
}
