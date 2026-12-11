package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetadataAPIKeepsListHistoryAndSendScopeSeparate(t *testing.T) {
	store := listFixture(t)
	store.SaveMetadata(snapshotFixture())
	histories, syncs, sends := 0, 0, 0
	handler := newAPIHandler(store.config, testToken, bridgeOperations{
		isConnected: func() bool { return true }, readChats: store.ReadableChats, lists: store.ListSummaries, listMembers: store.ListMembers,
		syncMetadata: func(context.Context) error { syncs++; return nil },
		history: func(context.Context, string) (historyResult, error) {
			histories++
			return historyResult{Status: "no_reference"}, nil
		},
		send: func(context.Context, SendMessageRequest) (bool, string) { sends++; return true, "unexpected" },
	})
	response := apiRequest(handler, "GET", "/api/list?name=Test+List&limit=1", "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), listChat) || strings.Contains(response.Body.String(), hiddenChat) {
		t.Fatal("invalid member response")
	}
	for _, path := range []string{"/api/list?name=Other", "/api/list?name=Test+List&limit=101", "/api/list?name=Test+List&page=-1"} {
		response = apiRequest(handler, "GET", path, "")
		if response.Code == 200 {
			t.Fatal("unapproved list or invalid bounds accepted")
		}
	}
	response = apiRequest(handler, "GET", "/api/status", "")
	if !strings.Contains(response.Body.String(), listChat) {
		t.Fatal("list members missing from read policy")
	}
	response = apiRequest(handler, "POST", "/api/history", `{"chat_jid":"`+listChat+`"}`)
	if response.Code != 200 || histories != 1 {
		t.Fatal("list-only read permission not honored")
	}
	response = apiRequest(handler, "POST", "/api/history", `{"chat_jid":"`+hiddenChat+`"}`)
	if response.Code != 403 || histories != 1 {
		t.Fatal("history read escaped policy")
	}
	response = apiRequest(handler, "POST", "/api/send", `{"recipient":"`+listChat+`","message":"forbidden"}`)
	if response.Code != 403 || sends != 0 {
		t.Fatal("list membership acquired send access")
	}
	response = apiRequest(handler, "POST", "/api/metadata/sync", `{"allowed_lists":["Other"]}`)
	if response.Code != 400 || syncs != 0 {
		t.Fatal("metadata refresh accepted access changes")
	}
	response = apiRequest(handler, "POST", "/api/metadata/sync", `{}`)
	if response.Code != 200 || syncs != 1 {
		t.Fatal("read-only metadata refresh failed")
	}
	request := httptest.NewRequest("GET", "http://127.0.0.1/api/lists", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != 401 {
		t.Fatal("list metadata bypassed authentication")
	}
}
