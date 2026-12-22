//go:build windows

package envio

import (
	"errors"
	"fmt"
	"io"
	"time"
	"unsafe"

	"github.com/alexbrainman/printer"
	"golang.org/x/sys/windows"
)

// O spooler aceita o documento mesmo com a impressora desligada. Passado este tempo com ele
// ainda na fila, o papel não saiu.
const esperaPapel = 15 * time.Second

const (
	jobControlDelete  = 5
	jobStatusDeleting = 0x4
	jobStatusPrinted  = 0x80
	jobStatusDeleted  = 0x100
	jobStatusComplete = 0x1000
)

var (
	winspool         = windows.NewLazySystemDLL("winspool.drv")
	procOpen         = winspool.NewProc("OpenPrinterW")
	procClose        = winspool.NewProc("ClosePrinter")
	procStartDoc     = winspool.NewProc("StartDocPrinterW")
	procEndDoc       = winspool.NewProc("EndDocPrinter")
	procStartPage    = winspool.NewProc("StartPagePrinter")
	procEndPage      = winspool.NewProc("EndPagePrinter")
	procWrite        = winspool.NewProc("WritePrinter")
	procAbort        = winspool.NewProc("AbortPrinter")
	procGetJob       = winspool.NewProc("GetJobW")
	procSetJob       = winspool.NewProc("SetJobW")
	errSemPapel      = errors.New("a impressora não respondeu: confira se está ligada, com papel e com o cabo ligado")
	errSpoolerParado = errors.New("o Windows não aceitou a comanda")
	errCancelada     = errors.New("a comanda foi cancelada na fila do Windows")
)

type docInfo1 struct {
	documento *uint16
	saida     *uint16
	tipo      *uint16
}

type jobInfo1 struct {
	id         uint32
	impressora *uint16
	maquina    *uint16
	usuario    *uint16
	documento  *uint16
	tipo       *uint16
	texto      *uint16
	status     uint32
	prioridade uint32
	posicao    uint32
	total      uint32
	impressas  uint32
	enviado    windows.Systemtime
}

// Impressoras lista as impressoras instaladas no Windows.
func Impressoras() ([]string, error) {
	return printer.ReadNames()
}

// Windows grava os bytes direto na impressora instalada, sem passar pelo driver
// (RAW, ou XPS_PASS em drivers v4), e espera o papel sair.
func Windows(nome, documento string, dados []byte) error {
	nomeW, err := windows.UTF16PtrFromString(nome)
	if err != nil {
		return err
	}
	var h windows.Handle
	if r, _, err := procOpen.Call(uintptr(unsafe.Pointer(nomeW)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return fmt.Errorf("abrir %q: %w", nome, err)
	}
	defer procClose.Call(uintptr(h))

	// Tenta RAW primeiro; drivers v4 (XPS) só aceitam XPS_PASS. Não confiar só no
	// atributo do driver: o "Generic / Text Only" recusou o tipo escolhido por ele.
	job, errRaw := iniciar(h, documento, "RAW")
	if errRaw != nil {
		var errXps error
		if job, errXps = iniciar(h, documento, "XPS_PASS"); errXps != nil {
			return fmt.Errorf("iniciar documento em %q: RAW: %v; XPS_PASS: %w", nome, errRaw, errXps)
		}
	}
	if err := gravar(h, dados); err != nil {
		// Descarta o que já foi: meia comanda na cozinha é pior que nenhuma.
		procAbort.Call(uintptr(h))
		return fmt.Errorf("gravar em %q: %w", nome, err)
	}
	if r, _, err := procEndDoc.Call(uintptr(h)); r == 0 {
		procAbort.Call(uintptr(h))
		return fmt.Errorf("terminar documento em %q: %w", nome, err)
	}
	return esperar(h, job)
}

func iniciar(h windows.Handle, documento, tipo string) (uint32, error) {
	documentoW, err := windows.UTF16PtrFromString(documento)
	if err != nil {
		return 0, err
	}
	tipoW, err := windows.UTF16PtrFromString(tipo)
	if err != nil {
		return 0, err
	}
	info := docInfo1{documento: documentoW, tipo: tipoW}
	job, _, err := procStartDoc.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&info)))
	if job == 0 {
		return 0, err
	}
	return uint32(job), nil
}

func gravar(h windows.Handle, dados []byte) error {
	if r, _, err := procStartPage.Call(uintptr(h)); r == 0 {
		return err
	}
	for len(dados) > 0 {
		var n uint32
		r, _, err := procWrite.Call(uintptr(h), uintptr(unsafe.Pointer(&dados[0])), uintptr(len(dados)), uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			return err
		}
		if n == 0 {
			// O spooler não aceitou nada: evita laço infinito.
			return errors.Join(errSpoolerParado, io.ErrShortWrite)
		}
		dados = dados[n:]
	}
	if r, _, err := procEndPage.Call(uintptr(h)); r == 0 {
		return err
	}
	return nil
}

// esperar acompanha o documento até ele deixar a fila do Windows. Se não sair a tempo, tira
// da fila: senão a comanda velha sairia quando ligassem a impressora, junto da nova tentativa.
// Só vale como impressa se o Windows disser: na dúvida, uma comanda repetida é melhor que uma perdida.
func esperar(h windows.Handle, job uint32) error {
	for fim := time.Now().Add(esperaPapel); ; time.Sleep(200 * time.Millisecond) {
		status, saiu := situacao(h, job)
		if saiu || status&(jobStatusPrinted|jobStatusComplete) != 0 {
			return nil
		}
		if status&(jobStatusDeleting|jobStatusDeleted) != 0 {
			return errCancelada
		}
		if time.Now().After(fim) {
			procSetJob.Call(uintptr(h), uintptr(job), 0, 0, jobControlDelete)
			return errSemPapel
		}
	}
}

// situacao só diz que o documento saiu da fila quando o Windows não o conhece mais. Outro erro,
// como o spooler reiniciando, não prova nada: fica sem status e quem espera pergunta de novo.
func situacao(h windows.Handle, job uint32) (status uint32, saiu bool) {
	// uint64 garante o alinhamento da estrutura.
	buffer := make([]uint64, 256)
	for range 3 {
		var precisa uint32
		r, _, err := procGetJob.Call(uintptr(h), uintptr(job), 1, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)*8), uintptr(unsafe.Pointer(&precisa)))
		if r != 0 {
			return (*jobInfo1)(unsafe.Pointer(&buffer[0])).status, false
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
			return 0, errors.Is(err, windows.ERROR_INVALID_PARAMETER)
		}
		buffer = make([]uint64, precisa/8+1)
	}
	return 0, false
}
