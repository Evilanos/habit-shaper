package service_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/repository/memory"
	"github.com/habitshaper/api/internal/service"
)

// fakeSender records what would have been pushed, and can play a push
// service that has forgotten a subscription.
type fakeSender struct {
	sent []sentPush
	gone map[string]bool
}

type sentPush struct {
	endpoint string
	Title    string `json:"title"`
	Body     string `json:"body"`
	URL      string `json:"url"`
}

func (f *fakeSender) Send(_ context.Context, sub domain.PushSubscription, payload []byte) error {
	if f.gone[sub.Endpoint] {
		return service.ErrSubscriptionGone
	}
	p := sentPush{endpoint: sub.Endpoint}
	_ = json.Unmarshal(payload, &p)
	f.sent = append(f.sent, p)
	return nil
}

type fixture struct {
	t      *testing.T
	store  *memory.Store
	sender *fakeSender
	now    time.Time
	svc    *service.ReminderService
	user   domain.User
}

var ctx = context.Background()

// newFixture: a user in Jakarta (UTC+7) with one subscribed device.
func newFixture(t *testing.T, locale string) *fixture {
	f := &fixture{t: t, store: memory.New(), sender: &fakeSender{gone: map[string]bool{}}}
	f.svc = service.NewReminderService(f.store.Reminders(), f.sender, "pub", func() time.Time { return f.now },
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	u, _ := f.store.Users().Create(ctx, "a@example.com", "h", nil)
	f.user, _ = f.store.Users().UpdateDevice(ctx, u.ID, "Asia/Jakarta", locale)
	if err := f.svc.Subscribe(ctx, u.ID, service.SubscribeInput{Endpoint: "https://push.example/phone", P256dh: "k", Auth: "a"}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) habit(name string, kind domain.HabitType, at string) domain.Habit {
	h, err := f.store.Habits().Create(ctx, domain.Habit{
		UserID: f.user.ID, Name: name, Type: kind, CreatedOn: domain.MustParseDate("2026-06-01"), ReminderTime: &at,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return h
}

// at sets the clock to a Jakarta wall-clock time.
func (f *fixture) at(local string) {
	jakarta, _ := time.LoadLocation("Asia/Jakarta")
	f.now, _ = time.ParseInLocation("2006-01-02 15:04", local, jakarta)
}

func (f *fixture) tick() int {
	n, err := f.svc.Tick(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestReminderFiresAtLocalTimeExactlyOnce(t *testing.T) {
	f := newFixture(t, "en")
	h := f.habit("Meditate", domain.HabitBuild, "07:00")

	f.at("2026-06-10 06:59")
	if f.tick() != 0 {
		t.Fatalf("sent a minute early")
	}
	f.at("2026-06-10 07:00") // 00:00 UTC: the user's clock, not the server's, decides.
	if f.tick() != 1 {
		t.Fatalf("not sent at 07:00 Jakarta time")
	}
	got := f.sender.sent[0]
	if got.Title != "Time for Meditate" || got.URL != "/habits/"+itoa(h.ID) {
		t.Fatalf("notification: %+v", got)
	}

	f.at("2026-06-10 07:01")
	if f.tick() != 0 {
		t.Fatalf("the same reminder went out twice on one day")
	}
	f.at("2026-06-11 07:00")
	if f.tick() != 1 {
		t.Fatalf("tomorrow's reminder did not go out")
	}
}

func TestBuildHabitAlreadyDoneIsNotReminded(t *testing.T) {
	f := newFixture(t, "en")
	h := f.habit("Read", domain.HabitBuild, "20:00")
	_, _ = f.store.Logs().Upsert(ctx, f.user.ID, domain.HabitLog{HabitID: h.ID, Date: domain.MustParseDate("2026-06-10"), Status: domain.LogCompleted})

	f.at("2026-06-10 20:00")
	if f.tick() != 0 {
		t.Fatalf("reminded about a habit already checked today")
	}
}

func TestPartialProgressIsStillReminded(t *testing.T) {
	f := newFixture(t, "en")
	h := f.habit("Water", domain.HabitBuild, "18:00")
	half := 1000
	_, _ = f.store.Logs().Upsert(ctx, f.user.ID, domain.HabitLog{HabitID: h.ID, Date: domain.MustParseDate("2026-06-10"),
		Status: domain.LogPartial, Amount: &half})

	f.at("2026-06-10 18:00")
	if f.tick() != 1 {
		t.Fatalf("half a target is not done; the reminder should still go out")
	}
}

func TestDueHabitsAreGroupedIntoOneNotification(t *testing.T) {
	f := newFixture(t, "id")
	f.habit("Meditasi", domain.HabitBuild, "07:00")
	f.habit("Minum air", domain.HabitBuild, "07:00")
	f.habit("Rokok", domain.HabitBreak, "07:00")

	f.at("2026-06-10 07:00")
	if f.tick() != 1 {
		t.Fatalf("three habits due together should make one notification, got %d", len(f.sender.sent))
	}
	got := f.sender.sent[0]
	if got.Title != "3 habit menunggumu" || got.Body != "Meditasi, Minum air, Rokok" || got.URL != "/" {
		t.Fatalf("grouped Indonesian notification: %+v", got)
	}
}

func TestGraceWindowAndMidnight(t *testing.T) {
	f := newFixture(t, "en")
	f.habit("Late", domain.HabitBuild, "08:00")
	f.habit("Nightly", domain.HabitBreak, "23:58")

	f.at("2026-06-10 08:15") // the API was down from 07:55 to 08:15
	if f.tick() != 0 {
		t.Fatalf("a reminder 15 minutes late is noise, not help")
	}

	f.at("2026-06-11 00:03") // 23:58 belongs to yesterday's local date
	if f.tick() != 1 || f.sender.sent[0].Title != "Stay strong with Nightly today" {
		t.Fatalf("a reminder just before midnight was lost: %+v", f.sender.sent)
	}
}

func TestDeadSubscriptionsArePruned(t *testing.T) {
	f := newFixture(t, "en")
	f.habit("Meditate", domain.HabitBuild, "07:00")
	f.sender.gone["https://push.example/phone"] = true

	f.at("2026-06-10 07:00")
	f.tick()
	if subs, _ := f.store.Reminders().Subscriptions(ctx, f.user.ID); len(subs) != 0 {
		t.Fatalf("a subscription the push service reported gone was kept")
	}
}

func TestSubscribeRejectsNonPushURLs(t *testing.T) {
	f := newFixture(t, "en")
	for _, endpoint := range []string{"http://push.example/x", "file:///etc/passwd", "https://", "not a url"} {
		err := f.svc.Subscribe(ctx, f.user.ID, service.SubscribeInput{Endpoint: endpoint, P256dh: "k", Auth: "a"})
		if de, ok := domain.AsError(err); !ok || de.Kind != domain.KindValidation {
			t.Errorf("endpoint %q accepted: %v", endpoint, err)
		}
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
