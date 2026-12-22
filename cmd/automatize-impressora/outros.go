//go:build !windows

package main

import (
	"errors"
	"io"
	"os"
)

// Fora do Windows o programa só serve para desenvolver: roda onde está, sem se instalar.

func abrirJanela() (io.Reader, io.Writer, error) { return os.Stdin, os.Stdout, nil }

func copiarPrograma(string) (string, error) { return os.Executable() }

func abrirComWindows(string) error { return nil }

func abrirEmSegundoPlano(string) error {
	return errors.New("fora do Windows, rode com -segundo-plano")
}

func unicoNoComputador() (func(), error) { return func() {}, nil }
