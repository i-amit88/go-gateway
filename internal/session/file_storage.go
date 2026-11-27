package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func (f *JSONFileStorage) Save(
	ctx context.Context,
	sessions []Session,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(
		sessionFile{
			Sessions: sessions,
		},
		"",
		"  ",
	)
	if err != nil {
		return err
	}

	directory := filepath.Dir(f.path)

	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}

	tempFile, err := os.CreateTemp(
		directory,
		".sessions-*.tmp",
	)
	if err != nil {
		return err
	}

	tempPath := tempFile.Name()

	// Remove the temporary file if the save fails.
	defer os.Remove(tempPath)

	if err := tempFile.Chmod(0600); err != nil {
		_ = tempFile.Close()
		return err
	}

	if _, err := tempFile.Write(data); err != nil {
		_ = tempFile.Close()
		return err
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return err
	}

	if err := tempFile.Close(); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return os.Rename(tempPath, f.path)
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
		return nil, fmt.Errorf("%w: %v", ErrCorruptStorage, err)
	}

	return stored.Sessions, nil
}
