package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/habitshaper/api/internal/domain"
)

// reminderGrace is how late a reminder may still go out. A tick missed during
// a deploy or restart is caught up on the next one, but a reminder an hour
// late would be noise, so anything older is skipped.
const reminderGrace = 10 * time.Minute

type SubscribeInput struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// ReminderService owns Web Push: device subscriptions, and the scheduler tick
// that turns due reminders into notifications.
type ReminderService struct {
	repo      ReminderRepository
	sender    PushSender
	publicKey string
	clock     Clock
	log       *slog.Logger
}

func NewReminderService(repo ReminderRepository, sender PushSender, publicKey string, clock Clock, log *slog.Logger) *ReminderService {
	return &ReminderService{repo: repo, sender: sender, publicKey: publicKey, clock: clock, log: log}
}

// PublicKey is the VAPID application server key the browser subscribes with.
func (s *ReminderService) PublicKey() string { return s.publicKey }

func (s *ReminderService) Subscribe(ctx context.Context, userID int64, in SubscribeInput) error {
	errs := fieldErrors{}
	// Push services are always HTTPS; anything else is not a subscription
	// and must not become a URL the server POSTs to.
	if u, err := url.Parse(in.Endpoint); err != nil || u.Scheme != "https" || u.Host == "" || len(in.Endpoint) > 2048 {
		errs.add("endpoint", "Not a valid push subscription")
	}
	if in.P256dh == "" || in.Auth == "" || len(in.P256dh) > 256 || len(in.Auth) > 256 {
		errs.add("keys", "Not a valid push subscription")
	}
	if err := errs.err(); err != nil {
		return err
	}
	return s.repo.SaveSubscription(ctx, domain.PushSubscription{
		UserID: userID, Endpoint: in.Endpoint, P256dh: in.P256dh, Auth: in.Auth,
	})
}

func (s *ReminderService) Unsubscribe(ctx context.Context, userID int64, endpoint string) error {
	return s.repo.DeleteSubscription(ctx, userID, endpoint)
}

// SendTest pushes a confirmation to every device of the user, so they can
// see that notifications actually arrive before relying on them.
func (s *ReminderService) SendTest(ctx context.Context, userID int64, locale string) (int, error) {
	subs, err := s.repo.Subscriptions(ctx, userID)
	if err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		return 0, domain.NewConflict("Turn on reminders on this device first", nil)
	}
	text := reminderTexts[normalizeLocale(locale)]
	return s.deliver(ctx, subs, notification{Title: text.testTitle, Body: text.testBody, URL: "/", Tag: "test"}), nil
}

// Run ticks once a minute until ctx is cancelled. Errors are logged, never
// fatal: a database blip must not stop tomorrow's reminders.
func (s *ReminderService) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if n, err := s.Tick(ctx); err != nil {
			s.log.Error("reminder tick failed", "err", err)
		} else if n > 0 {
			s.log.Info("reminders sent", "notifications", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick claims every due reminder and sends one notification per user,
// listing all of that user's habits due in this tick.
func (s *ReminderService) Tick(ctx context.Context) (int, error) {
	due, err := s.repo.ClaimDue(ctx, s.clock(), reminderGrace)
	if err != nil || len(due) == 0 {
		return 0, err
	}

	byUser := map[int64][]domain.DueReminder{}
	for _, d := range due {
		byUser[d.UserID] = append(byUser[d.UserID], d)
	}

	sent := 0
	for userID, reminders := range byUser {
		subs, err := s.repo.Subscriptions(ctx, userID)
		if err != nil {
			return sent, err
		}
		sent += s.deliver(ctx, subs, reminderNotification(reminders))
	}
	return sent, nil
}

// deliver sends n to every subscription, pruning the ones the push service
// says are gone. One failing device never blocks the others.
func (s *ReminderService) deliver(ctx context.Context, subs []domain.PushSubscription, n notification) int {
	payload, _ := json.Marshal(n)
	sent := 0
	for _, sub := range subs {
		err := s.sender.Send(ctx, sub, payload)
		switch {
		case err == nil:
			sent++
		case errors.Is(err, ErrSubscriptionGone):
			if derr := s.repo.DeleteDeadSubscription(ctx, sub.Endpoint); derr != nil {
				s.log.Warn("could not prune dead push subscription", "err", derr)
			}
		default:
			s.log.Warn("push delivery failed", "err", err, "user_id", sub.UserID)
		}
	}
	return sent
}

// notification is the JSON the service worker receives (see public/push-sw.js).
type notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

type texts struct {
	buildOne, breakOne, many, more, testTitle, testBody string
}

// Notifications are worded on the server because they arrive when the app is
// closed; the device's locale was recorded for exactly this.
var reminderTexts = map[string]texts{
	"en": {
		buildOne: "Time for %s", breakOne: "Stay strong with %s today",
		many: "%d habits are waiting for you", more: " and %d more",
		testTitle: "Reminders are on ✓", testBody: "This is how your daily reminders will look.",
	},
	"id": {
		buildOne: "Saatnya %s", breakOne: "Tetap kuat soal %s hari ini",
		many: "%d habit menunggumu", more: " dan %d lainnya",
		testTitle: "Pengingat aktif ✓", testBody: "Begini tampilan pengingat harianmu.",
	},
}

func normalizeLocale(l string) string {
	if _, ok := reminderTexts[l]; ok {
		return l
	}
	return "en"
}

func reminderNotification(due []domain.DueReminder) notification {
	sort.Slice(due, func(i, j int) bool { return due[i].HabitName < due[j].HabitName })
	t := reminderTexts[normalizeLocale(due[0].Locale)]

	if len(due) == 1 {
		d := due[0]
		title := fmt.Sprintf(t.buildOne, d.HabitName)
		if d.HabitType == domain.HabitBreak {
			title = fmt.Sprintf(t.breakOne, d.HabitName)
		}
		return notification{Title: title, Body: "Habit Shaper", URL: "/habits/" + strconv.FormatInt(d.HabitID, 10), Tag: "reminder"}
	}

	names := make([]string, 0, 3)
	for _, d := range due[:min(3, len(due))] {
		names = append(names, d.HabitName)
	}
	body := strings.Join(names, ", ")
	if len(due) > 3 {
		body += fmt.Sprintf(t.more, len(due)-3)
	}
	return notification{Title: fmt.Sprintf(t.many, len(due)), Body: body, URL: "/", Tag: "reminder"}
}
