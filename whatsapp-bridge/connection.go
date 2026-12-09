package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mdp/qrterminal"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func connectWhatsApp(ctx context.Context, client *whatsmeow.Client, directory string) error {
	defer os.Remove(filepath.Join(directory, "pairing-qr.png"))
	if client.Store.ID != nil {
		if err := client.ConnectContext(ctx); err != nil {
			return err
		}
		return waitForConnection(ctx, client)
	}
	pairing, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	codes, err := client.GetQRChannel(pairing)
	if err != nil {
		return err
	}
	if err := client.ConnectContext(ctx); err != nil {
		return err
	}
	for {
		select {
		case <-pairing.Done():
			return pairing.Err()
		case event, hasEvent := <-codes:
			if !hasEvent {
				return fmt.Errorf("pairing ended before authentication")
			}
			switch event.Event {
			case "code":
				if err := writePairingQR(directory, event.Code); err != nil {
					return err
				}
				fmt.Fprintln(os.Stderr, "Scan with WhatsApp > Linked devices:")
				qrterminal.GenerateHalfBlock(event.Code, qrterminal.L, os.Stderr)
			case "success":
				return waitForConnection(pairing, client)
			case "timeout", "error", "err-unexpected-state", "err-client-outdated", "err-scanned-without-multidevice":
				return fmt.Errorf("pairing failed: %s", event.Event)
			}
		}
	}
}

func waitForConnection(ctx context.Context, client *whatsmeow.Client) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for !client.IsConnected() || !client.IsLoggedIn() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return nil
}

func resolveChatJID(client *whatsmeow.Client, chat types.JID) types.JID {
	if chat.Server != types.HiddenUserServer || client == nil || client.Store.LIDs == nil {
		return chat.ToNonAD()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	phone, err := client.Store.LIDs.GetPNForLID(ctx, chat)
	if err != nil || phone.IsEmpty() {
		return chat.ToNonAD()
	}
	return phone.ToNonAD()
}
