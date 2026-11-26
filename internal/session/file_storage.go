package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type JSONFileStorage struct {
	path string
}

func NewJSONFileStorage(path string) *JSONFileStorage {
	return &JSONFileStorage{
		path: path,
	}
}

type sessionFile struct {
	Sessions []Session `json:"sessions"`
}

func (f *JSONFileStorage) Save(ctx context.Context, sessions []Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(sessionFile{
		Sessions: sessions,
	}, "", "  ")

	if err != nil {
		return err
	}
	directory := filepath.Dir(f.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	return os.WriteFile(f.path, data, 0600)
}

func (f *JSONFileStorage) Load(
	ctx context.Context,
) ([]Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Session{}, nil
		}

		return nil, err
	}

	var stored sessionFile

	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}

	return stored.Sessions, nil
}
