// imprimir é a ferramenta da bancada (fase 0): manda arquivos .bin gerados por
// bench/gerar.mjs para uma impressora térmica.
//
//	imprimir -lista
//	imprimir -impressora "EPSON TM-T20X" calibracao-80mm.bin
//	imprimir -tcp 192.168.0.50:9100 calibracao-80mm.bin
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/automatizejamarketing/automatize-print-agent/internal/envio"
)

func main() {
	lista := flag.Bool("lista", false, "lista as impressoras instaladas no Windows")
	impressora := flag.String("impressora", "", "nome da impressora instalada no Windows")
	tcp := flag.String("tcp", "", "endereço da impressora de rede, como 192.168.0.50:9100")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: imprimir -lista | (-impressora NOME | -tcp IP:PORTA) arquivo.bin...")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *lista {
		nomes, err := envio.Impressoras()
		sair(err)
		for _, n := range nomes {
			fmt.Println(n)
		}
		return
	}

	if (*impressora == "") == (*tcp == "") || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	for _, arquivo := range flag.Args() {
		dados, err := os.ReadFile(arquivo)
		sair(err)
		inicio := time.Now()
		if *tcp != "" {
			err = envio.TCP(*tcp, dados, 10*time.Second)
		} else {
			err = envio.Windows(*impressora, "Automatize "+filepath.Base(arquivo), dados)
		}
		sair(err)
		fmt.Printf("%s: %d bytes em %s\n", filepath.Base(arquivo), len(dados), time.Since(inicio).Round(time.Millisecond))
	}
}

func sair(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
