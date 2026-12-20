package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

type Argon struct{}

const prefix = "$argon2id$v=19$m=65536,t=3,p=2$"

func derive(value string, salt []byte) []byte {
	return argon2.IDKey([]byte(value), salt, 3, 64*1024, 2, 32)
}

func (Argon) Hash(value string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	return prefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(derive(value, salt))
}

func (Argon) Matches(value, encoded string) bool {
	a, b, ok := strings.Cut(strings.TrimPrefix(encoded, prefix), "$")
	salt, err := base64.RawStdEncoding.DecodeString(a)
	hash, e := base64.RawStdEncoding.DecodeString(b)
	if !ok || !strings.HasPrefix(encoded, prefix) || err != nil || e != nil || len(salt) != 16 || len(hash) != 32 {
		// Неизвестный логин требует той же вычислительной работы.
		derive(value, make([]byte, 16))
		return false
	}
	return subtle.ConstantTimeCompare(hash, derive(value, salt)) == 1
}
