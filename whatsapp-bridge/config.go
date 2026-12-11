package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Config struct {
	AllowedChats     []string `json:"allowed_chats"`
	AllowedLists     []string `json:"allowed_lists"`
	SendAllowedChats []string `json:"send_allowed_chats"`
	CanSend          bool     `json:"enable_send"`
	Port             int      `json:"port"`
	StoreDir         string   `json:"-"`
}

var chatPattern = regexp.MustCompile(`^[0-9]{5,32}(-[0-9]{1,20})?@(s\.whatsapp\.net|g\.us|lid|newsletter)$`)

func normalizeChat(value string) (string, error) {
	chat := strings.TrimSpace(value)
	if !strings.Contains(chat, "@") {
		chat = strings.TrimPrefix(chat, "+") + "@s.whatsapp.net"
	}
	if !chatPattern.MatchString(chat) {
		return "", fmt.Errorf("invalid chat identifier")
	}
	return chat, nil
}

func (config Config) Allows(chat string) bool {
	normalized, err := normalizeChat(chat)
	if err != nil {
		return false
	}
	for _, allowed := range config.AllowedChats {
		if normalized == allowed {
			return true
		}
	}
	return false
}

func (config Config) CanSendTo(chat string) bool {
	if !config.CanSend || !config.Allows(chat) {
		return false
	}
	// Omitted/null preserves the sending policy of existing installations.
	if config.SendAllowedChats == nil {
		return true
	}
	normalized, err := normalizeChat(chat)
	if err != nil {
		return false
	}
	for _, allowed := range config.SendAllowedChats {
		if normalized == allowed {
			return true
		}
	}
	return false
}

func (config Config) SendingChats() []string {
	chats := []string{}
	for _, chat := range config.AllowedChats {
		if config.CanSendTo(chat) {
			chats = append(chats, chat)
		}
	}
	return chats
}

func defaultStoreDir() (string, error) {
	if directory := os.Getenv("WHATSAPP_STORE_DIR"); directory != "" {
		return filepath.Abs(directory)
	}
	directory, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "whatsapp-mcp"), nil
}

func loadConfig() (Config, error) {
	directory, err := defaultStoreDir()
	if err != nil {
		return Config{}, err
	}
	config := Config{Port: 8080, StoreDir: directory, AllowedChats: []string{}}
	if err := prepareStore(directory); err != nil {
		return config, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return config, err
	}
	defer root.Close()
	file, err := root.Open("config.json")
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	defer file.Close()
	if err := file.Chmod(0600); err != nil {
		return config, err
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("invalid config.json: %w", err)
	}
	if config.Port < 1024 || config.Port > 65535 {
		return config, fmt.Errorf("port must be between 1024 and 65535")
	}
	if len(config.AllowedLists) > 32 {
		return config, fmt.Errorf("at most 32 allowed_lists entries are supported")
	}
	for _, name := range config.AllowedLists {
		if !validListName(name) {
			return config, fmt.Errorf("invalid allowed_lists entry")
		}
	}
	for index, chat := range config.AllowedChats {
		normalized, err := normalizeChat(chat)
		if err != nil {
			return config, fmt.Errorf("invalid allowed_chats entry %d", index+1)
		}
		config.AllowedChats[index] = normalized
	}
	for index, chat := range config.SendAllowedChats {
		normalized, err := normalizeChat(chat)
		if err != nil || !config.Allows(normalized) {
			return config, fmt.Errorf("send_allowed_chats entry %d must be an allowed chat", index+1)
		}
		config.SendAllowedChats[index] = normalized
	}
	return config, nil
}

func initializeConfig(config Config) error {
	if config.SendAllowedChats == nil {
		config.SendAllowedChats = []string{}
	}
	root, err := os.OpenRoot(config.StoreDir)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.OpenFile("config.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(config)
}
