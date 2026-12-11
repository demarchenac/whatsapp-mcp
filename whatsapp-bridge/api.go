package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
)

type bridgeOperations struct {
	isConnected  func() bool
	send         func(context.Context, SendMessageRequest) (bool, string)
	download     func(context.Context, DownloadMediaRequest) (DownloadMediaResponse, error)
	readChats    func() []string
	lists        func() ([]listSummary, error)
	listMembers  func(string, int, int) ([]listMember, error)
	syncMetadata func(context.Context) error
	history      func(context.Context, string) (historyResult, error)
}

type bridgeAPI struct {
	config     Config
	operations bridgeOperations
	sendMutex  sync.Mutex
	lastSend   time.Time
}

func newAPIHandler(config Config, token string, operations bridgeOperations) http.Handler {
	api := &bridgeAPI{config: config, operations: operations}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", api.handleStatus)
	mux.HandleFunc("/api/send", api.handleSend)
	mux.HandleFunc("/api/download", api.handleDownload)
	mux.HandleFunc("/api/lists", api.handleLists)
	mux.HandleFunc("/api/list", api.handleListMembers)
	mux.HandleFunc("/api/metadata/sync", api.handleMetadataSync)
	mux.HandleFunc("/api/history", api.handleHistory)
	return authenticate(token, mux)
}

func (api *bridgeAPI) handleStatus(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodGet) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"success": true, "connected": api.operations.isConnected(),
		"read_only": !api.config.CanSend, "allowed_chats": api.readableChats(),
		"allowed_lists":      api.config.AllowedLists,
		"history_recovery":   api.operations.history != nil,
		"send_allowed_chats": api.config.SendingChats(),
	})
}

func (api *bridgeAPI) handleSend(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodPost) {
		return
	}
	if !api.config.CanSend {
		writeAPIError(writer, http.StatusForbidden, "Sending is disabled; bridge is read-only")
		return
	}
	var payload SendMessageRequest
	if !decodeRequest(writer, request, &payload) {
		return
	}
	chat, err := normalizeChat(payload.Recipient)
	if err != nil || !api.config.CanSendTo(chat) {
		writeAPIError(writer, http.StatusForbidden, "Recipient is not allowed")
		return
	}
	payload.Recipient = chat
	if payload.ReplyToID != "" && (!validReplyID(payload.ReplyToID) || payload.ReplyID != "" || payload.MediaPath != "") {
		writeAPIError(writer, http.StatusBadRequest, "reply_to_id requires a valid archived text-reply target")
		return
	}
	if payload.MessageID != "" && !regexp.MustCompile(`^[A-Z0-9]{10,64}$`).MatchString(payload.MessageID) {
		writeAPIError(writer, http.StatusBadRequest, "Invalid message_id")
		return
	}
	if payload.MessageID == "" {
		payload.MessageID = whatsmeow.GenerateMessageID()
	}
	if payload.Message == "" && payload.MediaPath == "" && payload.ReplyID == "" {
		writeAPIError(writer, http.StatusBadRequest, "Message or media is required")
		return
	}
	if payload.ReplyID != "" && (payload.ContextID == "" || (payload.ReplyType != "" && payload.ReplyType != "list" && payload.ReplyType != "button")) {
		writeAPIError(writer, http.StatusBadRequest, "Interactive replies require context_id and a valid reply_type")
		return
	}
	api.sendMutex.Lock()
	defer api.sendMutex.Unlock()
	if time.Since(api.lastSend) < 2*time.Second {
		writer.Header().Set("Retry-After", "2")
		writeAPIError(writer, http.StatusTooManyRequests, "Please wait before sending again")
		return
	}
	api.lastSend = time.Now()
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	success, message := api.operations.send(ctx, payload)
	if !success {
		writeAPIError(writer, http.StatusBadGateway, message)
		return
	}
	writeJSON(writer, http.StatusOK, SendMessageResponse{Success: true, Message: message, MessageID: payload.MessageID})
}

func (api *bridgeAPI) handleDownload(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodPost) {
		return
	}
	var payload DownloadMediaRequest
	if !decodeRequest(writer, request, &payload) {
		return
	}
	chat, err := normalizeChat(payload.ChatJID)
	if err != nil || !api.allowsRead(chat) {
		writeAPIError(writer, http.StatusForbidden, "Chat is not allowed")
		return
	}
	if payload.MessageID == "" {
		writeAPIError(writer, http.StatusBadRequest, "message_id is required")
		return
	}
	payload.ChatJID = chat
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	response, err := api.operations.download(ctx, payload)
	if err != nil {
		writeAPIError(writer, http.StatusBadGateway, "Media download failed")
		return
	}
	writeJSON(writer, http.StatusOK, response)
}

func newBridgeServer(client *whatsmeow.Client, store *MessageStore, config Config, token string) *http.Server {
	operations := bridgeOperations{
		isConnected: func() bool { return client.IsConnected() && client.IsLoggedIn() },
		send: func(ctx context.Context, request SendMessageRequest) (bool, string) {
			return sendWhatsAppMessage(ctx, client, request, store)
		},
		download: func(ctx context.Context, request DownloadMediaRequest) (DownloadMediaResponse, error) {
			success, mediaType, filename, path, err := downloadMedia(ctx, client, store, request.MessageID, request.ChatJID)
			return DownloadMediaResponse{Success: success, Message: mediaType, Filename: filename, Path: path}, err
		},
	}
	configureMetadataOperations(&operations, client, store)
	return &http.Server{
		Addr: fmt.Sprintf("127.0.0.1:%d", config.Port), Handler: newAPIHandler(config, token, operations),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8 << 10,
	}
}
