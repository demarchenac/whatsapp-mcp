package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"go.mau.fi/whatsmeow"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type DownloadMediaRequest struct {
	MessageID string `json:"message_id"`
	ChatJID   string `json:"chat_jid"`
}

type DownloadMediaResponse struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	Filename string `json:"filename,omitempty"`
	Path     string `json:"path,omitempty"`
}

type MediaDownloader struct {
	URL           string
	DirectPath    string
	MediaKey      []byte
	FileLength    uint64
	FileSHA256    []byte
	FileEncSHA256 []byte
	MediaType     whatsmeow.MediaType
}

func (d *MediaDownloader) GetDirectPath() string {
	return d.DirectPath
}

func (d *MediaDownloader) GetURL() string {
	return d.URL
}

func (d *MediaDownloader) GetMediaKey() []byte {
	return d.MediaKey
}

func (d *MediaDownloader) GetFileLength() uint64 {
	return d.FileLength
}

func (d *MediaDownloader) GetFileSHA256() []byte {
	return d.FileSHA256
}

func (d *MediaDownloader) GetFileEncSHA256() []byte {
	return d.FileEncSHA256
}

func (d *MediaDownloader) GetMediaType() whatsmeow.MediaType {
	return d.MediaType
}

func downloadMedia(ctx context.Context, client *whatsmeow.Client, store *MessageStore, messageID, chatJID string) (bool, string, string, string, error) {
	if !store.ShouldStoreChat(chatJID) {
		return false, "", "", "", fmt.Errorf("chat is not allowed")
	}
	mediaType, filename, mediaURL, mediaKey, fileSHA256, encryptedSHA256, length, err := store.GetMediaInfo(messageID, chatJID)
	if err != nil {
		return false, "", "", "", err
	}
	if mediaType == "" {
		return false, "", "", "", fmt.Errorf("message has no media")
	}
	chatHash := fmt.Sprintf("%x", sha256.Sum256([]byte(chatJID)))
	messageHash := fmt.Sprintf("%x", sha256.Sum256([]byte(messageID)))
	filename = messageHash + "_" + safeFilename(filename)
	mediaDirectory := filepath.Join(store.config.StoreDir, "media")
	root, err := os.OpenRoot(mediaDirectory)
	if err != nil {
		return false, "", "", "", err
	}
	defer root.Close()
	if err := root.Mkdir(chatHash, 0700); err != nil && !os.IsExist(err) {
		return false, "", "", "", err
	}
	chatRoot, err := root.OpenRoot(chatHash)
	if err != nil {
		return false, "", "", "", err
	}
	defer chatRoot.Close()
	path := filepath.Join(mediaDirectory, chatHash, filename)
	if info, err := chatRoot.Lstat(filename); err == nil {
		if !info.Mode().IsRegular() {
			return false, "", "", "", fmt.Errorf("invalid cached media")
		}
		if err := chatRoot.Chmod(filename, 0600); err != nil {
			return false, "", "", "", err
		}
		return true, mediaType, filename, path, nil
	} else if !os.IsNotExist(err) {
		return false, "", "", "", err
	}
	if length == 0 || length > maxMediaBytes || len(mediaKey) == 0 || len(fileSHA256) == 0 || len(encryptedSHA256) == 0 {
		return false, "", "", "", fmt.Errorf("incomplete or oversized media")
	}
	directPath := extractDirectPathFromURL(mediaURL)
	if directPath == "" {
		return false, "", "", "", fmt.Errorf("invalid media URL")
	}
	mediaTypes := map[string]whatsmeow.MediaType{"image": whatsmeow.MediaImage, "video": whatsmeow.MediaVideo, "audio": whatsmeow.MediaAudio, "document": whatsmeow.MediaDocument}
	downloadType, hasType := mediaTypes[mediaType]
	if !hasType {
		return false, "", "", "", fmt.Errorf("unsupported media type")
	}
	if client == nil || !client.IsConnected() {
		return false, "", "", "", fmt.Errorf("not connected")
	}
	downloader := &MediaDownloader{URL: mediaURL, DirectPath: directPath, MediaKey: mediaKey, FileLength: length, FileSHA256: fileSHA256, FileEncSHA256: encryptedSHA256, MediaType: downloadType}
	data, err := client.Download(ctx, downloader)
	if err != nil {
		return false, "", "", "", err
	}
	if len(data) > maxMediaBytes {
		return false, "", "", "", fmt.Errorf("media exceeds 32 MiB")
	}
	file, err := chatRoot.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, "", "", "", err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		_ = chatRoot.Remove(filename)
		return false, "", "", "", err
	}
	if err := file.Close(); err != nil {
		return false, "", "", "", err
	}
	return true, mediaType, filename, path, nil
}

func safeFilename(filename string) string {
	name := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	name = strings.Map(func(character rune) rune {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || strings.ContainsRune("._-", character) {
			return character
		}
		return '_'
	}, name)
	name = strings.Trim(name, ".")
	if name == "" {
		return "media.bin"
	}
	if len(name) > 128 {
		name = name[:128]
	}
	return name
}

func extractDirectPathFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || !strings.HasSuffix(parsed.Hostname(), ".whatsapp.net") || parsed.User != nil || parsed.EscapedPath() == "" {
		return ""
	}
	path := parsed.EscapedPath()
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	return path
}
