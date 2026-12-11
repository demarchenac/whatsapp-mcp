package main

import (
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

func TestIncomingMessagesRespectPolicyWithoutNetwork(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, chat := range []string{testChat, "15550000002@s.whatsapp.net"} {
		jid, _ := types.ParseJID(chat)
		message := &events.Message{Message: &waProto.Message{Conversation: proto.String("synthetic-content")}}
		message.Info.Chat, message.Info.Sender = jid, jid
		message.Info.ID, message.Info.Timestamp = "fixture", time.Now()
		handleMessage(nil, store, message, waLog.Noop)
	}
	var count int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&count); err != nil || count != 1 {
		t.Fatalf("stored=%d error=%v", count, err)
	}
	var content string
	if err := store.db.QueryRow("SELECT content FROM messages WHERE chat_jid=?", testChat).Scan(&content); err != nil || content != "synthetic-content" {
		t.Fatal("allowed message lost")
	}
	for _, pattern := range []string{"messages.db*", "whatsapp.db*"} {
		assertPrivateFiles(t, config.StoreDir, pattern)
	}
}

func TestWrappedTextAndNilMessages(t *testing.T) {
	if extractTextContent(nil) != "" {
		t.Fatal("nil message produced content")
	}
	wrapped := &waProto.Message{EphemeralMessage: &waProto.FutureProofMessage{Message: &waProto.Message{Conversation: proto.String("wrapped")}}}
	if extractTextContent(wrapped) != "wrapped" {
		t.Fatal("wrapped text lost")
	}
}
