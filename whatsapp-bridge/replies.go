package main

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func validReplyID(id string) bool {
	return id != "" && len(id) <= 256 && strings.IndexFunc(id, func(value rune) bool {
		return unicode.IsControl(value) || unicode.IsSpace(value)
	}) == -1
}

func extractReplyToID(message *waProto.Message) string {
	message = events.UnwrapMessage(message)
	if message == nil {
		return ""
	}
	contexts := []*waProto.ContextInfo{
		message.GetExtendedTextMessage().GetContextInfo(), message.GetImageMessage().GetContextInfo(),
		message.GetVideoMessage().GetContextInfo(), message.GetDocumentMessage().GetContextInfo(),
		message.GetAudioMessage().GetContextInfo(), message.GetStickerMessage().GetContextInfo(),
		message.GetButtonsResponseMessage().GetContextInfo(), message.GetListResponseMessage().GetContextInfo(),
	}
	for _, context := range contexts {
		if validReplyID(context.GetStanzaID()) {
			return context.GetStanzaID()
		}
	}
	return ""
}

func migrateReplyColumns(database *sql.DB) error {
	for _, column := range []string{"reply_to_id", "sender_jid"} {
		if hasMessageColumn(database, column) {
			continue
		}
		if _, err := database.Exec("ALTER TABLE messages ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''"); err != nil && !hasMessageColumn(database, column) {
			return fmt.Errorf("cannot migrate message reply context")
		}
	}
	return nil
}

func hasMessageColumn(database *sql.DB, column string) bool {
	rows, err := database.Query("PRAGMA table_info(messages)")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var index, required, primary int
		var name, kind string
		var defaultValue any
		if rows.Scan(&index, &name, &kind, &required, &defaultValue, &primary) == nil && name == column {
			return true
		}
	}
	return false
}

func quotedReply(store *MessageStore, chat, parentID string, ownJID types.JID) (*waProto.ContextInfo, error) {
	if !store.ShouldStoreChat(chat) || !validReplyID(parentID) {
		return nil, fmt.Errorf("reply target is not allowed")
	}
	var content, sender, senderJID string
	var fromMe bool
	err := store.db.QueryRow("SELECT content,sender,sender_jid,is_from_me FROM messages WHERE id=? AND chat_jid=?", parentID, chat).
		Scan(&content, &sender, &senderJID, &fromMe)
	if err != nil {
		return nil, fmt.Errorf("reply target is not archived in this chat")
	}
	if senderJID == "" && fromMe {
		senderJID = ownJID.ToNonAD().String()
	}
	if senderJID == "" {
		senderJID, err = normalizeChat(sender)
		if err != nil {
			return nil, fmt.Errorf("reply author is unavailable")
		}
	}
	return &waProto.ContextInfo{
		StanzaID: proto.String(parentID), Participant: proto.String(senderJID),
		RemoteJID: proto.String(chat), QuotedMessage: &waProto.Message{Conversation: proto.String(content)},
	}, nil
}
