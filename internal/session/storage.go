package session

import (
	"context"
)

type SessionStorage interface {
	Save(ctx context.Context, sessions []Session) error
	Load(ctx context.Context) ([]Session, error)
}
