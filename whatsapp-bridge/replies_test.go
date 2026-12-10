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

func TestReplySchemaMigrationPreservesExistingMessages(t *testing.T) {
	config := testConfig(t)
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.StoreChat(testChat, "fixture", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.StoreMessage(StoredMessage{ID: "old", ChatJID: testChat, Content: "existing", Timestamp: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"reply_to_id", "sender_jid"} {
		if _, err := store.db.Exec("ALTER TABLE messages DROP COLUMN " + column); err != nil {
			t.Fatal(err)
		}
	}
	store.Close()
	store, err = NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var content, parent string
	if err := store.db.QueryRow("SELECT content,reply_to_id FROM messages WHERE id='old'").Scan(&content, &parent); err != nil || content != "existing" || parent != "" {
		t.Fatalf("migration lost message: %v", err)
	}
}

func TestQuotedRepliesAreBoundToTheirArchivedChat(t *testing.T) {
	store, err := NewMessageStore(testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	self, _ := types.ParseJID("15550000001@s.whatsapp.net")
	store.StoreChat(testChat, "fixture", time.Now())
	if err := store.StoreMessage(StoredMessage{ID: "original", ChatJID: testChat, Sender: "15550000001", Content: "original link", IsFromMe: true, Timestamp: time.Now()}); err != nil {
		t.Fatal(err)
	}
	context, err := quotedReply(store, testChat, "original", self)
	if err != nil || context.GetStanzaID() != "original" || context.GetParticipant() != self.String() || context.GetQuotedMessage().GetConversation() != "original link" {
		t.Fatalf("invalid quoted context: %v", err)
	}
	for _, parent := range []string{"missing", "bad\nidentity"} {
		if _, err := quotedReply(store, testChat, parent, self); err == nil {
			t.Fatal("invalid quote accepted")
		}
	}
	if _, err := quotedReply(store, "15550000002@s.whatsapp.net", "original", self); err == nil {
		t.Fatal("cross-chat quote accepted")
	}
}

func TestIncomingQuoteContextIsArchivedAndSurvivesHistoryWithoutContext(t *testing.T) {
	store, err := NewMessageStore(testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	jid, _ := types.ParseJID(testChat)
	message := &events.Message{Message: &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("follow-up"), ContextInfo: &waProto.ContextInfo{StanzaID: proto.String("parent")}}}}
	message.Info.Chat, message.Info.Sender = jid, jid
	message.Info.ID, message.Info.Timestamp, message.Info.IsFromMe = "child", time.Now(), true
	handleMessage(nil, store, message, waLog.Noop)
	if err := store.StoreMessage(StoredMessage{ID: "child", ChatJID: testChat, Content: "follow-up", Timestamp: time.Now(), IsFromMe: true}); err != nil {
		t.Fatal(err)
	}
	var parent, sender string
	if err := store.db.QueryRow("SELECT reply_to_id,sender_jid FROM messages WHERE id='child'").Scan(&parent, &sender); err != nil || parent != "parent" || sender != jid.String() {
		t.Fatalf("quote lost: %v", err)
	}
}
