package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testChat = "15550000001@s.whatsapp.net"
const testToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func testAPI(config Config, sends *int) http.Handler {
	return newAPIHandler(config, testToken, bridgeOperations{
		isConnected: func() bool { return true },
		send: func(context.Context, SendMessageRequest) (bool, string) {
			*sends++
			return true, "sent"
		},
		download: func(context.Context, DownloadMediaRequest) (DownloadMediaResponse, error) {
			return DownloadMediaResponse{Success: true}, nil
		},
	})
}

func apiRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+testToken)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestAuthenticationAndBrowserIsolation(t *testing.T) {
	for _, scenario := range []struct {
		name, token, host, origin string
		status                    int
	}{
		{"valid", "Bearer " + testToken, "127.0.0.1:8080", "", 200},
		{"missing token", "", "127.0.0.1:8080", "", 401},
		{"wrong token", "Bearer wrong", "127.0.0.1:8080", "", 401},
		{"DNS rebinding", "Bearer " + testToken, "attacker.example:8080", "", 403},
		{"browser origin", "Bearer " + testToken, "127.0.0.1:8080", "https://attacker.example", 403},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			sends := 0
			handler := testAPI(Config{AllowedChats: []string{testChat}}, &sends)
			request := httptest.NewRequest("GET", "http://127.0.0.1/api/status", nil)
			request.Host = scenario.host
			request.Header.Set("Authorization", scenario.token)
			request.Header.Set("Origin", scenario.origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != scenario.status || sends != 0 {
				t.Fatalf("status=%d sends=%d", response.Code, sends)
			}
		})
	}
}

func TestSendingCannotBypassReadOnlyOrChatPolicy(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		config    Config
		recipient string
	}{
		{"read-only", Config{AllowedChats: []string{testChat}}, testChat},
		{"empty allowlist", Config{CanSend: true}, testChat},
		{"other chat", Config{CanSend: true, AllowedChats: []string{testChat}}, "15550000002"},
		{"malformed chat", Config{CanSend: true, AllowedChats: []string{testChat}}, "../api_token"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			sends := 0
			response := apiRequest(testAPI(scenario.config, &sends), "POST", "/api/send", `{"recipient":"`+scenario.recipient+`","message":"synthetic"}`)
			if response.Code != 403 || sends != 0 {
				t.Fatalf("policy bypass: status=%d sends=%d", response.Code, sends)
			}
		})
	}
	if success, _ := sendWhatsAppMessage(context.Background(), nil, SendMessageRequest{Recipient: testChat}, &MessageStore{config: Config{}}); success {
		t.Fatal("direct sending bypassed read-only mode")
	}
}

func TestStrictRequestValidation(t *testing.T) {
	config := Config{CanSend: true, AllowedChats: []string{testChat}}
	for _, body := range []string{
		`{`, `{"recipient":"15550000001","message":"x","unknown":true}`,
		`{"recipient":"15550000001","message":"x"}{}`,
		`{"recipient":"15550000001","reply_id":"button"}`,
		`{"recipient":"15550000001","message":"x","message_id":"invalid"}`,
		`{"recipient":"15550000001","message":"x","reply_to_id":"bad\nquote"}`,
		`{"recipient":"15550000001","message":"x","reply_to_id":"parent","media_path":"photo.png"}`,
		`{"recipient":"15550000001","message":"x","reply_to_id":"parent","reply_id":"button","context_id":"other"}`,
		`{"recipient":"15550000001","message":"` + strings.Repeat("a", 70<<10) + `"}`,
	} {
		sends := 0
		response := apiRequest(testAPI(config, &sends), "POST", "/api/send", body)
		if response.Code != 400 || sends != 0 {
			t.Fatalf("invalid request accepted: status=%d sends=%d", response.Code, sends)
		}
	}
}

func TestSendingRateLimitAndDownloadScope(t *testing.T) {
	sends := 0
	handler := testAPI(Config{CanSend: true, AllowedChats: []string{testChat}}, &sends)
	body := `{"recipient":"15550000001","message":"synthetic"}`
	if response := apiRequest(handler, "POST", "/api/send", body); response.Code != 200 {
		t.Fatalf("send status=%d", response.Code)
	}
	if response := apiRequest(handler, "POST", "/api/send", body); response.Code != 429 || sends != 1 {
		t.Fatalf("rate limit bypass: status=%d sends=%d", response.Code, sends)
	}
	if response := apiRequest(handler, "POST", "/api/download", `{"message_id":"x","chat_jid":"15550000002"}`); response.Code != 403 {
		t.Fatalf("download scope bypass: %d", response.Code)
	}
}
