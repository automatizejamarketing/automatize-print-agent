//go:build windows

package envio

import (
	"fmt"
	"io"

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

	// Tenta RAW primeiro; drivers v4 (XPS) só aceitam XPS_PASS. Não confiar só no
	// atributo do driver: o "Generic / Text Only" recusou o tipo escolhido por ele.
	errRaw := p.StartDocument(documento, "RAW")
	if errRaw != nil {
		if errXps := p.StartDocument(documento, "XPS_PASS"); errXps != nil {
			return fmt.Errorf("iniciar documento em %q: RAW: %v; XPS_PASS: %w", nome, errRaw, errXps)
		}
	}
	// Em erro, EndDocument ainda manda ao spooler o que já foi gravado: a biblioteca não expõe
	// AbortPrinter. Aceitável na bancada; o agente deve abortar o job (winspool.drv).
	if err := p.StartPage(); err != nil {
		p.EndDocument()
		return fmt.Errorf("iniciar página em %q: %w", nome, err)
	}
	for len(dados) > 0 {
		n, err := p.Write(dados)
		if err == nil && n == 0 {
			err = io.ErrShortWrite // o spooler não aceitou nada: evita laço infinito
		}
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
