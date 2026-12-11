package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

func main() {
	shouldInitialize := flag.Bool("init", false, "Create private config.json without connecting")
	shouldCheck := flag.Bool("check", false, "Validate configuration without connecting")
	historyChat := flag.String("backfill-chat", "", "Import older history for one allowed chat, then exit")
	historySince := flag.String("backfill-since", "", "RFC3339 lower bound for history import")
	flag.Parse()
	config, err := loadConfig()
	if err == nil && *shouldInitialize {
		err = initializeConfig(config)
		if err == nil {
			fmt.Println(filepath.Join(config.StoreDir, "config.json"))
			return
		}
	}
	if err == nil && len(config.AllowedChats) == 0 && len(config.AllowedLists) == 0 {
		err = fmt.Errorf("configure allowed_chats or allowed_lists in %s before connecting", filepath.Join(config.StoreDir, "config.json"))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *shouldCheck {
		if _, err := loadAPIToken(config.StoreDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Configuration valid: %d allowed chats, read-only=%t\n", len(config.AllowedChats), !config.CanSend)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	backfill := BackfillOptions{Chat: *historyChat, Since: *historySince}
	if err := runBridge(ctx, config, backfill); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runBridge(ctx context.Context, config Config, backfill BackfillOptions) error {
	token, err := loadAPIToken(config.StoreDir)
	if err != nil {
		return err
	}
	databaseURL := &url.URL{Scheme: "file", Path: filepath.Join(config.StoreDir, "whatsapp.db")}
	databaseURL.RawQuery = "_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000"
	logger := waLog.Stdout("Bridge", "WARN", false)
	container, err := sqlstore.New(ctx, "sqlite3", databaseURL.String(), waLog.Noop)
	if err != nil {
		return err
	}
	defer container.Close()
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return err
	}
	if device == nil {
		device = container.NewDevice()
	}
	client := whatsmeow.NewClient(device, waLog.Noop)
	client.EmitAppStateEventsOnFullSync = true
	store, err := NewMessageStore(config)
	if err != nil {
		return err
	}
	defer func() { client.Disconnect(); store.Close() }()
	metadata := newMetadataController(client, store)
	store.metadata = metadata
	store.history = &historyReader{store: store, syncMetadata: metadata.Sync, requestPage: func(ctx context.Context, anchor types.MessageInfo) error {
		return requestHistoryPage(ctx, client, store, anchor)
	}}
	client.AddEventHandler(func(event any) {
		metadata.Handle(event)
		switch value := event.(type) {
		case *events.Message:
			if store.ShouldStoreChat(value.Info.Chat.ToNonAD().String()) && !store.ShouldStoreChat(resolveChatJID(client, value.Info.Chat).String()) {
				metadata.Reconcile()
			}
			handleMessage(client, store, value, logger)
		case *events.HistorySync:
			metadata.Reconcile()
			handleHistorySync(client, store, value, logger)
		case *events.LoggedOut:
			logger.Warnf("Device logged out; restart to pair again")
		}
	})
	server := newBridgeServer(client, store, config, token)
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("cannot bind local API: %w", err)
	}
	failures := make(chan error, 1)
	go func() { failures <- server.Serve(listener) }()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if err := connectWhatsApp(ctx, client, config.StoreDir); err != nil {
		return err
	}
	fmt.Printf("Connected. Local API: %s. Read-only: %t\n", server.Addr, !config.CanSend)
	if len(config.AllowedLists) > 0 {
		if err := metadata.Sync(ctx); err != nil {
			logger.Warnf("List metadata synchronization unavailable")
		}
	}
	if backfill.Chat != "" || backfill.Since != "" {
		return backfillHistory(ctx, client, store, backfill)
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-failures:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
