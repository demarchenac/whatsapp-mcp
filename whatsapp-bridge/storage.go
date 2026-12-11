package main

import (
	"database/sql"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"time"
)

type MessageStore struct {
	db            *sql.DB
	config        Config
	metadataReady atomic.Bool
	history       *historyReader
	metadata      *metadataController
}

func NewMessageStore(config Config) (*MessageStore, error) {
	if err := prepareStore(config.StoreDir); err != nil {
		return nil, err
	}
	databaseURL := &url.URL{Scheme: "file", Path: filepath.Join(config.StoreDir, "messages.db")}
	databaseURL.RawQuery = "_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000"
	db, err := sql.Open("sqlite3", databaseURL.String())
	if err != nil {
		return nil, fmt.Errorf("failed to open message database: %v", err)
	}

	db.SetMaxOpenConns(1)

	// Create tables if they don't exist
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS chats (
			jid TEXT PRIMARY KEY,
			name TEXT,
			last_message_time TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS messages (
			id TEXT,
			chat_jid TEXT,
			sender TEXT,
			content TEXT,
			timestamp TIMESTAMP,
			is_from_me BOOLEAN,
			media_type TEXT,
			filename TEXT,
			url TEXT,
			media_key BLOB,
			file_sha256 BLOB,
			file_enc_sha256 BLOB,
			file_length INTEGER,
			PRIMARY KEY (id, chat_jid),
			FOREIGN KEY (chat_jid) REFERENCES chats(jid)
		);

		CREATE INDEX IF NOT EXISTS messages_by_chat_time ON messages(chat_jid,timestamp);
 CREATE INDEX IF NOT EXISTS messages_by_sender_time ON messages(sender,timestamp);
	`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create tables: %v", err)
	}
	if err := migrateReplyColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(metadataSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("cannot create metadata tables")
	}

	return &MessageStore{db: db, config: config}, nil
}

func (store *MessageStore) Close() error {
	return store.db.Close()
}

func (store *MessageStore) StoreChat(jid, name string, lastMessageTime time.Time) error {
	if !store.ShouldStoreChat(jid) {
		return nil
	}
	_, err := store.db.Exec(
		`INSERT INTO chats (jid, name, last_message_time) VALUES (?, ?, ?)
 ON CONFLICT(jid) DO UPDATE SET name = excluded.name,
		last_message_time = CASE WHEN chats.last_message_time IS NULL
		OR julianday(excluded.last_message_time) > julianday(chats.last_message_time)
		THEN excluded.last_message_time ELSE chats.last_message_time END`,
		jid, name, lastMessageTime,
	)
	return err
}

type StoredMessage struct {
	ID, ChatJID, Sender, Content          string
	Timestamp                             time.Time
	IsFromMe                              bool
	MediaType, Filename, URL              string
	MediaKey, FileSHA256, EncryptedSHA256 []byte
	FileLength                            uint64
	ReplyToID, SenderJID                  string
}

func (store *MessageStore) StoreMessage(message StoredMessage) error {
	if !store.ShouldStoreChat(message.ChatJID) || (message.Content == "" && message.MediaType == "") {
		return nil
	}
	_, err := store.db.Exec(`INSERT OR REPLACE INTO messages
 (id,chat_jid,sender,content,timestamp,is_from_me,media_type,filename,url,media_key,file_sha256,file_enc_sha256,file_length,reply_to_id,sender_jid)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,COALESCE(NULLIF(?,''),(SELECT reply_to_id FROM messages WHERE id=? AND chat_jid=?),''),COALESCE(NULLIF(?,''),(SELECT sender_jid FROM messages WHERE id=? AND chat_jid=?),''))`, message.ID, message.ChatJID, message.Sender, message.Content, message.Timestamp, message.IsFromMe, message.MediaType, message.Filename, message.URL, message.MediaKey, message.FileSHA256, message.EncryptedSHA256, message.FileLength, message.ReplyToID, message.ID, message.ChatJID, message.SenderJID, message.ID, message.ChatJID)
	return err
}

func (store *MessageStore) ShouldStoreChat(chat string) bool {
	if store.config.Allows(chat) {
		return true
	}
	for _, allowed := range store.ReadableChats() {
		if chat == allowed {
			return true
		}
	}
	return false
}
