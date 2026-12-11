package main

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestEmptyArchiveUsesSynchronizedReferenceAndKeepsMessageIdentity(t *testing.T) {
	store := listFixture(t)
	calls := 0
	reader := &historyReader{store: store, syncMetadata: func(context.Context) error {
		calls++
		return store.SaveMetadata(metadataSnapshot{Anchors: []types.MessageInfo{fixtureAnchor(testChat)}})
	}}
	reader.requestPage = func(_ context.Context, anchor types.MessageInfo) error {
		if anchor.ID != "sync-message" || anchor.Chat.String() != testChat {
			t.Fatal("invented a history anchor")
		}
		store.StoreChat(testChat, "fixture", time.Now())
		return store.StoreMessage(StoredMessage{ID: "received-real-id", ChatJID: testChat, Content: "Synthetic history", Timestamp: time.Now()})
	}
	result, err := reader.Fetch(context.Background(), testChat)
	if err != nil || result.Status != "imported" || result.Source != "sync_metadata" || result.Imported != 1 || calls != 1 {
		t.Fatalf("history bootstrap failed: %+v %v", result, err)
	}
	anchor, source, err := reader.Anchor(context.Background(), testChat)
	if err != nil || source != "archive" || anchor.ID != "received-real-id" || calls != 1 {
		t.Fatal("did not prefer the real archive afterward")
	}
}

func TestMissingReferenceOfflinePhoneAndRevocationAreDistinct(t *testing.T) {
	store := listFixture(t)
	store.SaveMetadata(snapshotFixture())
	requests := 0
	reader := &historyReader{store: store, syncMetadata: func(context.Context) error { return fmt.Errorf("unexpected refresh") }, requestPage: func(context.Context, types.MessageInfo) error { requests++; return context.DeadlineExceeded }}
	result, err := reader.Fetch(context.Background(), testChat)
	if err != nil || result.Status != "no_reference" || requests != 0 {
		t.Fatal("missing reference triggered a request")
	}
	result, err = reader.Fetch(context.Background(), listChat)
	if err != nil || result.Status != "phone_unavailable" || requests != 1 {
		t.Fatal("phone failure was hidden")
	}
	if _, err = reader.Fetch(context.Background(), hiddenChat); err == nil || requests != 1 {
		t.Fatal("unauthorized chat reached phone")
	}
	reader.requestPage = func(context.Context, types.MessageInfo) error { return store.SaveMetadata(metadataSnapshot{}) }
	if _, err = reader.Fetch(context.Background(), listChat); err == nil {
		t.Fatal("revocation during retrieval was ignored")
	}
}

func TestHistoryRequestsAreSerialized(t *testing.T) {
	store := listFixture(t)
	store.SaveMetadata(snapshotFixture())
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	reader := &historyReader{store: store, requestPage: func(context.Context, types.MessageInfo) error { calls.Add(1); close(entered); <-release; return nil }}
	finished := make(chan struct{})
	go func() { defer close(finished); reader.Fetch(context.Background(), listChat) }()
	<-entered
	if _, err := reader.Fetch(context.Background(), listChat); err == nil {
		t.Fatal("concurrent duplicate request accepted")
	}
	close(release)
	<-finished
	if calls.Load() != 1 {
		t.Fatal("duplicate phone request")
	}
}

func TestArchiveFailureIsNotReportedAsAnEmptyPhoneHistory(t *testing.T) {
	store := listFixture(t)
	store.SaveMetadata(metadataSnapshot{Anchors: []types.MessageInfo{fixtureAnchor(testChat)}})
	reader := &historyReader{store: store, requestPage: func(context.Context, types.MessageInfo) error { return store.db.Close() }}
	if _, err := reader.Fetch(context.Background(), testChat); err == nil {
		t.Fatal("archive failure was reported as a valid empty history")
	}
}
