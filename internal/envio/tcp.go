// Package envio grava bytes já prontos (ESC/POS) numa impressora térmica.
package envio

import (
	"fmt"
	"net"
	"time"
)

// TCP grava os bytes numa impressora de rede, normalmente na porta 9100 (modo RAW).
func TCP(endereco string, dados []byte, limite time.Duration) error {
	conn, err := net.DialTimeout("tcp", endereco, limite)
	if err != nil {
		return fmt.Errorf("conectar em %s: %w", endereco, err)
	}
	defer conn.Close()
	if err := conn.SetWriteDeadline(time.Now().Add(limite)); err != nil {
		return err
	}
	for len(dados) > 0 {
		n, err := conn.Write(dados)
		if err != nil {
			return fmt.Errorf("gravar em %s: %w", endereco, err)
		}
		dados = dados[n:]
	}
	return nil
}
