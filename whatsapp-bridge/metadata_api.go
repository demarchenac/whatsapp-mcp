package main

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"net/http"
	"strconv"
	"time"
)

func (api *bridgeAPI) readableChats() []string {
	if api.operations.readChats != nil {
		return api.operations.readChats()
	}
	return api.config.AllowedChats
}
func (api *bridgeAPI) allowsRead(chat string) bool {
	for _, allowed := range api.readableChats() {
		if chat == allowed {
			return true
		}
	}
	return false
}
func (api *bridgeAPI) handleLists(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodGet) {
		return
	}
	if api.operations.lists == nil {
		writeAPIError(writer, 503, "List metadata unavailable")
		return
	}
	lists, err := api.operations.lists()
	if err != nil {
		writeAPIError(writer, 503, "List metadata is not synchronized")
		return
	}
	writeJSON(writer, 200, map[string]any{"success": true, "lists": lists})
}
func (api *bridgeAPI) handleListMembers(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodGet) {
		return
	}
	name := request.URL.Query().Get("name")
	if !validListName(name) || !api.config.AllowsList(name) {
		writeAPIError(writer, 403, "List is not allowed")
		return
	}
	limit, page := 50, 0
	var err error
	if value := request.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
	}
	if err == nil {
		if value := request.URL.Query().Get("page"); value != "" {
			page, err = strconv.Atoi(value)
		}
	}
	if err != nil || limit < 1 || limit > 100 || page < 0 || page > 1000 {
		writeAPIError(writer, 400, "Invalid pagination")
		return
	}
	if api.operations.listMembers == nil {
		writeAPIError(writer, 503, "List metadata unavailable")
		return
	}
	members, err := api.operations.listMembers(name, limit, page)
	if err != nil {
		writeAPIError(writer, 503, "List metadata is not synchronized")
		return
	}
	writeJSON(writer, 200, map[string]any{"success": true, "name": name, "members": members, "limit": limit, "page": page})
}
func (api *bridgeAPI) handleMetadataSync(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodPost) {
		return
	}
	var payload struct{}
	if !decodeRequest(writer, request, &payload) {
		return
	}
	if !api.operations.isConnected() || api.operations.syncMetadata == nil {
		writeAPIError(writer, 503, "Metadata synchronization unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 28*time.Second)
	defer cancel()
	if err := api.operations.syncMetadata(ctx); err != nil {
		writeAPIError(writer, 503, "Metadata synchronization unavailable")
		return
	}
	writeJSON(writer, 200, map[string]any{"success": true, "synchronized": true})
}
func (api *bridgeAPI) handleHistory(writer http.ResponseWriter, request *http.Request) {
	if !requireMethod(writer, request, http.MethodPost) {
		return
	}
	var payload struct {
		Chat string `json:"chat_jid"`
	}
	if !decodeRequest(writer, request, &payload) {
		return
	}
	chat, err := normalizeChat(payload.Chat)
	if err != nil || !api.allowsRead(chat) {
		writeAPIError(writer, 403, "Chat is not allowed")
		return
	}
	if !api.operations.isConnected() || api.operations.history == nil {
		writeAPIError(writer, 503, "History retrieval unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	result, err := api.operations.history(ctx, chat)
	if err != nil {
		writeAPIError(writer, 503, "History retrieval unavailable")
		return
	}
	writeJSON(writer, 200, struct {
		Success bool `json:"success"`
		historyResult
	}{true, result})
}
func configureMetadataOperations(operations *bridgeOperations, client *whatsmeow.Client, store *MessageStore) {
	operations.readChats = store.ReadableChats
	operations.lists = store.ListSummaries
	operations.listMembers = store.ListMembers
	if store.metadata != nil {
		operations.syncMetadata = store.metadata.Sync
	}
	operations.history = func(ctx context.Context, chat string) (historyResult, error) {
		if store.history == nil {
			return historyResult{}, fmt.Errorf("history reader unavailable")
		}
		jid, _ := types.ParseJID(chat)
		if store.metadata != nil {
			store.metadata.Reconcile()
		}
		return store.history.Fetch(ctx, resolveChatJID(client, jid).String())
	}
}
