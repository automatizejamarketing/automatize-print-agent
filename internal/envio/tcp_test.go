package envio

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

func TestTCPGravaTodosOsBytes(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ouvinte.Close()

	recebido := make(chan []byte, 1)
	go func() {
		conn, err := ouvinte.Accept()
		if err != nil {
			recebido <- nil
			return
		}
		defer conn.Close()
		b, _ := io.ReadAll(conn)
		recebido <- b
	}()

	// 1 MiB, maior que o buffer do socket, para exercitar a gravação em partes.
	dados := bytes.Repeat([]byte{0x1b, 0x40, 0x87, 0x84}, 1<<18)
	if err := TCP(ouvinte.Addr().String(), dados, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case b := <-recebido:
		if !bytes.Equal(b, dados) {
			t.Fatalf("recebeu %d bytes, esperava %d iguais", len(b), len(dados))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a impressora falsa não recebeu nada")
	}
}

func TestTCPFalhaSemImpressora(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endereco := ouvinte.Addr().String()
	ouvinte.Close() // porta livre: ninguém escutando

	if err := TCP(endereco, []byte{0x1b, 0x40}, time.Second); err == nil {
		t.Fatal("esperava erro ao gravar numa porta sem impressora")
	}
}
