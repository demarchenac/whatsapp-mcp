package main

import (
	"strings"
	"testing"
)

func TestMediaQueryPreservedByteForByte(t *testing.T) {
	path := "/v/audit%2Ffile.enc?ccb=11-4&oh=Z%2Fa+b&oe=000&_nc_sid=abc"
	if got := extractDirectPathFromURL("https://mmg.whatsapp.net" + path); got != path {
		t.Fatalf("signature changed: %q", got)
	}
	for _, url := range []string{"http://mmg.whatsapp.net/a", "https://attacker.example/a", "https://mmg.whatsapp.net.attacker.example/a", "https://user@mmg.whatsapp.net/a", "://invalid"} {
		if got := extractDirectPathFromURL(url); got != "" {
			t.Fatalf("invalid URL accepted: %q", got)
		}
	}
}

func TestSafeMediaFilenames(t *testing.T) {
	for _, name := range []string{"../../../api_token", `..\..\config.json`, "..", "", "/etc/passwd", strings.Repeat("a", 300)} {
		result := safeFilename(name)
		if result == "" || len(result) > 128 || strings.ContainsAny(result, `/\`) || result == ".." {
			t.Fatalf("unsafe filename: %q", result)
		}
	}
}

func FuzzAudioDoesNotPanic(f *testing.F) {
	for _, seed := range [][]byte{{}, []byte("OggS"), make([]byte, 32)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) { _, _, _ = analyzeOggOpus(data) })
}
