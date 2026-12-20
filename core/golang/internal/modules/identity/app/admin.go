package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/identity/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type AdminCommand struct {
	Action, Code, Login, Name, Role, Zone, PasswordHash, Prefix string
	KeyHash                                                     []byte
	Desks                                                       []string
	ID                                                          xid.ID
}

func (s Service) Admin(ctx context.Context, c AdminCommand, password string) (string, error) {
	invalid := errors.New("проверьте параметры команды admin")
	c.Login = domain.Normalize(c.Login)
	c.Name = strings.TrimSpace(c.Name)
	if c.Action == "create-user" || c.Action == "set-password" {
		if utf8.RuneCountInString(password) < s.MinLength || utf8.RuneCountInString(password) > 256 {
			return "", errors.New("недопустимая длина пароля")
		}
		c.PasswordHash = s.Passwords.Hash(password)
	}
	object := "user"
	var secret string
	switch c.Action {
	case "create-desk":
		object = "desk"
		if !domain.ValidDesk(c.Code) || c.Name == "" {
			return "", invalid
		}
	case "create-user":
		if !domain.ValidAccount(c.Login, c.Role, c.Desks) || c.Name == "" || c.Zone == "" {
			return "", invalid
		}
		if _, e := time.LoadLocation(c.Zone); e != nil {
			return "", invalid
		}
	case "set-password", "disable-user":
		if c.Login == "" {
			return "", invalid
		}
	case "create-api-key":
		object = "integration_client"
		if c.Name == "" || c.Role != "tms_integration" && c.Role != "telematics_integration" {
			return "", invalid
		}
		secret = token("idfk_")
		c.Prefix = secret[:8]
		c.KeyHash = digest(secret)
	case "revoke-api-key":
		object = "integration_client"
		if c.ID == (xid.ID{}) {
			return "", invalid
		}
	default:
		return "", invalid
	}
	if c.Action != "revoke-api-key" {
		c.ID = s.IDs.New()
	}
	var id xid.ID
	err := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var e error
		id, e = s.DB.Admin(ctx, c)
		if e != nil {
			return e
		}
		actions := map[string]string{"create-desk": "desk_created", "create-user": "user_created", "set-password": "password_changed", "disable-user": "user_disabled", "create-api-key": "api_key_created", "revoke-api-key": "api_key_revoked"}
		return s.DB.Audit(ctx, "identity."+actions[c.Action], object, id, authctx.Principal{Kind: "system:cli"})
	})
	if err != nil {
		return "", err
	}
	if secret != "" {
		return secret, nil
	}
	return id.String(), nil
}
