package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
)

func digest(v string) []byte { sum := sha256.Sum256([]byte(v)); return sum[:] }
func token(prefix string) string {
	b := make([]byte, 32)
	rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

func (s Service) Login(ctx context.Context, login, password string) (LoginResult, error) {
	login = domain.Normalize(login)
	now := s.Clock.Now()
	key := hex.EncodeToString(digest(login + authctx.ClientFrom(ctx).IP))
	n, e := s.DB.Attempts(ctx, key, now.Truncate(s.Window))
	if e != nil {
		return LoginResult{}, e
	}
	if n > s.Attempts {
		return LoginResult{}, domain.ErrAttempts
	}
	uid, hash, disabled, e := s.DB.Credentials(ctx, login)
	if e != nil {
		return LoginResult{}, e
	}
	if !s.Passwords.Matches(password, hash) || hash == "" {
		return LoginResult{}, domain.ErrCredentials
	}
	if disabled {
		return LoginResult{}, domain.ErrDisabled
	}
	result := LoginResult{Token: token("idfs_"), Expires: now.Add(s.TTL)}
	session := Session{s.IDs.New(), uid, digest(result.Token), now, result.Expires}
	e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.DB.Open(ctx, session, hash); err != nil {
			return err
		}
		user, err := s.DB.Profile(ctx, uid)
		if err != nil {
			return err
		}
		result.User = user
		return s.DB.Audit(ctx, "identity.login", "session", session.ID, authctx.Principal{Kind: "user", ID: uid, Role: user.Role})
	})
	if e != nil {
		return LoginResult{}, e
	}
	return result, nil
}

func (s Service) Authenticate(ctx context.Context, bearer string) (authctx.Principal, error) {
	key := strings.HasPrefix(bearer, "idfk_")
	if len(bearer) != 48 || !key && !strings.HasPrefix(bearer, "idfs_") {
		return authctx.Principal{}, domain.ErrToken
	}
	return s.DB.Identify(ctx, digest(bearer), key, s.Clock.Now(), s.Idle)
}
