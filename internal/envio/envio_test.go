package envio

import (
	"io"
	"net"
	"slices"
	"testing"
)

func TestFisicasTiraAsVirtuais(t *testing.T) {
	lista := []string{"EPSON TM-T20X Receipt", "Microsoft Print to PDF", "Fax", "OneNote (Desktop)", "POS-80"}
	if got := Fisicas(lista); !slices.Equal(got, []string{"EPSON TM-T20X Receipt", "POS-80"}) {
		t.Fatalf("lista errada: %q", got)
	}
}

func TestImprimirNaRedePeloNome(t *testing.T) {
	ouvinte, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ouvinte.Close()
	recebido := make(chan string, 1)
	go func() {
		conn, err := ouvinte.Accept()
		if err != nil {
			recebido <- ""
			return
		}
		defer conn.Close()
		b, _ := io.ReadAll(conn)
		recebido <- string(b)
	}()
	if err := Imprimir(Rede(ouvinte.Addr().String()), "Pedido", []byte("comanda")); err != nil {
		t.Fatal(err)
	}
	if got := <-recebido; got != "comanda" {
		t.Fatalf("a impressora recebeu %q", got)
	}
}

func TestEnderecoRede(t *testing.T) {
	for texto, certo := range map[string]string{
		"192.168.0.50":       "192.168.0.50:9100",
		"192.168.0.50:9101":  "192.168.0.50:9101",
		"192.168.0.50:0":     "",
		"192.168.0.50:99999": "",
		"192.168.0":          "",
		"cozinha:9100":       "",
	} {
		if got, err := EnderecoRede(texto); got != certo || (err == nil) != (certo != "") {
			t.Errorf("%s: %q %v", texto, got, err)
		}
	}
}
