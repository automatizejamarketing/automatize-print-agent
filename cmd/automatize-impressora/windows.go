//go:build windows

package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	nomePrograma  = "automatize-impressora.exe"
	chaveInicio   = `Software\Microsoft\Windows\CurrentVersion\Run`
	entradaInicio = "AutomatizeImpressora"
	utf8          = 65001
	// O programa antigo pode estar no meio de uma volta, esperando papel ou rede.
	esperaTroca = 120 * 1000
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// abrirJanela cria a janela de texto: o programa é compilado sem ela para não deixar uma
// janela preta aberta o dia todo no caixa.
func abrirJanela() (io.Reader, io.Writer, error) {
	if r, _, err := kernel32.NewProc("AllocConsole").Call(); r == 0 {
		return nil, nil, err
	}
	kernel32.NewProc("SetConsoleCP").Call(utf8)
	kernel32.NewProc("SetConsoleOutputCP").Call(utf8)
	entrada, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	saida, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	return entrada, saida, err
}

// copiarPrograma deixa uma cópia na pasta do usuário: o arquivo baixado pode ser apagado.
func copiarPrograma(pasta string) (string, error) {
	origem, err := os.Executable()
	if err != nil {
		return "", err
	}
	destino := filepath.Join(pasta, nomePrograma)
	if strings.EqualFold(origem, destino) {
		return destino, nil
	}
	b, err := os.ReadFile(origem)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return "", err
	}
	// Já é este programa: um código errado não pode mexer no que está imprimindo.
	if atual, err := os.ReadFile(destino); err == nil && bytes.Equal(atual, b) {
		return destino, nil
	}
	// Os que ainda estão abertos não se apagam; ficam para a próxima.
	velhos, _ := filepath.Glob(destino + "*.velho")
	for _, velho := range velhos {
		os.Remove(velho)
	}
	// O Windows não deixa gravar por cima de um programa aberto, mas deixa trocar o nome dele.
	velho := destino + "." + rand.Text() + ".velho"
	if err := os.Rename(destino, velho); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.WriteFile(destino, b, 0o700); err != nil {
		os.Rename(velho, destino)
		return "", err
	}
	return destino, nil
}

// abrirComWindows põe o programa no início da sessão da pessoa; vazio tira.
func abrirComWindows(programa string) error {
	chave, _, err := registry.CreateKey(registry.CURRENT_USER, chaveInicio, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer chave.Close()
	if programa == "" {
		if err := chave.DeleteValue(entradaInicio); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return chave.SetStringValue(entradaInicio, fmt.Sprintf(`"%s" -segundo-plano`, programa))
}

func abrirEmSegundoPlano(programa string) error {
	cmd := exec.Command(programa, "-segundo-plano")
	cmd.Dir = filepath.Dir(programa)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// unicoNoComputador impede dois programas imprimindo ao mesmo tempo. Numa troca, espera o
// antigo terminar a volta dele.
func unicoNoComputador() (func(), error) {
	nome, err := windows.UTF16PtrFromString(`Local\AutomatizeImpressora`)
	if err != nil {
		return nil, err
	}
	// No Windows, quem segura a trava é a thread.
	runtime.LockOSThread()
	h, err := windows.CreateMutex(nil, false, nome)
	if h == 0 {
		runtime.UnlockOSThread()
		return nil, err
	}
	fechar := func() {
		windows.CloseHandle(h)
		runtime.UnlockOSThread()
	}
	evento, err := windows.WaitForSingleObject(h, esperaTroca)
	if err != nil {
		fechar()
		return nil, err
	}
	if evento != windows.WAIT_OBJECT_0 && evento != windows.WAIT_ABANDONED {
		fechar()
		return nil, errors.New("o programa já está aberto")
	}
	return func() {
		windows.ReleaseMutex(h)
		fechar()
	}, nil
}
