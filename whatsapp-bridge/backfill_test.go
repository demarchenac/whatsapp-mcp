package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestBackfillCannotExpandPolicy(t *testing.T) {
	config := testConfig(t)
	for _, options := range []BackfillOptions{
		{Chat: "15550000002", Since: "2026-12-09T00:00:00-05:00"},
		{Chat: testChat, Since: "today"},
		{Chat: "", Since: "2026-12-09T00:00:00-05:00"},
	} {
		if _, _, err := validateBackfill(options, config.Allows); err == nil {
			t.Fatal("invalid or unauthorized history request accepted")
		}
	}
}

func TestHistoryAnchorUsesChronologicalOrder(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, fixture := range []struct {
		id, timestamp string
		isFromMe      bool
	}{
		{"later", "2026-12-09T19:00:00-05:00", true},
		{"earlier", "2026-12-09T22:00:00Z", false},
	} {
		timestamp, _ := time.Parse(time.RFC3339, fixture.timestamp)
		if err := store.StoreChat(testChat, "fixture", timestamp); err != nil {
			t.Fatal(err)
		}
		if err := store.StoreMessage(StoredMessage{ID: fixture.id, ChatJID: testChat, Content: "synthetic", Timestamp: timestamp, IsFromMe: fixture.isFromMe}); err != nil {
			t.Fatal(err)
		}
	}
	anchor, err := oldestMessage(store, testChat)
	if err != nil || anchor.ID != "earlier" || anchor.Chat.String() != testChat || anchor.IsFromMe {
		t.Fatal("history anchor does not preserve identity and chronological ordering")
	}
}

func TestExplicitSendIdentityIsPreserved(t *testing.T) {
	identity := "ABCDEF0123456789ABCDEF0123456789"
	var received string
	handler := newAPIHandler(Config{CanSend: true, AllowedChats: []string{testChat}}, testToken, bridgeOperations{
		send: func(_ context.Context, request SendMessageRequest) (bool, string) {
			received = request.MessageID
			return true, "sent"
		},
	})
	response := apiRequest(handler, "POST", "/api/send", `{"recipient":"15550000001","message":"synthetic","message_id":"`+identity+`"}`)
	var result SendMessageResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || received != identity || result.MessageID != identity {
		t.Fatal("explicit send identity was not carried through the bridge")
	}
}
