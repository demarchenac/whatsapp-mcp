package main

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"go.mau.fi/whatsmeow/types"
)

const metadataSchema = `
CREATE TABLE IF NOT EXISTS chat_lists(id TEXT PRIMARY KEY,name TEXT NOT NULL,kind TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS chat_list_members(
 list_id TEXT REFERENCES chat_lists(id) ON DELETE CASCADE,chat_jid TEXT NOT NULL,
 source_jid TEXT NOT NULL,name TEXT NOT NULL,PRIMARY KEY(list_id,chat_jid));
CREATE TABLE IF NOT EXISTS history_anchors(
 chat_jid TEXT PRIMARY KEY,message_id TEXT NOT NULL,timestamp TIMESTAMP NOT NULL,from_me BOOLEAN NOT NULL);
`

type listDefinition struct {
	ID, Name, Kind string
	Deleted        bool
}
type listMembership struct{ ListID, Chat, Source, Name string }
type metadataSnapshot struct {
	Lists   []listDefinition
	Members []listMembership
	Anchors []types.MessageInfo
}
type listSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	MemberCount int    `json:"member_count"`
}
type listMember struct {
	JID          string `json:"jid"`
	Name         string `json:"name"`
	HasReference bool   `json:"has_history_reference"`
	MessageCount int    `json:"message_count"`
}

func validListName(name string) bool {
	return len(strings.TrimSpace(name)) > 0 && len(name) <= 256 && strings.IndexFunc(name, unicode.IsControl) < 0
}
func (config Config) AllowsList(name string) bool {
	for _, allowed := range config.AllowedLists {
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(allowed)) {
			return true
		}
	}
	return false
}

func (store *MessageStore) ReadableChats() []string {
	chats := map[string]bool{}
	for _, chat := range store.config.AllowedChats {
		chats[chat] = true
	}
	if store.metadataReady.Load() && len(store.config.AllowedLists) > 0 {
		for _, chat := range store.readableListChats() {
			chats[chat] = true
		}
	}
	result := make([]string, 0, len(chats))
	for chat := range chats {
		result = append(result, chat)
	}
	sort.Strings(result)
	return result
}

func (store *MessageStore) readableListChats() []string {
	rows, err := store.db.Query("SELECT l.name,m.chat_jid,m.source_jid FROM chat_list_members m JOIN chat_lists l ON l.id=m.list_id")
	if err != nil {
		return nil
	}
	defer rows.Close()
	chats := []string{}
	for rows.Next() {
		var name, chat, source string
		if rows.Scan(&name, &chat, &source) == nil && store.config.AllowsList(name) {
			chats = append(chats, chat, source)
		}
	}
	return chats
}

func (store *MessageStore) SaveMetadata(snapshot metadataSnapshot) error {
	transaction, err := store.db.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	if _, err = transaction.Exec("DELETE FROM chat_list_members; DELETE FROM chat_lists; DELETE FROM history_anchors"); err != nil {
		return err
	}
	lists, readable := map[string]bool{}, map[string]bool{}
	for _, chat := range store.config.AllowedChats {
		readable[chat] = true
	}
	for _, list := range snapshot.Lists {
		if list.Deleted || !validListName(list.Name) || !store.config.AllowsList(list.Name) {
			continue
		}
		if _, err = transaction.Exec("INSERT INTO chat_lists VALUES(?,?,?)", list.ID, list.Name, list.Kind); err != nil {
			return err
		}
		lists[list.ID] = true
	}
	for _, member := range snapshot.Members {
		chat, chatErr := normalizeChat(member.Chat)
		source, sourceErr := normalizeChat(member.Source)
		if !lists[member.ListID] || chatErr != nil || sourceErr != nil {
			continue
		}
		if _, err = transaction.Exec("INSERT OR REPLACE INTO chat_list_members VALUES(?,?,?,?)", member.ListID, chat, source, member.Name); err != nil {
			return err
		}
		readable[chat], readable[source] = true, true
	}
	for _, anchor := range snapshot.Anchors {
		chat := anchor.Chat.ToNonAD().String()
		if !readable[chat] || !validReplyID(anchor.ID) || anchor.Timestamp.Unix() <= 0 {
			continue
		}
		if _, err = transaction.Exec("INSERT INTO history_anchors VALUES(?,?,?,?) ON CONFLICT(chat_jid) DO UPDATE SET message_id=excluded.message_id,timestamp=excluded.timestamp,from_me=excluded.from_me WHERE julianday(excluded.timestamp)>julianday(history_anchors.timestamp)", chat, anchor.ID, anchor.Timestamp, anchor.IsFromMe); err != nil {
			return err
		}
	}
	if err = transaction.Commit(); err != nil {
		return err
	}
	store.metadataReady.Store(true)
	return nil
}

func (store *MessageStore) ListSummaries() ([]listSummary, error) {
	if len(store.config.AllowedLists) == 0 {
		return []listSummary{}, nil
	}
	if !store.metadataReady.Load() {
		return nil, fmt.Errorf("metadata is not synchronized")
	}
	rows, err := store.db.Query("SELECT l.id,l.name,l.kind,COUNT(m.chat_jid) FROM chat_lists l LEFT JOIN chat_list_members m ON m.list_id=l.id GROUP BY l.id ORDER BY l.name,l.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists := []listSummary{}
	for rows.Next() {
		var list listSummary
		if err = rows.Scan(&list.ID, &list.Name, &list.Kind, &list.MemberCount); err != nil {
			return nil, err
		}
		if store.config.AllowsList(list.Name) {
			lists = append(lists, list)
		}
	}
	return lists, rows.Err()
}

func (store *MessageStore) ListMembers(name string, limit, page int) ([]listMember, error) {
	if !store.config.AllowsList(name) || !store.metadataReady.Load() {
		return nil, fmt.Errorf("list is not available")
	}
	if limit < 1 || limit > 100 || page < 0 || page > 1000 {
		return nil, fmt.Errorf("invalid pagination")
	}
	lists, err := store.ListSummaries()
	if err != nil {
		return nil, err
	}
	identity := ""
	for _, list := range lists {
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(list.Name)) {
			identity = list.ID
			break
		}
	}
	if identity == "" {
		return []listMember{}, nil
	}
	rows, err := store.db.Query(`SELECT m.chat_jid,m.name,EXISTS(SELECT 1 FROM history_anchors a WHERE a.chat_jid=m.chat_jid),
 (SELECT COUNT(*) FROM messages x WHERE x.chat_jid=m.chat_jid) FROM chat_list_members m WHERE m.list_id=? ORDER BY m.name,m.chat_jid LIMIT ? OFFSET ?`, identity, limit, page*limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []listMember{}
	for rows.Next() {
		var member listMember
		if err = rows.Scan(&member.JID, &member.Name, &member.HasReference, &member.MessageCount); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (store *MessageStore) MetadataAnchor(chat string) (types.MessageInfo, error) {
	anchor := types.MessageInfo{}
	if !store.metadataReady.Load() || !store.ShouldStoreChat(chat) {
		return anchor, sql.ErrNoRows
	}
	err := store.db.QueryRow("SELECT message_id,timestamp,from_me FROM history_anchors WHERE chat_jid=?", chat).Scan(&anchor.ID, &anchor.Timestamp, &anchor.IsFromMe)
	anchor.Chat, _ = types.ParseJID(chat)
	return anchor, err
}
