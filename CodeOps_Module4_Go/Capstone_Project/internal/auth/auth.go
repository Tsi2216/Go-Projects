package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Claims struct {
	UserID       string `json:"sub"`
	Role         string `json:"role"`
	TokenUse     string `json:"typ"`
	TokenID      string `json:"jti,omitempty"`
	RestaurantID string `json:"restaurant_id,omitempty"`
	Expires      int64  `json:"exp"`
}

var ErrToken = errors.New("invalid or expired token")

func Issue(secret []byte, c Claims) string {
	b, _ := json.Marshal(c)
	body := base64.RawURLEncoding.EncodeToString(b)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func Verify(secret []byte, token string) (Claims, error) {
	var c Claims
	p := strings.Split(token, ".")
	if len(p) != 2 {
		return c, ErrToken
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(p[0]))
	sig, e := base64.RawURLEncoding.DecodeString(p[1])
	if e != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return c, ErrToken
	}
	b, e := base64.RawURLEncoding.DecodeString(p[0])
	if e != nil || json.Unmarshal(b, &c) != nil || c.Expires < time.Now().Unix() {
		return Claims{}, ErrToken
	}
	return c, nil
}
