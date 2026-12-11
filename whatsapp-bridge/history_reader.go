package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go.mau.fi/whatsmeow/types"
	"sync"
)

type historyResult struct {
	Status   string `json:"status"`
	Source   string `json:"source"`
	Imported int    `json:"imported_messages"`
}
type historyReader struct {
	store        *MessageStore
	syncMetadata func(context.Context) error
	requestPage  func(context.Context, types.MessageInfo) error
	guard        sync.Mutex
}

func (reader *historyReader) Anchor(ctx context.Context, chat string) (types.MessageInfo, string, error) {
	anchor, err := oldestMessage(reader.store, chat)
	if !errors.Is(err, sql.ErrNoRows) {
		return anchor, "archive", err
	}
	if !reader.store.metadataReady.Load() {
		if err := reader.syncMetadata(ctx); err != nil {
			return anchor, "sync_metadata", err
		}
	}
	anchor, err = reader.store.MetadataAnchor(chat)
	return anchor, "sync_metadata", err
}
func (reader *historyReader) Fetch(ctx context.Context, chat string) (historyResult, error) {
	result := historyResult{}
	if !reader.store.ShouldStoreChat(chat) {
		return result, fmt.Errorf("chat is not allowed")
	}
	if !reader.guard.TryLock() {
		return result, fmt.Errorf("history retrieval already running")
	}
	defer reader.guard.Unlock()
	anchor, source, err := reader.Anchor(ctx, chat)
	result.Source = source
	if errors.Is(err, sql.ErrNoRows) {
		result.Status = "no_reference"
		return result, nil
	}
	if err != nil {
		return result, err
	}
	before, err := reader.count(chat)
	if err != nil {
		return result, err
	}
	requestErr := reader.requestPage(ctx, anchor)
	if !reader.store.ShouldStoreChat(chat) {
		return result, fmt.Errorf("chat access was revoked")
	}
	after, err := reader.count(chat)
	if err != nil {
		return result, err
	}
	result.Imported = after - before
	switch {
	case result.Imported > 0:
		result.Status = "imported"
	case requestErr != nil:
		result.Status = "phone_unavailable"
	default:
		result.Status = "no_older_messages"
	}
	return result, nil
}
func (reader *historyReader) count(chat string) (int, error) {
	var count int
	err := reader.store.db.QueryRow("SELECT COUNT(*) FROM messages WHERE chat_jid=?", chat).Scan(&count)
	return count, err
}
