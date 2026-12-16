package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

// deviceKeys makes the key material a real browser would hand over: a P-256
// public key and a 16-byte auth secret, both base64url.
func deviceKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(priv.PublicKey().Bytes()), enc.EncodeToString(secret)
}

func TestSendEncryptsAndSigns(t *testing.T) {
	var got *http.Request
	var body []byte
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()

	stored, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := ParseKeys(stored)
	if err != nil {
		t.Fatal(err)
	}
	sender := NewSender(keys, "mailto:test@example.com")
	sender.client = srv.Client()

	p256dh, auth := deviceKeys(t)
	sub := domain.PushSubscription{Endpoint: srv.URL + "/push/abc", P256dh: p256dh, Auth: auth}
	payload := []byte(`{"title":"Time for Meditate"}`)

	if err := sender.Send(context.Background(), sub, payload); err != nil {
		t.Fatalf("send: %v", err)
	}

	if enc := got.Header.Get("Content-Encoding"); enc != "aes128gcm" {
		t.Errorf("Content-Encoding = %q, want aes128gcm (RFC 8291)", enc)
	}
	if a := got.Header.Get("Authorization"); !strings.HasPrefix(a, "vapid t=") || !strings.Contains(a, "k="+keys.Public) {
		t.Errorf("Authorization header is not a VAPID signature for our key: %q", a)
	}
	if ttl := got.Header.Get("TTL"); ttl != "14400" {
		t.Errorf("TTL = %q, want 14400 (4 hours)", ttl)
	}
	if strings.Contains(string(body), "Meditate") || len(body) <= len(payload) {
		t.Errorf("the payload left the server unencrypted")
	}

	status = http.StatusGone
	if err := sender.Send(context.Background(), sub, payload); !errors.Is(err, service.ErrSubscriptionGone) {
		t.Fatalf("410 from the push service: %v, want ErrSubscriptionGone", err)
	}
	status = http.StatusInternalServerError
	if err := sender.Send(context.Background(), sub, payload); err == nil || errors.Is(err, service.ErrSubscriptionGone) {
		t.Fatalf("a 500 must be a retryable error, not 'gone': %v", err)
	}
}

func TestParseKeysRejectsGarbage(t *testing.T) {
	for _, bad := range []string{"", "{}", `{"public":"x"}`, "not json"} {
		if _, err := ParseKeys(bad); err == nil {
			t.Errorf("ParseKeys(%q) accepted unusable keys", bad)
		}
	}
}
