package main

import (
	"context"
	"encoding/json"
	"go.mau.fi/whatsmeow/types"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestMCPReadOnlyIntegration(t *testing.T) {
	python := os.Getenv("WHATSAPP_TEST_PYTHON")
	hasExplicitPython := python != ""
	if python == "" {
		python, _ = filepath.Abs("../whatsapp-mcp-server/.venv/bin/python")
	}
	if _, err := os.Stat(python); err != nil {
		if hasExplicitPython {
			t.Fatal("WHATSAPP_TEST_PYTHON must point to the prepared Python environment")
		}
		t.Skip("Run uv sync --locked in whatsapp-mcp-server to enable the MCP contract test")
	}
	config := testConfig(t)
	config.AllowedLists = []string{"Test List"}
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SaveMetadata(snapshotFixture()); err != nil {
		t.Fatal(err)
	}
	reader := &historyReader{store: store, requestPage: func(_ context.Context, anchor types.MessageInfo) error {
		if err := store.StoreChat(anchor.Chat.String(), "Synthetic list contact", time.Now()); err != nil {
			return err
		}
		return store.StoreMessage(StoredMessage{ID: "recovered-list", ChatJID: anchor.Chat.String(), Content: "synthetic-list-history", Timestamp: time.Now()})
	}}
	for _, fixture := range []struct{ chat, content string }{
		{testChat, "synthetic-alpha"}, {"15550000002@s.whatsapp.net", "private-beta"},
	} {
		if _, err := store.db.Exec("INSERT INTO chats(jid,name,last_message_time) VALUES(?,?,?)", fixture.chat, "fixture", time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec("INSERT INTO messages(id,chat_jid,sender,content,timestamp,is_from_me,media_type,filename) VALUES(?,?,?,?,?,?,?,?)", "fixture", fixture.chat, "15550000001", fixture.content, time.Now(), false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	var sends atomic.Int32
	server := httptest.NewServer(newAPIHandler(config, testToken, bridgeOperations{
		isConnected: func() bool { return true },
		readChats:   store.ReadableChats, lists: store.ListSummaries, listMembers: store.ListMembers,
		history: reader.Fetch,
		syncMetadata: func(context.Context) error {
			snapshot := snapshotFixture()
			snapshot.Members = nil
			return store.SaveMetadata(snapshot)
		},
		send: func(context.Context, SendMessageRequest) (bool, string) { sends.Add(1); return true, "unexpected" },
	}))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	config.Port, err = strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	for filename, data := range map[string][]byte{"config.json": encoded, "api_token": []byte(testToken)} {
		if err := os.WriteFile(filepath.Join(config.StoreDir, filename), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("WHATSAPP_STORE_DIR", config.StoreDir)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, python, "../whatsapp-mcp-server/tests/mcp_probe.py")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("MCP contract failed: %v\n%s", err, output)
	}
	if sends.Load() != 0 {
		t.Fatal("read-only MCP triggered an outgoing operation")
	}
}
