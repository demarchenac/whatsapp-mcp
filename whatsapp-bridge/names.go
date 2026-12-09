package main

import (
	"context"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"time"
)

type ChatNameRequest struct {
	Chat         types.JID
	Conversation any
}

func conversationName(conversation any) string {
	if named, hasName := conversation.(interface{ GetDisplayName() string }); hasName && named.GetDisplayName() != "" {
		return named.GetDisplayName()
	}
	if named, hasName := conversation.(interface{ GetName() string }); hasName {
		return named.GetName()
	}
	return ""
}

func GetChatName(client *whatsmeow.Client, store *MessageStore, request ChatNameRequest) string {
	var existing string
	if err := store.db.QueryRow("SELECT name FROM chats WHERE jid=?", request.Chat.String()).Scan(&existing); err == nil && existing != "" {
		return existing
	}
	if name := conversationName(request.Conversation); name != "" {
		return name
	}
	if client == nil {
		return request.Chat.User
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if request.Chat.Server == types.GroupServer {
		if group, err := client.GetGroupInfo(ctx, request.Chat); err == nil && group.Name != "" {
			return group.Name
		}
		return "Group " + request.Chat.User
	}
	if contact, err := client.Store.Contacts.GetContact(ctx, request.Chat); err == nil && contact.FullName != "" {
		return contact.FullName
	}
	return request.Chat.User
}
