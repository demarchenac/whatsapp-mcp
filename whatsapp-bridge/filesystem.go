package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxMediaBytes = 32 << 20

func prepareStore(directory string) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("store must be a real directory")
	}
	if err := os.Chmod(directory, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range []string{"messages.db", "whatsapp.db"} {
		file, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		info, statErr := file.Stat()
		permissionErr := file.Chmod(0600)
		file.Close()
		if statErr != nil || !info.Mode().IsRegular() || permissionErr != nil {
			return fmt.Errorf("cannot secure database %s", name)
		}
	}
	for _, name := range []string{"outbox", "media"} {
		if err := root.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s must be a real private directory", name)
		}
		if err := root.Chmod(name, 0700); err != nil {
			return err
		}
	}
	return nil
}

func loadAPIToken(directory string) (string, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.OpenFile("api_token", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		defer file.Close()
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return "", err
		}
		token := base64.RawURLEncoding.EncodeToString(secret)
		_, err = io.WriteString(file, token+"\n")
		return token, err
	}
	if !os.IsExist(err) {
		return "", err
	}
	file, err = root.Open("api_token")
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256 {
		return "", fmt.Errorf("invalid API token file")
	}
	if err := file.Chmod(0600); err != nil {
		return "", err
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("invalid API token; expected a generated 32-byte token")
	}
	return token, nil
}

func readOutgoingMedia(config Config, filename string) ([]byte, error) {
	outbox := filepath.Join(config.StoreDir, "outbox")
	info, err := os.Lstat(outbox)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("outbox must be a real directory")
	}
	candidate := filename
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(outbox, candidate)
	}
	relative, err := filepath.Rel(outbox, candidate)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, fmt.Errorf("media must be inside the outbox directory")
	}
	root, err := os.OpenRoot(outbox)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err = root.Lstat(relative)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("media must be a regular outbox file")
	}
	file, err := root.Open(relative)
	if err != nil {
		return nil, fmt.Errorf("cannot open outbox media")
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxMediaBytes {
		return nil, fmt.Errorf("media must be a regular file no larger than 32 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxMediaBytes+1))
	if len(data) > maxMediaBytes {
		return nil, fmt.Errorf("media exceeds 32 MiB")
	}
	return data, err
}
