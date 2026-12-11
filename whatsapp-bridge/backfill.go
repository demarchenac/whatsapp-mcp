package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type BackfillOptions struct {
	Chat, Since string
}

func oldestMessage(store *MessageStore, chat string) (types.MessageInfo, error) {
	var message types.MessageInfo
	err := store.db.QueryRow(`SELECT id,timestamp,is_from_me FROM messages
WHERE chat_jid=? ORDER BY julianday(timestamp),rowid LIMIT 1`, chat).
		Scan(&message.ID, &message.Timestamp, &message.IsFromMe)
	if err != nil {
		return message, err
	}
	message.Chat, err = types.ParseJID(chat)
	return message, err
}

func validateBackfill(config Config, options BackfillOptions) (string, time.Time, error) {
	chat, err := normalizeChat(options.Chat)
	if err != nil || !config.Allows(chat) {
		return "", time.Time{}, fmt.Errorf("backfill requires an allowed chat")
	}
	since, err := time.Parse(time.RFC3339, options.Since)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("backfill-since must be RFC3339")
	}
	return chat, since, nil
}

func backfillHistory(ctx context.Context, client *whatsmeow.Client, store *MessageStore, options BackfillOptions) error {
	chat, since, err := validateBackfill(store.config, options)
	if err != nil {
		return err
	}
	for page := 0; page < 40; page++ {
		oldest, err := oldestMessage(store, chat)
		if err == sql.ErrNoRows {
			return fmt.Errorf("history needs an archived message as an anchor; wait for an incoming or outgoing message to sync")
		}
		if err != nil {
			return fmt.Errorf("cannot read the history anchor")
		}
		if !oldest.Timestamp.After(since) {
			fmt.Println("History import reached the requested date")
			return nil
		}
		if err := requestHistoryPage(ctx, client, store, oldest); err != nil {
			return err
		}
		updated, err := oldestMessage(store, chat)
		if err != nil || updated.ID == oldest.ID {
			fmt.Println("Primary device returned no older messages")
			return nil
		}
	}
	return fmt.Errorf("history page limit reached; rerun to continue")
}

func requestHistoryPage(parent context.Context, client *whatsmeow.Client, store *MessageStore, anchor types.MessageInfo) error {
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	completed := make(chan struct{}, 1)
	handler := client.AddEventHandler(func(event any) {
		history, hasHistory := event.(*events.HistorySync)
		if !hasHistory || history.Data == nil {
			return
		}
		for _, conversation := range history.Data.GetConversations() {
			if conversation.GetID() != anchor.Chat.String() {
				continue
			}
			storeConversation(client, store, conversation, waLog.Noop)
			select {
			case completed <- struct{}{}:
			default:
			}
		}
	})
	defer client.RemoveEventHandler(handler)
	if _, err := client.SendPeerMessage(ctx, client.BuildHistorySyncRequest(&anchor, 50)); err != nil {
		return fmt.Errorf("primary-device history request failed")
	}
	select {
	case <-completed:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("primary-device history response timed out")
	}
}
