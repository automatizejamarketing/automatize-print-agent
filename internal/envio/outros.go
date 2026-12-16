//go:build !windows

package envio

import "errors"

var errSoWindows = errors.New("impressora instalada só existe no Windows; use -tcp")

func Impressoras() ([]string, error) { return nil, errSoWindows }

func Windows(nome, documento string, dados []byte) error { return errSoWindows }
