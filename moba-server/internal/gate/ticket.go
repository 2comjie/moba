package gate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/2comjie/moba-server/internal/env"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
)

type TicketStore struct {
	rc        redis.UniversalClient
	keyPrefix string
}

func NewTicketStore(rc redis.UniversalClient) *TicketStore {
	if rc == nil {
		logx.Fatal("nil redis client")
	}
	prefix := "moba:" + env.Env
	return &TicketStore{
		rc:        rc,
		keyPrefix: prefix + ":gate:ticket:",
	}
}

func (s *TicketStore) Issue(ctx context.Context, uid uint64, gateIdx int) (string, errorx.IErr) {
	if uid == 0 {
		return "", errcode.ErrInvalidParam
	}

	var random [32]byte
	_, _ = rand.Read(random[:])
	tk := base64.RawURLEncoding.EncodeToString(random[:])
	err := s.rc.Set(ctx, s.key(gateIdx, tk), uid, 120*time.Second).Err()
	if err != nil {
		return "", errcode.ErrInternal.Wrap(err)
	}
	return tk, nil
}

func (s *TicketStore) Consume(ctx context.Context, gateIdx int, tk string) (uint64, errorx.IErr) {
	if len(tk) != base64.RawURLEncoding.EncodedLen(32) {
		return 0, errcode.ErrInvalidParam
	}
	uid, err := s.rc.GetDel(ctx, s.key(gateIdx, tk)).Uint64()
	if errors.Is(err, redis.Nil) {
		return 0, errcode.ErrInvalidTicket
	}
	if err != nil {
		return 0, errcode.ErrInternal.Wrap(err)
	}
	return uid, nil
}

func (s *TicketStore) key(gateIdx int, tk string) string {
	digest := sha256.Sum256([]byte(tk))
	return fmt.Sprintf("%s%d:%x", s.keyPrefix, gateIdx, digest)
}
