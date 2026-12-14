package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// Auth uses a random signing key per server process. Restarting the server
// invalidates its sessions, including sessions for any previous password.
type Auth struct {
	enabled  bool
	password [32]byte
	key      [32]byte
}
type claims struct {
	Exp      int64  `json:"exp"`
	Password string `json:"password_hash"`
}

func NewAuth(password string) (*Auth, error) {
	a := &Auth{enabled: password != "", password: sha256.Sum256([]byte(password))}
	if _, err := rand.Read(a.key[:]); err != nil {
		return nil, err
	}
	return a, nil
}

const jwtHeader = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9"

func (a *Auth) signature(data string) []byte {
	mac := hmac.New(sha256.New, a.key[:])
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (a *Auth) token(now time.Time) string {
	payload, _ := json.Marshal(claims{Exp: now.Add(8 * time.Hour).Unix(), Password: hex.EncodeToString(a.password[:])})
	data := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	return data + "." + base64.RawURLEncoding.EncodeToString(a.signature(data))
}

func (a *Auth) valid(token string, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, a.signature(parts[0]+"."+parts[1])) {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var c claims
	if json.Unmarshal(payload, &c) != nil || c.Exp <= now.Unix() {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Password), []byte(hex.EncodeToString(a.password[:]))) == 1
}

func (a *Auth) SignIn(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decode(w, r, &input); err != nil {
		fail(w, 400, err.Error())
		return
	}
	supplied := sha256.Sum256([]byte(input.Password))
	if !a.enabled || subtle.ConstantTimeCompare(supplied[:], a.password[:]) != 1 {
		fail(w, 401, "Неверный пароль")
		return
	}
	writeJSON(w, 200, map[string]string{"token": a.token(time.Now())})
}

func (a *Auth) Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.enabled {
			cookie, err := r.Cookie("token")
			if err != nil || !a.valid(cookie.Value, time.Now()) {
				fail(w, 401, "Требуется аутентификация")
				return
			}
		}
		next(w, r)
	}
}
