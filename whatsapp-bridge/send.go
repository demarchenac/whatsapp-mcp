package main

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
	"mime"
	"path/filepath"
	"strings"
)

type SendMessageResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	MessageID string `json:"message_id,omitempty"`
}

type SendMessageRequest struct {
	Recipient string `json:"recipient"`
	Message   string `json:"message"`
	MediaPath string `json:"media_path,omitempty"`
	MessageID string `json:"message_id,omitempty"`
	ReplyToID string `json:"reply_to_id,omitempty"`
	// Interactive reply simulation: when set, the message is sent as a real
	// list/button reply carrying the option id, exactly as tapping it would.
	// reply_type: "list" (default when reply_id is set) or "button".
	ReplyID   string `json:"reply_id,omitempty"`
	ReplyType string `json:"reply_type,omitempty"`
	// Stanza id of the ORIGINAL interactive message being replied to. WhatsApp
	// rejects a list/button reply that does not reference a real message (err 479).
	ContextID string `json:"context_id,omitempty"`
}

func sendWhatsAppMessage(ctx context.Context, client *whatsmeow.Client, request SendMessageRequest, store *MessageStore) (bool, string) {
	config := store.config
	if !config.CanSend || !config.Allows(request.Recipient) {
		return false, "Sending is not allowed"
	}
	recipient, message, mediaPath := request.Recipient, request.Message, request.MediaPath
	replyID, replyType, contextID := request.ReplyID, request.ReplyType, request.ContextID

	if client == nil || !client.IsConnected() {
		return false, "Not connected to WhatsApp"
	}

	// Create JID for recipient
	var recipientJID types.JID
	var err error

	// Check if recipient is a JID
	isJID := strings.Contains(recipient, "@")

	if isJID {
		// Parse the JID string
		recipientJID, err = types.ParseJID(recipient)
		if err != nil {
			return false, fmt.Sprintf("Error parsing JID: %v", err)
		}
	} else {
		// Create JID from phone number
		recipientJID = types.JID{
			User:   recipient,
			Server: "s.whatsapp.net", // For personal chats
		}
	}

	msg := &waProto.Message{}

	// Check if we have media to send
	if mediaPath != "" {
		// Read media file
		mediaData, err := readOutgoingMedia(config, mediaPath)
		if err != nil {
			return false, fmt.Sprintf("Error reading media file: %v", err)
		}

		// Determine media type and mime type based on file extension
		fileExt := strings.ToLower(mediaPath[strings.LastIndex(mediaPath, ".")+1:])
		var mediaType whatsmeow.MediaType
		var mimeType string

		// Handle different media types
		switch fileExt {
		// Image types
		case "jpg", "jpeg":
			mediaType = whatsmeow.MediaImage
			mimeType = "image/jpeg"
		case "png":
			mediaType = whatsmeow.MediaImage
			mimeType = "image/png"
		case "gif":
			mediaType = whatsmeow.MediaImage
			mimeType = "image/gif"
		case "webp":
			mediaType = whatsmeow.MediaImage
			mimeType = "image/webp"

		// Audio types
		case "ogg":
			mediaType = whatsmeow.MediaAudio
			mimeType = "audio/ogg; codecs=opus"

		// Video types
		case "mp4":
			mediaType = whatsmeow.MediaVideo
			mimeType = "video/mp4"
		case "avi":
			mediaType = whatsmeow.MediaVideo
			mimeType = "video/avi"
		case "mov":
			mediaType = whatsmeow.MediaVideo
			mimeType = "video/quicktime"

		// Document types (for any other file type)
		default:
			mediaType = whatsmeow.MediaDocument
			mimeType = "application/octet-stream"
		}

		var voiceSeconds uint32
		var voiceWaveform []byte
		if mediaType == whatsmeow.MediaAudio {
			var err error
			voiceSeconds, voiceWaveform, err = analyzeOggOpus(mediaData)
			if err != nil {
				return false, "Invalid Ogg Opus voice note"
			}
		}
		// Upload media to WhatsApp servers
		resp, err := client.Upload(ctx, mediaData, mediaType)
		if err != nil {
			return false, fmt.Sprintf("Error uploading media: %v", err)
		}

		// Create the appropriate message type based on media type
		switch mediaType {
		case whatsmeow.MediaImage:
			msg.ImageMessage = &waProto.ImageMessage{
				Caption:       proto.String(message),
				Mimetype:      proto.String(mimeType),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		case whatsmeow.MediaAudio:
			msg.AudioMessage = &waProto.AudioMessage{
				Mimetype:      proto.String(mimeType),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
				Seconds:       proto.Uint32(voiceSeconds),
				PTT:           proto.Bool(true),
				Waveform:      voiceWaveform,
			}
		case whatsmeow.MediaVideo:
			msg.VideoMessage = &waProto.VideoMessage{
				Caption:       proto.String(message),
				Mimetype:      proto.String(mimeType),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		case whatsmeow.MediaDocument:
			if detected := mime.TypeByExtension(filepath.Ext(mediaPath)); detected != "" {
				mimeType = detected
			}
			msg.DocumentMessage = &waProto.DocumentMessage{
				FileName:      proto.String(filepath.Base(mediaPath)),
				Title:         proto.String(mediaPath[strings.LastIndex(mediaPath, "/")+1:]),
				Caption:       proto.String(message),
				Mimetype:      proto.String(mimeType),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		}
	} else if replyID != "" {
		// WhatsApp validates that an interactive reply references the original
		// message; without it the server rejects the stanza (error 479).
		var ctxInfo *waProto.ContextInfo
		if contextID != "" {
			selfJID := client.Store.ID.ToNonAD().String()
			ctxInfo = &waProto.ContextInfo{
				StanzaID:    proto.String(contextID),
				Participant: proto.String(recipientJID.String()),
				RemoteJID:   proto.String(selfJID),
			}
		}
		// Interactive reply: emit the same protobuf a real tap produces, so the
		// receiver gets the option id rather than the rendered label text.
		if replyType == "button" {
			msg.ButtonsResponseMessage = &waProto.ButtonsResponseMessage{
				SelectedButtonID: proto.String(replyID),
				Type:             waProto.ButtonsResponseMessage_DISPLAY_TEXT.Enum(),
				Response: &waProto.ButtonsResponseMessage_SelectedDisplayText{
					SelectedDisplayText: message,
				},
				ContextInfo: ctxInfo,
			}
		} else {
			msg.ListResponseMessage = &waProto.ListResponseMessage{
				Title:    proto.String(message),
				ListType: waProto.ListResponseMessage_SINGLE_SELECT.Enum(),
				SingleSelectReply: &waProto.ListResponseMessage_SingleSelectReply{
					SelectedRowID: proto.String(replyID),
				},
				ContextInfo: ctxInfo,
			}
		}
	} else if request.ReplyToID != "" {
		if client.Store.ID == nil {
			return false, "Not logged in to WhatsApp"
		}
		context, err := quotedReply(store, recipientJID.String(), request.ReplyToID, *client.Store.ID)
		if err != nil {
			return false, err.Error()
		}
		msg.ExtendedTextMessage = &waProto.ExtendedTextMessage{Text: proto.String(message), ContextInfo: context}
	} else {
		msg.Conversation = proto.String(message)
	}

	// Send message
	response, err := client.SendMessage(ctx, recipientJID, msg, whatsmeow.SendRequestExtra{ID: request.MessageID})

	if err != nil {
		return false, fmt.Sprintf("Error sending message: %v", err)
	}

	mediaType, filename, mediaURL, mediaKey, fileSHA256, encryptedSHA256, length := extractMediaInfo(msg)
	archived := StoredMessage{ID: string(response.ID), ChatJID: recipientJID.String(), Sender: client.Store.ID.User,
		Content: message, Timestamp: response.Timestamp, IsFromMe: true, MediaType: mediaType, Filename: filename,
		URL: mediaURL, MediaKey: mediaKey, FileSHA256: fileSHA256, EncryptedSHA256: encryptedSHA256, FileLength: length}
	archived.ReplyToID, archived.SenderJID = request.ReplyToID, client.Store.ID.ToNonAD().String()
	name := GetChatName(client, store, ChatNameRequest{Chat: recipientJID})
	if err := archiveSentMessage(store, archived, name); err != nil {
		return true, fmt.Sprintf("Message sent (id: %s); local archive update failed", response.ID)
	}
	return true, fmt.Sprintf("Message sent (id: %s)", response.ID)
}

func archiveSentMessage(store *MessageStore, message StoredMessage, chatName string) error {
	if err := store.StoreChat(message.ChatJID, chatName, message.Timestamp); err != nil {
		return err
	}
	return store.StoreMessage(message)
}
