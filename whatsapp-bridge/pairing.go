package main

import (
	"os"
	"path/filepath"

	"rsc.io/qr"
)

func writePairingQR(directory, payload string) error {
	code, err := qr.Encode(payload, qr.L)
	if err != nil {
		return err
	}
	code.Scale = 8
	file, err := os.CreateTemp(directory, ".pairing-qr-*.png")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(code.PNG()); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(directory, "pairing-qr.png"))
}
