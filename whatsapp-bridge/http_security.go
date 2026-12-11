package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
)

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeAPIError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "message": message})
}

func authenticate(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host := request.Host
		if hostname, _, err := net.SplitHostPort(host); err == nil {
			host = hostname
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			writeAPIError(writer, http.StatusForbidden, "Invalid Host header")
			return
		}
		if request.Header.Get("Origin") != "" {
			writeAPIError(writer, http.StatusForbidden, "Browser requests are not supported")
			return
		}
		provided := request.Header.Get("Authorization")
		if token == "" || subtle.ConstantTimeCompare([]byte(provided), []byte("Bearer "+token)) != 1 {
			writeAPIError(writer, http.StatusUnauthorized, "Authentication required")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func decodeRequest(writer http.ResponseWriter, request *http.Request, destination any) bool {
	contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		writeAPIError(writer, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "Invalid or oversized JSON request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(writer, http.StatusBadRequest, "Expected one JSON object")
		return false
	}
	return true
}

func requireMethod(writer http.ResponseWriter, request *http.Request, method string) bool {
	if request.Method == method {
		return true
	}
	writer.Header().Set("Allow", strings.ToUpper(method))
	writeAPIError(writer, http.StatusMethodNotAllowed, "Method not allowed")
	return false
}
