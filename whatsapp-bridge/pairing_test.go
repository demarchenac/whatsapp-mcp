package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPairingImageIsPrivateAndValid(t *testing.T) {
	config := testConfig(t)
	if err := writePairingQR(config.StoreDir, "synthetic-pairing-fixture"); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filepath.Join(config.StoreDir, "pairing-qr.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	metadata, err := file.Stat()
	if err != nil || metadata.Mode().Perm() != 0600 {
		t.Fatal("pairing image is not private")
	}
	image, err := png.DecodeConfig(file)
	if err != nil || image.Width < 100 {
		t.Fatal("invalid pairing PNG")
	}
}
