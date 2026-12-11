package main

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const listChat = "15550000003@s.whatsapp.net"
const hiddenChat = "15550000004@s.whatsapp.net"

func listFixture(t *testing.T) *MessageStore {
	t.Helper()
	config := testConfig(t)
	config.AllowedLists = []string{"Test List"}
	config.CanSend = true
	config.SendAllowedChats = []string{testChat}
	store, err := NewMessageStore(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func fixtureAnchor(chat string) types.MessageInfo {
	info := types.MessageInfo{}
	info.Chat, _ = types.ParseJID(chat)
	info.ID, info.Timestamp = "sync-message", time.Now().Add(-time.Hour)
	return info
}

func snapshotFixture() metadataSnapshot {
	return metadataSnapshot{
		Lists:   []listDefinition{{ID: "list", Name: "test list", Kind: "CUSTOM"}, {ID: "hidden", Name: "Other"}},
		Members: []listMembership{{ListID: "list", Chat: listChat, Source: "15550000003@lid", Name: "Synthetic member"}, {ListID: "hidden", Chat: hiddenChat, Source: hiddenChat}},
		Anchors: []types.MessageInfo{fixtureAnchor(listChat), fixtureAnchor(hiddenChat)},
	}
}

func TestListAccessIsScopedReadOnlyAndRevocable(t *testing.T) {
	store := listFixture(t)
	if store.ShouldStoreChat(listChat) {
		t.Fatal("unsynchronized list opened access")
	}
	snapshot := snapshotFixture()
	if err := store.SaveMetadata(snapshot); err != nil {
		t.Fatal(err)
	}
	if !store.ShouldStoreChat(listChat) || !store.ShouldStoreChat("15550000003@lid") || store.ShouldStoreChat(hiddenChat) {
		t.Fatal("list access escaped scope")
	}
	if store.config.CanSendTo(listChat) {
		t.Fatal("list membership enabled sending")
	}
	lists, err := store.ListSummaries()
	if err != nil || len(lists) != 1 || lists[0].MemberCount != 1 {
		t.Fatal("list definitions were not filtered")
	}
	members, err := store.ListMembers("TEST LIST", 50, 0)
	if err != nil || len(members) != 1 || !members[0].HasReference || members[0].MessageCount != 0 {
		t.Fatal("invalid member metadata")
	}
	if _, err = store.ListMembers("Other", 50, 0); err == nil {
		t.Fatal("unapproved list metadata exposed")
	}
	store.StoreChat(listChat, "fixture", time.Now())
	store.StoreMessage(StoredMessage{ID: "history", ChatJID: listChat, Content: "existing", Timestamp: time.Now()})
	snapshot.Members = nil
	if err = store.SaveMetadata(snapshot); err != nil {
		t.Fatal(err)
	}
	if store.ShouldStoreChat(listChat) {
		t.Fatal("removed membership retained access")
	}
	var count int
	store.db.QueryRow("SELECT COUNT(*) FROM messages WHERE chat_jid=?", listChat).Scan(&count)
	if count != 1 {
		t.Fatal("revocation deleted the archive")
	}
	if _, err = store.MetadataAnchor(listChat); err == nil {
		t.Fatal("revoked history reference exposed")
	}
}

func TestDeletedRenamedAndColdListsFailClosed(t *testing.T) {
	store := listFixture(t)
	snapshot := snapshotFixture()
	if err := store.SaveMetadata(snapshot); err != nil {
		t.Fatal(err)
	}
	store.metadataReady.Store(false)
	if store.ShouldStoreChat(listChat) {
		t.Fatal("cold metadata cache authorized a list")
	}
	if !store.ShouldStoreChat(testChat) {
		t.Fatal("cold cache revoked static access")
	}
	snapshot.Lists[0].Name = "renamed"
	if err := store.SaveMetadata(snapshot); err != nil {
		t.Fatal(err)
	}
	if store.ShouldStoreChat(listChat) {
		t.Fatal("renamed list retained access")
	}
	snapshot.Lists[0].Name = "test list"
	snapshot.Lists[0].Deleted = true
	if err := store.SaveMetadata(snapshot); err != nil {
		t.Fatal(err)
	}
	if store.ShouldStoreChat(listChat) {
		t.Fatal("deleted list retained access")
	}
}

func TestMetadataEventsSupplyRealAnchorsWithoutAnArchivedMessage(t *testing.T) {
	store := listFixture(t)
	metadata := newMetadataController(nil, store)
	jid, _ := types.ParseJID(listChat)
	metadata.Handle(&events.LabelAssociationChat{LabelID: "list", JID: jid, Action: &waSyncAction.LabelAssociationAction{Labeled: proto.Bool(true)}})
	metadata.Handle(&events.LabelEdit{LabelID: "list", Action: &waSyncAction.LabelEditAction{Name: proto.String("Test List")}})
	metadata.Handle(&events.MarkChatAsRead{JID: jid, Action: &waSyncAction.MarkChatAsReadAction{MessageRange: &waSyncAction.SyncActionMessageRange{LastMessageTimestamp: proto.Int64(1797000000), Messages: []*waSyncAction.SyncActionMessage{{Key: &waCommon.MessageKey{ID: proto.String("reference"), FromMe: proto.Bool(false)}}}}}})
	metadata.initialized = true
	metadata.Reconcile()
	anchor, err := store.MetadataAnchor(listChat)
	if err != nil || anchor.ID != "reference" || anchor.Timestamp.Unix() != 1797000000 || anchor.IsFromMe {
		t.Fatalf("missing synchronized reference: %v", err)
	}
	metadata.Handle(&events.LabelAssociationChat{LabelID: "list", JID: jid, Action: &waSyncAction.LabelAssociationAction{Labeled: proto.Bool(false)}})
	if store.ShouldStoreChat(listChat) {
		t.Fatal("live removal did not revoke access")
	}
}
