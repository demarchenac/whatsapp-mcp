package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type metadataController struct {
	client      *whatsmeow.Client
	store       *MessageStore
	guard       sync.Mutex
	syncing     sync.Mutex
	loading     bool
	initialized bool
	lastAttempt time.Time
	lists       map[string]listDefinition
	members     map[string]map[string]bool
	anchors     map[string]types.MessageInfo
}

func newMetadataController(client *whatsmeow.Client, store *MessageStore) *metadataController {
	return &metadataController{client: client, store: store, lists: map[string]listDefinition{}, members: map[string]map[string]bool{}, anchors: map[string]types.MessageInfo{}}
}

func (metadata *metadataController) Handle(event any) {
	metadata.guard.Lock()
	defer metadata.guard.Unlock()
	switch value := event.(type) {
	case *events.LabelEdit:
		metadata.lists[value.LabelID] = listDefinition{value.LabelID, value.Action.GetName(), value.Action.GetType().String(), value.Action.GetDeleted()}
	case *events.LabelAssociationChat:
		if metadata.members[value.LabelID] == nil {
			metadata.members[value.LabelID] = map[string]bool{}
		}
		metadata.members[value.LabelID][value.JID.ToNonAD().String()] = value.Action.GetLabeled()
	case *events.MarkChatAsRead:
		metadata.rememberRange(value.JID, value.Action.GetMessageRange())
	case *events.Archive:
		metadata.rememberRange(value.JID, value.Action.GetMessageRange())
	default:
		return
	}
	if metadata.initialized && !metadata.loading {
		if metadata.persist() != nil {
			metadata.store.metadataReady.Store(false)
		}
	}
}

func (metadata *metadataController) Reconcile() {
	metadata.guard.Lock()
	defer metadata.guard.Unlock()
	if metadata.initialized && !metadata.loading {
		if metadata.persist() != nil {
			metadata.store.metadataReady.Store(false)
		}
	}
}

func (metadata *metadataController) rememberRange(chat types.JID, messages *waSyncAction.SyncActionMessageRange) {
	identity := chat.ToNonAD().String()
	for _, message := range messages.GetMessages() {
		key, timestamp := message.GetKey(), message.GetTimestamp()
		if timestamp == 0 {
			timestamp = messages.GetLastMessageTimestamp()
		}
		if !validReplyID(key.GetID()) || timestamp <= 0 {
			continue
		}
		previous, exists := metadata.anchors[identity]
		if exists && previous.Timestamp.Unix() >= timestamp {
			continue
		}
		anchor := types.MessageInfo{}
		anchor.Chat, anchor.ID, anchor.IsFromMe, anchor.Timestamp = chat.ToNonAD(), key.GetID(), key.GetFromMe(), time.Unix(timestamp, 0)
		metadata.anchors[identity] = anchor
	}
}

func (metadata *metadataController) persist() error {
	snapshot := metadataSnapshot{}
	authorized := map[string]bool{}
	for _, list := range metadata.lists {
		if list.Deleted || !metadata.store.config.AllowsList(list.Name) {
			continue
		}
		snapshot.Lists = append(snapshot.Lists, list)
		for source, included := range metadata.members[list.ID] {
			if !included {
				continue
			}
			jid, err := types.ParseJID(source)
			if err != nil {
				continue
			}
			canonical := resolveChatJID(metadata.client, jid)
			name := metadata.contactName(canonical)
			snapshot.Members = append(snapshot.Members, listMembership{list.ID, canonical.String(), source, name})
			authorized[canonical.String()] = true
		}
	}
	for _, anchor := range metadata.anchors {
		anchor.Chat = resolveChatJID(metadata.client, anchor.Chat)
		if metadata.store.config.Allows(anchor.Chat.String()) || authorized[anchor.Chat.String()] {
			snapshot.Anchors = append(snapshot.Anchors, anchor)
		}
	}
	return metadata.store.SaveMetadata(snapshot)
}

func (metadata *metadataController) contactName(chat types.JID) string {
	if metadata.client == nil || metadata.client.Store == nil || metadata.client.Store.Contacts == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	contact, _ := metadata.client.Store.Contacts.GetContact(ctx, chat)
	for _, name := range []string{contact.FullName, contact.FirstName, contact.PushName, contact.BusinessName} {
		if name != "" {
			return name
		}
	}
	return ""
}

func (metadata *metadataController) Sync(parent context.Context) error {
	if !metadata.syncing.TryLock() {
		return fmt.Errorf("metadata synchronization already running")
	}
	defer metadata.syncing.Unlock()
	if time.Since(metadata.lastAttempt) < 10*time.Second {
		if metadata.store.metadataReady.Load() {
			return nil
		}
		return fmt.Errorf("metadata synchronization temporarily unavailable")
	}
	metadata.lastAttempt = time.Now()
	metadata.guard.Lock()
	metadata.loading = true
	metadata.lists, metadata.members, metadata.anchors = map[string]listDefinition{}, map[string]map[string]bool{}, map[string]types.MessageInfo{}
	metadata.store.metadataReady.Store(false)
	metadata.guard.Unlock()
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	var syncErr error
	for _, collection := range []appstate.WAPatchName{appstate.WAPatchRegular, appstate.WAPatchRegularLow} {
		if syncErr = metadata.client.FetchAppState(ctx, collection, true, false); syncErr != nil {
			break
		}
	}
	metadata.guard.Lock()
	defer metadata.guard.Unlock()
	metadata.loading = false
	if syncErr != nil {
		metadata.initialized = false
		return fmt.Errorf("metadata synchronization failed")
	}
	metadata.initialized = true
	return metadata.persist()
}
