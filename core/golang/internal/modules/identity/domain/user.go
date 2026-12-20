package domain

import (
	"regexp"
	"strings"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

var (
	ErrCredentials = apperr.New(apperr.KindUnauthenticated, "invalid_credentials", "Неверный логин или пароль")
	ErrDisabled    = apperr.New(apperr.KindForbidden, "user_disabled", "Учётная запись заблокирована")
	ErrToken       = apperr.New(apperr.KindUnauthenticated, "unauthenticated", "Требуется авторизация")
	ErrAttempts    = apperr.New(apperr.KindRateLimit, "too_many_attempts", "Слишком много попыток входа")
	loginPattern   = regexp.MustCompile("^[a-z0-9._-]{3,50}$")
	deskPattern    = regexp.MustCompile("^[A-Z0-9_-]{1,50}$")
)

type Desk struct {
	ID         xid.ID
	Code, Name string
}
type User struct {
	ID                      xid.ID
	Login, Name, Role, Zone string
	Desks                   []Desk
}

func Normalize(login string) string { return strings.ToLower(strings.TrimSpace(login)) }
func ValidDesk(code string) bool    { return deskPattern.MatchString(code) }
func ValidAccount(login, role string, desks []string) bool {
	return loginPattern.MatchString(login) && (role == "dispatcher" && len(desks) > 0 || role == "analyst" && len(desks) == 0)
}
