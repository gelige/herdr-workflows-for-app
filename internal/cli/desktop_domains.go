package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/caps"
	"github.com/aorumbayev/herdr-workflows/internal/history"
)

type formSnapshot struct {
	Repo, Workflow string
	Domains        map[string][]string
}

func readFormSnapshot(dir, token, repo, name string) (map[string][]string, error) {
	if id, ok := history.NormalizeRunUUID(token); !ok || token != id {
		return nil, fmt.Errorf("invalid desktop form token")
	}
	f, err := os.Open(filepath.Join(dir, token))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, caps.CaptureByteLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > caps.CaptureByteLimit {
		return nil, &caps.CaptureLimitError{Source: "desktop form snapshot", Bytes: len(data), Limit: caps.CaptureByteLimit}
	}
	var s formSnapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Repo != repo || s.Workflow != name {
		return nil, fmt.Errorf("form snapshot belongs to another workflow")
	}
	return s.Domains, nil
}

func writeFormSnapshot(dir string, snapshot formSnapshot) (string, error) {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	if len(data) > caps.CaptureByteLimit {
		return "", &caps.CaptureLimitError{Source: "desktop form snapshot", Bytes: len(data), Limit: caps.CaptureByteLimit}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, ent := range entries {
		if _, ok := history.NormalizeRunUUID(ent.Name()); !ok {
			continue
		}
		if info, err := ent.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(dir, ent.Name()))
		}
	}
	token := history.AllocateRunID()
	path := filepath.Join(dir, token)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return token, nil
}
