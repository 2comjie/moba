package account

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"time"

	"github.com/2comjie/moba-server/App/Api/account/dao"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/mysqlx"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
)

type Store struct {
	db      *sql.DB
	queries *dao.Queries
}

func NewStore(db *sql.DB) *Store {
	if db == nil {
		logx.Fatal("nil mysql db")
	}
	return &Store{
		db:      db,
		queries: dao.New(db),
	}
}

func (s *Store) LoginDebug(ctx context.Context, uid uint64) (bool, errorx.IErr) {
	acc, err := s.queries.GetAccount(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) {
		now := time.Now().Unix()
		err = s.queries.InsertAccountWithUid(ctx, dao.InsertAccountWithUidParams{
			Uid:             uid,
			Status:          StatusNormal,
			CreatedAtUnix:   now,
			LastLoginAtUnix: now,
		})
		if err == nil {
			return true, nil
		}

		if !mysqlx.IsDuplicateKey(err) {
			return false, errcode.ErrInternal.Wrap(err)
		}

		// 并发创建同一调试 Uid 时复用已落库账号
		acc, err = s.queries.GetAccount(ctx, uid)
	}

	if err != nil {
		return false, errcode.ErrInternal.Wrap(err)
	}

	return false, accountStatusError(acc.Status)
}

func (s *Store) LoginGuest(ctx context.Context, cred *dao.AccountCredential, register bool) errorx.IErr {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errcode.ErrInternal.Wrap(err)
	}
	defer tx.Rollback()

	qtx := s.queries.WithTx(tx)
	var uid uint64
	if register {
		res, err := qtx.InsertAccount(ctx, dao.InsertAccountParams{
			Status:          StatusNormal,
			CreatedAtUnix:   cred.CreatedAtUnix,
			LastLoginAtUnix: cred.CreatedAtUnix,
		})
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
		insertedId, err := res.LastInsertId()
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
		uid = uint64(insertedId)
		if uid < MinUid || uid > MaxUid {
			return errcode.ErrUnavailable.WithMsg("Uid 号段已耗尽")
		}
		err = qtx.InsertIdentity(ctx, dao.InsertIdentityParams{
			Uid:           uid,
			LoginType:     cred.LoginType,
			OpenId:        cred.OpenId,
			SignPublicKey: cred.SignPublicKey,
			CreatedAtUnix: cred.CreatedAtUnix,
		})
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
	} else {
		uid, err = qtx.GetIdentityUid(ctx, dao.GetIdentityUidParams{
			LoginType:     cred.LoginType,
			OpenId:        cred.OpenId,
			SignPublicKey: cred.SignPublicKey,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return errcode.ErrUnauthorized
		}
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
		acc, err := qtx.LockAccount(ctx, uid)
		if errors.Is(err, sql.ErrNoRows) {
			return errcode.ErrUnauthorized
		}
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
		exists, err := qtx.ExistsIdentity(ctx, dao.ExistsIdentityParams{
			Uid:           uid,
			LoginType:     cred.LoginType,
			OpenId:        cred.OpenId,
			SignPublicKey: cred.SignPublicKey,
		})
		if err != nil {
			return errcode.ErrInternal.Wrap(err)
		}
		if !exists {
			return errcode.ErrUnauthorized
		}
		if bizErr := accountStatusError(acc.Status); bizErr != nil {
			return bizErr
		}
		now := time.Now().Unix()
		if now > acc.LastLoginAtUnix {
			if err := qtx.TouchAccountLogin(ctx, dao.TouchAccountLoginParams{
				LastLoginAtUnix: now,
				Uid:             uid,
			}); err != nil {
				return errcode.ErrInternal.Wrap(err)
			}
		}
	}

	err = qtx.InsertCredential(ctx, dao.InsertCredentialParams{
		Id:            cred.Id,
		Uid:           uid,
		LoginType:     cred.LoginType,
		OpenId:        cred.OpenId,
		DeviceId:      cred.DeviceId,
		TokenHash:     cred.TokenHash,
		SignPublicKey: cred.SignPublicKey,
		CreatedAtUnix: cred.CreatedAtUnix,
		ExpiresAtUnix: cred.ExpiresAtUnix,
	})
	if err != nil {
		return errcode.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return errcode.ErrInternal.Wrap(err)
	}
	cred.Uid = uid
	return nil
}

func (s *Store) RenewCredential(ctx context.Context, id, deviceId, signPublicKey string, tokenHash [32]byte, ttl time.Duration) (*dao.AccountCredential, errorx.IErr) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}
	defer tx.Rollback()

	qtx := s.queries.WithTx(tx)
	ownerUid, err := qtx.GetCredentialUid(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errcode.ErrUnauthorized
	}
	if err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}

	// 与游客登录保持相同加锁顺序 先锁账号再锁凭证防止死锁
	acc, err := qtx.LockAccount(ctx, ownerUid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errcode.ErrUnauthorized
	}
	if err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}
	row, err := qtx.LockCredential(ctx, dao.LockCredentialParams{Id: id, Uid: ownerUid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errcode.ErrUnauthorized
	}
	if err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}

	now := time.Now()
	if subtle.ConstantTimeCompare(row.TokenHash, tokenHash[:]) != 1 ||
		row.DeviceId != deviceId ||
		row.SignPublicKey != signPublicKey ||
		row.LoginType != LoginTypeGuest ||
		now.Unix() >= row.ExpiresAtUnix {
		return nil, errcode.ErrUnauthorized
	}
	if bizErr := accountStatusError(acc.Status); bizErr != nil {
		return nil, bizErr
	}

	exists, err := qtx.ExistsIdentity(ctx, dao.ExistsIdentityParams{
		Uid:           row.Uid,
		LoginType:     row.LoginType,
		OpenId:        row.OpenId,
		SignPublicKey: row.SignPublicKey,
	})
	if err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}
	if !exists {
		return nil, errcode.ErrUnauthorized
	}

	if newExp := now.Add(ttl).Unix(); newExp > row.ExpiresAtUnix {
		if err := qtx.ExtendCredential(ctx, dao.ExtendCredentialParams{
			ExpiresAtUnix: newExp,
			Id:            id,
		}); err != nil {
			return nil, errcode.ErrInternal.Wrap(err)
		}
		row.ExpiresAtUnix = newExp
	}
	if now.Unix() > acc.LastLoginAtUnix {
		if err := qtx.TouchAccountLogin(ctx, dao.TouchAccountLoginParams{
			LastLoginAtUnix: now.Unix(),
			Uid:             acc.Uid,
		}); err != nil {
			return nil, errcode.ErrInternal.Wrap(err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, errcode.ErrInternal.Wrap(err)
	}
	return &row, nil
}

func (s *Store) CleanExpiredCredentials(ctx context.Context) (int64, error) {
	res, err := s.queries.DeleteExpiredCredentials(ctx, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func accountStatusError(status int8) errorx.IErr {
	switch status {
	case StatusNormal:
		return nil
	case StatusDeleted:
		return errcode.ErrForbidden.WithMsg("账号已注销")
	default:
		return errcode.ErrForbidden.WithMsg("账号已被封禁")
	}
}
