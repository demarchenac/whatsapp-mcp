package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestSendPolicyKeepsReadableChatsReadOnly(t *testing.T) {
	readOnlyChat := "15550000002@s.whatsapp.net"
	config := Config{CanSend: true, AllowedChats: []string{testChat, readOnlyChat}, SendAllowedChats: []string{testChat}}
	sends := 0
	handler := testAPI(config, &sends)
	response := apiRequest(handler, "GET", "/api/status", "")
	var status struct {
		AllowedChats []string `json:"allowed_chats"`
		SendingChats []string `json:"send_allowed_chats"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil || len(status.AllowedChats) != 2 || len(status.SendingChats) != 1 {
		t.Fatalf("invalid policy status: %v", err)
	}
	if !config.Allows(readOnlyChat) {
		t.Fatal("read access was revoked")
	}
	response = apiRequest(handler, "POST", "/api/send", `{"recipient":"`+readOnlyChat+`","message":"synthetic"}`)
	if response.Code != http.StatusForbidden || sends != 0 {
		t.Fatal("HTTP sending bypassed read-only chat policy")
	}
	if success, reason := sendWhatsAppMessage(context.Background(), nil, SendMessageRequest{Recipient: readOnlyChat}, &MessageStore{config: config}); success || reason != "Sending is not allowed" {
		t.Fatal("direct sending bypassed read-only chat policy")
	}
	response = apiRequest(handler, "POST", "/api/send", `{"recipient":"`+testChat+`","message":"synthetic"}`)
	if response.Code != http.StatusOK || sends != 1 {
		t.Fatal("authorized sending was blocked")
	}
}

func TestSendConfigurationPreservesLegacyAndExplicitDenial(t *testing.T) {
	config := testConfig(t)
	t.Setenv("WHATSAPP_STORE_DIR", config.StoreDir)
	if err := initializeConfig(config); err != nil {
		t.Fatal(err)
	}
	initialized, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	initialized.CanSend = true
	if initialized.CanSendTo(testChat) {
		t.Fatal("new configuration did not retain its empty sending policy")
	}
	for _, scenario := range []struct {
		name, sending string
		isAllowed     bool
	}{
		{"legacy", "", true},
		{"empty", `,"send_allowed_chats":[]`, false},
		{"normalized", `,"send_allowed_chats":["+15550000001"]`, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			body := `{"allowed_chats":["15550000001"],"enable_send":true` + scenario.sending + `}`
			if err := os.WriteFile(filepath.Join(config.StoreDir, "config.json"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			loaded, err := loadConfig()
			if err != nil || loaded.CanSendTo(testChat) != scenario.isAllowed {
				t.Fatalf("unexpected send policy: %v", err)
			}
			loaded.CanSend = false
			if loaded.CanSendTo(testChat) || len(loaded.SendingChats()) != 0 {
				t.Fatal("global read-only mode bypassed")
			}
		})
	}
	for _, sending := range []string{`["15550000002"]`, `["invalid"]`, `true`} {
		body := `{"allowed_chats":["15550000001"],"send_allowed_chats":` + sending + `}`
		if err := os.WriteFile(filepath.Join(config.StoreDir, "config.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(); err == nil {
			t.Fatal("invalid sending policy accepted")
		}
	}
}
