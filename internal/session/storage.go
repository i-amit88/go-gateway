package session

import (
	"context"
	"errors"
)

var ErrCorruptStorage = errors.New("corrupt session storage")

type SessionStorage interface {
	Save(ctx context.Context, sessions []Session) error
	Load(ctx context.Context) ([]Session, error)
}
