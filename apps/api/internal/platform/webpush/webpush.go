// Package webpush adapts github.com/SherClockHolmes/webpush-go to the
// service layer's PushSender port: VAPID signing, payload encryption, and
// translating "this subscription is gone" into service.ErrSubscriptionGone.
package webpush

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

// Keys is a VAPID key pair, base64url-encoded as browsers expect.
type Keys struct {
	Public  string `json:"public"`
	Private string `json:"private"`
}

// GenerateKeys creates a fresh VAPID key pair, serialised for storage.
func GenerateKeys() (string, error) {
	private, public, err := wp.GenerateVAPIDKeys()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(Keys{Public: public, Private: private})
	return string(b), err
}

func ParseKeys(stored string) (Keys, error) {
	var k Keys
	if err := json.Unmarshal([]byte(stored), &k); err != nil || k.Public == "" || k.Private == "" {
		return Keys{}, fmt.Errorf("stored VAPID keys are unreadable")
	}
	return k, nil
}

type Sender struct {
	keys    Keys
	subject string
	client  *http.Client
}

// NewSender signs pushes with keys. subject identifies the sender to push
// services ("mailto:..." or "https://..."); Apple rejects placeholders such
// as localhost, so production deployments should set a real one.
func NewSender(keys Keys, subject string) *Sender {
	return &Sender{keys: keys, subject: subject, client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Sender) Send(ctx context.Context, sub domain.PushSubscription, payload []byte) error {
	res, err := wp.SendNotificationWithContext(ctx, payload, &wp.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     wp.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &wp.Options{
		HTTPClient:      s.client,
		Subscriber:      s.subject,
		VAPIDPublicKey:  s.keys.Public,
		VAPIDPrivateKey: s.keys.Private,
		// A reminder that cannot be delivered within 4 hours is stale.
		TTL:     4 * 60 * 60,
		Urgency: wp.UrgencyNormal,
	})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)

	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return service.ErrSubscriptionGone
	case res.StatusCode >= 300:
		return fmt.Errorf("push service answered %d", res.StatusCode)
	}
	return nil
}
