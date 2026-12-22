// Package config guarda, na pasta do usuário do Windows, a ligação deste computador com a loja.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Config é o que fica em config.json. O token só busca comandas desta loja.
type Config struct {
	Servidor string `json:"servidor"`
	Token    string `json:"token"`
	// Instancia muda a cada instalação: o programa antigo percebe e sai.
	Instancia string `json:"instancia"`
	// Rede são as impressoras de rede sem driver no Windows, como 192.168.0.50:9100.
	Rede []string `json:"rede,omitempty"`
}

// Pasta é %LOCALAPPDATA%\Automatize no Windows.
func Pasta() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Automatize"), nil
}

// Ler devolve uma Config vazia quando o computador ainda não foi ligado a uma loja.
func Ler(pasta string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(pasta, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Gravar troca o arquivo de uma vez: queda de luz no meio não deixa metade.
func Gravar(pasta string, c Config) error {
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	novo := filepath.Join(pasta, "config.json.novo")
	if err := os.WriteFile(novo, b, 0o600); err != nil {
		return err
	}
	return os.Rename(novo, filepath.Join(pasta, "config.json"))
}
