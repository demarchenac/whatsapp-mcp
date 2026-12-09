package main

import (
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"time"
)

func handleHistorySync(client *whatsmeow.Client, store *MessageStore, history *events.HistorySync, logger waLog.Logger) {
	if history == nil || history.Data == nil {
		return
	}
	for _, conversation := range history.Data.GetConversations() {
		storeConversation(client, store, conversation, logger)
	}
}

func storeConversation(client *whatsmeow.Client, store *MessageStore, conversation *waHistorySync.Conversation, logger waLog.Logger) {
	chat, err := types.ParseJID(conversation.GetID())
	if err != nil {
		return
	}
	chat = resolveChatJID(client, chat)
	if !store.ShouldStoreChat(chat.String()) {
		return
	}
	name := GetChatName(client, store, ChatNameRequest{Chat: chat, Conversation: conversation})
	if err := store.StoreChat(chat.String(), name, time.Unix(int64(conversation.GetConversationTimestamp()), 0)); err != nil {
		logger.Warnf("Cannot store history chat")
		return
	}
	for _, entry := range conversation.GetMessages() {
		message, err := client.ParseWebMessage(chat, entry.GetMessage())
		if err != nil {
			logger.Warnf("Cannot parse a history message")
			continue
		}
		handleMessage(client, store, message, logger)
	}
}
