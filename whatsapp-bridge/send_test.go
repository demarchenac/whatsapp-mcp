package main

import (
	"testing"
	"time"
)

func TestSentMessagesAreArchivedWithTheirRemoteIdentity(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	message := StoredMessage{ID: "remote-fixture-id", ChatJID: testChat, Sender: "15550000001", Content: "synthetic-send", Timestamp: time.Now(), IsFromMe: true}
	if err := archiveSentMessage(store, message, "Self"); err != nil {
		t.Fatal(err)
	}
	var content string
	var isFromMe bool
	if err := store.db.QueryRow("SELECT content,is_from_me FROM messages WHERE id=? AND chat_jid=?", message.ID, testChat).Scan(&content, &isFromMe); err != nil || content != message.Content || !isFromMe {
		t.Fatalf("outgoing message missing: %v", err)
	}
}

func TestChatActivityUsesInstantsAcrossTimezones(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	first := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	later := time.Date(2026, 12, 9, 8, 0, 0, 0, time.FixedZone("UTC-5", -5*3600))
	for _, timestamp := range []time.Time{first, later, first} {
		if err := store.StoreChat(testChat, "Self", timestamp); err != nil {
			t.Fatal(err)
		}
	}
	var stored time.Time
	if err := store.db.QueryRow("SELECT last_message_time FROM chats WHERE jid=?", testChat).Scan(&stored); err != nil || !stored.Equal(later) {
		t.Fatalf("activity moved backwards: %v, error=%v", stored, err)
	}
}
