package auth

import (
	"testing"
	"time"
)

func TestIssueVerifyAndTamper(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	token := Issue(secret, Claims{UserID: "u1", Role: "customer", Expires: time.Now().Add(time.Minute).Unix()})
	c, e := Verify(secret, token)
	if e != nil || c.UserID != "u1" {
		t.Fatalf("verify failed: %#v %v", c, e)
	}
	if _, e = Verify(secret, token+"x"); e == nil {
		t.Fatal("tampered token accepted")
	}
}
func TestExpiredTokenRejected(t *testing.T) {
	_, e := Verify([]byte("01234567890123456789012345678901"), Issue([]byte("01234567890123456789012345678901"), Claims{UserID: "u1", Expires: time.Now().Add(-time.Minute).Unix()}))
	if e == nil {
		t.Fatal("expired token accepted")
	}
}
