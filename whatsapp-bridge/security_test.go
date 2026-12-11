package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	config := Config{StoreDir: t.TempDir(), Port: 8080, AllowedChats: []string{testChat}}
	if err := prepareStore(config.StoreDir); err != nil {
		t.Fatal(err)
	}
	return config
}

func assertPrivateFiles(t *testing.T, directory, pattern string) {
	t.Helper()
	filenames, err := filepath.Glob(filepath.Join(directory, pattern))
	if err != nil {
		t.Fatal(err)
	}
	for _, filename := range filenames {
		info, err := os.Stat(filename)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("unsafe database sidecar: %s", filename)
		}
	}
}

func TestPrivateStoreAndToken(t *testing.T) {
	config := testConfig(t)
	first, err := loadAPIToken(config.StoreDir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadAPIToken(config.StoreDir)
	if err != nil || first != second || len(first) != 43 {
		t.Fatal("invalid token lifecycle")
	}
	for _, name := range []string{"", "api_token", "messages.db", "whatsapp.db", "outbox", "media"} {
		info, err := os.Stat(filepath.Join(config.StoreDir, name))
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("unsafe permissions on %s", name)
		}
	}
	if err := os.WriteFile(filepath.Join(config.StoreDir, "api_token"), []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAPIToken(config.StoreDir); err == nil {
		t.Fatal("invalid token accepted")
	}
}

func TestOutgoingFilesAreConfined(t *testing.T) {
	config := testConfig(t)
	outbox := filepath.Join(config.StoreDir, "outbox")
	inside := filepath.Join(outbox, "allowed.txt")
	outside := filepath.Join(config.StoreDir, "private.txt")
	for _, filename := range []string{inside, outside} {
		if err := os.WriteFile(filename, []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(outbox, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	for _, filename := range []string{outside, "../private.txt", "escape.txt", outbox} {
		if _, err := readOutgoingMedia(config, filename); err == nil {
			t.Fatalf("outbox bypass: %s", filename)
		}
	}
	if data, err := readOutgoingMedia(config, "allowed.txt"); err != nil || string(data) != "synthetic" {
		t.Fatal("allowed file rejected")
	}
	file, err := os.Create(filepath.Join(outbox, "oversized.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(maxMediaBytes + 1); err != nil {
		t.Fatal(err)
	}
	if _, err := readOutgoingMedia(config, "oversized.bin"); err == nil {
		t.Fatal("oversized media accepted")
	}
}

func TestStorageFailsClosed(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	denied := "15550000002@s.whatsapp.net"
	if store.ShouldStoreChat(denied) {
		t.Fatal("unauthorized chat allowed")
	}
	if err := store.StoreChat(denied, "denied", time.Now()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM chats").Scan(&count); err != nil || count != 0 {
		t.Fatal("unauthorized chat persisted")
	}
	store.config.AllowedChats = nil
	if store.ShouldStoreChat(testChat) {
		t.Fatal("empty policy allowed chats")
	}
	store.db.Close()
	if store.ShouldStoreChat(denied) {
		t.Fatal("database failure opened policy")
	}
}

func TestNormalizationAndInvalidConfiguration(t *testing.T) {
	if chat, err := normalizeChat("+15550000001"); err != nil || chat != testChat {
		t.Fatal("phone normalization failed")
	}
	for _, chat := range []string{"", "abc", "15550000001@attacker", "15550000001@s.whatsapp.net' OR 1=1"} {
		if _, err := normalizeChat(chat); err == nil {
			t.Fatalf("invalid chat accepted: %q", chat)
		}
	}
	config := testConfig(t)
	t.Setenv("WHATSAPP_STORE_DIR", config.StoreDir)
	if err := initializeConfig(config); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadConfig()
	if err != nil || !loaded.Allows(testChat) || loaded.CanSend {
		t.Fatal("invalid defaults")
	}
	if err := os.WriteFile(filepath.Join(config.StoreDir, "config.json"), []byte(`{"allowed_chats":[],"enable_send":true,"unknown":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(); err == nil {
		t.Fatal("unknown configuration accepted")
	}
	if strings.Contains(loaded.StoreDir, "api_token") {
		t.Fatal("unexpected store path")
	}
}
