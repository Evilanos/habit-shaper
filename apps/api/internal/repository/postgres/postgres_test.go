package postgres_test

// Integration tests for the SQL in this package, against a real PostgreSQL.
//
// They need TEST_DATABASE_URL pointing at a database they may wipe: the
// public schema is dropped and re-migrated before the run. Without it the
// tests skip locally, but FAIL under CI — a green build that tested nothing
// is worse than a red one.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/repository/postgres"
	"github.com/habitshaper/api/internal/service"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			println("TEST_DATABASE_URL is not set in CI; refusing to skip the PostgreSQL tests")
			os.Exit(1)
		}
		println("SKIP postgres integration tests: set TEST_DATABASE_URL to run them")
		os.Exit(0)
	}

	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var err error
	if pool, err = postgres.Connect(ctx, url, log); err != nil {
		println("cannot reach the test database:", err.Error())
		os.Exit(1)
	}
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		println("reset schema:", err.Error())
		os.Exit(1)
	}
	// Twice on purpose: the second run must be a no-op, as on every reboot.
	for i := 0; i < 2; i++ {
		if err := postgres.Migrate(ctx, pool, log); err != nil {
			println("migrate:", err.Error())
			os.Exit(1)
		}
	}
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

type repos struct {
	users  *postgres.UserRepo
	habits *postgres.HabitRepo
	logs   *postgres.LogRepo
	goals  *postgres.GoalRepo
}

func newRepos() repos {
	return repos{postgres.NewUserRepo(pool), postgres.NewHabitRepo(pool), postgres.NewLogRepo(pool), postgres.NewGoalRepo(pool)}
}

var ctx = context.Background()

// user creates an account with a unique email so tests never collide.
func user(t *testing.T, r repos) domain.User {
	t.Helper()
	counter++
	email := strings.ToLower(t.Name()) + "-" + strconv.Itoa(counter) + "@example.com"
	u, err := r.users.Create(ctx, email, "hash", nil)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

var counter int

func habit(t *testing.T, r repos, owner int64, kind domain.HabitType, createdOn string) domain.Habit {
	t.Helper()
	desc := "why it matters"
	h, err := r.habits.Create(ctx, domain.Habit{
		UserID: owner, Name: "Habit", Type: kind, Description: &desc, CreatedOn: domain.MustParseDate(createdOn),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestUsers(t *testing.T) {
	r := newRepos()
	name := "Ana"
	u, err := r.users.Create(ctx, "ana-users@example.com", "hash1", &name)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.TokenVersion != 0 || u.DisplayName == nil || *u.DisplayName != "Ana" {
		t.Fatalf("created user: %+v", u)
	}

	if _, err := r.users.Create(ctx, "ana-users@example.com", "x", nil); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("duplicate email: %v, want ErrDuplicate", err)
	}
	if _, err := r.users.FindByEmail(ctx, "nobody@example.com"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing email: %v, want ErrNotFound", err)
	}

	changed, err := r.users.UpdatePassword(ctx, u.ID, "hash2")
	if err != nil || changed.PasswordHash != "hash2" || changed.TokenVersion != 1 {
		t.Fatalf("password change must bump token_version: %+v %v", changed, err)
	}
	revoked, err := r.users.RevokeSessions(ctx, u.ID)
	if err != nil || revoked.TokenVersion != 2 || revoked.PasswordHash != "hash2" {
		t.Fatalf("revoke: %+v %v", revoked, err)
	}
	if _, err := r.users.UpdatePassword(ctx, 999_999, "h"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("password change on a missing user: %v", err)
	}

	cleared, err := r.users.UpdateDisplayName(ctx, u.ID, nil)
	if err != nil || cleared.DisplayName != nil {
		t.Fatalf("clearing display name: %+v %v", cleared, err)
	}
}

func TestDeletingAUserCascades(t *testing.T) {
	r := newRepos()
	u := user(t, r)
	h := habit(t, r, u.ID, domain.HabitBuild, "2026-06-01")
	if _, err := r.logs.Upsert(ctx, u.ID, domain.HabitLog{HabitID: h.ID, Date: domain.MustParseDate("2026-06-02"), Status: domain.LogCompleted}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.goals.Create(ctx, domain.Goal{UserID: u.ID, HabitID: h.ID, Title: "g", Status: domain.GoalActive, CreatedOn: domain.MustParseDate("2026-06-01")}); err != nil {
		t.Fatal(err)
	}

	if err := r.users.Delete(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM habits WHERE user_id = $1) + (SELECT count(*) FROM habit_logs WHERE user_id = $1) + (SELECT count(*) FROM goals WHERE user_id = $1)`,
		u.ID).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d rows survived deleting their owner", left)
	}
	if err := r.users.Delete(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestHabits(t *testing.T) {
	r := newRepos()
	owner, other := user(t, r), user(t, r)
	h := habit(t, r, owner.ID, domain.HabitBreak, "2026-02-28")

	got, err := r.habits.Get(ctx, owner.ID, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The calendar day must survive the round trip through DATE untouched.
	if got.CreatedOn.String() != "2026-02-28" || got.Type != domain.HabitBreak || got.ArchivedAt != nil {
		t.Fatalf("round trip: %+v", got)
	}
	if _, err := r.habits.Get(ctx, other.ID, h.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another user read the habit: %v", err)
	}

	// A partial update touches only the fields it carries.
	renamed, err := r.habits.Update(ctx, owner.ID, h.ID, service.HabitPatch{Name: domain.Some("Renamed")})
	if err != nil || renamed.Name != "Renamed" || renamed.Description == nil {
		t.Fatalf("rename kept the description? %+v %v", renamed, err)
	}
	cleared, err := r.habits.Update(ctx, owner.ID, h.ID, service.HabitPatch{Description: domain.Some[*string](nil)})
	if err != nil || cleared.Description != nil || cleared.Name != "Renamed" {
		t.Fatalf("explicit null must clear: %+v %v", cleared, err)
	}

	archived, err := r.habits.Update(ctx, owner.ID, h.ID, service.HabitPatch{Archived: domain.Some(true)})
	if err != nil || archived.ArchivedAt == nil {
		t.Fatalf("archive: %+v %v", archived, err)
	}
	again, _ := r.habits.Update(ctx, owner.ID, h.ID, service.HabitPatch{Archived: domain.Some(true)})
	if !again.ArchivedAt.Equal(*archived.ArchivedAt) {
		t.Fatalf("archiving twice moved archived_at")
	}

	active, _ := r.habits.List(ctx, owner.ID, false)
	all, _ := r.habits.List(ctx, owner.ID, true)
	if len(active) != 0 || len(all) != 1 {
		t.Fatalf("list: active=%d all=%d", len(active), len(all))
	}

	if _, err := r.habits.Update(ctx, other.ID, h.ID, service.HabitPatch{Name: domain.Some("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another user updated the habit: %v", err)
	}
	if err := r.habits.Delete(ctx, other.ID, h.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another user deleted the habit: %v", err)
	}
	if err := r.habits.Delete(ctx, owner.ID, h.ID); err != nil {
		t.Fatal(err)
	}
}

func TestLogs(t *testing.T) {
	r := newRepos()
	owner, other := user(t, r), user(t, r)
	h := habit(t, r, owner.ID, domain.HabitBuild, "2026-06-01")
	day := domain.MustParseDate("2026-06-05")

	first, err := r.logs.Upsert(ctx, owner.ID, domain.HabitLog{HabitID: h.ID, Date: day, Status: domain.LogCompleted})
	if err != nil {
		t.Fatal(err)
	}
	note := "felt great"
	second, err := r.logs.Upsert(ctx, owner.ID, domain.HabitLog{HabitID: h.ID, Date: day, Status: domain.LogCompleted, Note: &note})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Note == nil || *second.Note != note || second.Date != day {
		t.Fatalf("upsert must update the same row: %+v vs %+v", first, second)
	}

	for _, d := range []string{"2026-06-02", "2026-06-08"} {
		if _, err := r.logs.Upsert(ctx, owner.ID, domain.HabitLog{HabitID: h.ID, Date: domain.MustParseDate(d), Status: domain.LogCompleted}); err != nil {
			t.Fatal(err)
		}
	}

	from, to := domain.MustParseDate("2026-06-03"), domain.MustParseDate("2026-06-08")
	ranged, err := r.logs.ListForHabits(ctx, owner.ID, []int64{h.ID}, service.LogRange{From: &from, To: &to})
	if err != nil || len(ranged) != 2 || ranged[0].Date.String() != "2026-06-05" || ranged[1].Date.String() != "2026-06-08" {
		t.Fatalf("range is inclusive and ordered: %+v %v", ranged, err)
	}
	all, _ := r.logs.ListForHabits(ctx, owner.ID, []int64{h.ID}, service.LogRange{})
	if len(all) != 3 {
		t.Fatalf("open range: %d rows", len(all))
	}

	if leaked, _ := r.logs.ListForHabits(ctx, other.ID, []int64{h.ID}, service.LogRange{}); len(leaked) != 0 {
		t.Fatalf("another user read %d logs by guessing the habit id", len(leaked))
	}
	if err := r.logs.Delete(ctx, other.ID, h.ID, day); err != nil {
		t.Fatal(err)
	}
	if still, _ := r.logs.ListForHabits(ctx, owner.ID, []int64{h.ID}, service.LogRange{}); len(still) != 3 {
		t.Fatalf("another user deleted a log")
	}
	if err := r.logs.Delete(ctx, owner.ID, h.ID, day); err != nil {
		t.Fatal(err)
	}
	if after, _ := r.logs.ListForHabits(ctx, owner.ID, []int64{h.ID}, service.LogRange{}); len(after) != 2 {
		t.Fatalf("delete left %d rows, want 2", len(after))
	}
}

func TestClaimDueReminders(t *testing.T) {
	r := newRepos()
	reminders := postgres.NewReminderRepo(pool)
	jakarta, _ := time.LoadLocation("Asia/Jakarta")
	at := func(s string) time.Time { tm, _ := time.ParseInLocation("2006-01-02 15:04", s, jakarta); return tm }

	u := user(t, r)
	if _, err := r.users.UpdateDevice(ctx, u.ID, "Asia/Jakarta", "id"); err != nil {
		t.Fatal(err)
	}
	mk := func(name string, kind domain.HabitType, clock string) domain.Habit {
		h, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: name, Type: kind,
			CreatedOn: domain.MustParseDate("2026-06-01"), ReminderTime: &clock})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	morning := mk("Meditasi", domain.HabitBuild, "07:00")
	done := mk("Baca", domain.HabitBuild, "07:00")
	night := mk("Rokok", domain.HabitBreak, "23:58")
	if morning.ReminderTime == nil || *morning.ReminderTime != "07:00" {
		t.Fatalf("reminder_time round trip: %v", morning.ReminderTime)
	}
	if _, err := r.logs.Upsert(ctx, u.ID, domain.HabitLog{HabitID: done.ID, Date: domain.MustParseDate("2026-06-10"), Status: domain.LogCompleted}); err != nil {
		t.Fatal(err)
	}

	claim := func(when time.Time) []domain.DueReminder {
		t.Helper()
		due, err := reminders.ClaimDue(ctx, when, 10*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return due
	}

	// No device subscribed yet: nothing is claimed, so nothing is lost.
	if due := claim(at("2026-06-10 07:00")); len(due) != 0 {
		t.Fatalf("claimed %d reminders for a user with no device", len(due))
	}
	if err := reminders.SaveSubscription(ctx, domain.PushSubscription{UserID: u.ID, Endpoint: "https://push.example/" + t.Name(), P256dh: "k", Auth: "a"}); err != nil {
		t.Fatal(err)
	}

	due := claim(at("2026-06-10 07:05"))
	if len(due) != 1 || due[0].HabitID != morning.ID || due[0].Locale != "id" || due[0].LocalDate.String() != "2026-06-10" {
		t.Fatalf("07:05 Jakarta: %+v (the checked-off habit must be skipped)", due)
	}
	if again := claim(at("2026-06-10 07:06")); len(again) != 0 {
		t.Fatalf("claimed the same reminder twice: %+v", again)
	}

	late := claim(at("2026-06-11 00:03"))
	if len(late) != 1 || late[0].HabitID != night.ID || late[0].LocalDate.String() != "2026-06-10" {
		t.Fatalf("23:58 reminder caught at 00:03 must belong to the previous day: %+v", late)
	}

	if _, err := r.habits.Update(ctx, u.ID, morning.ID, service.HabitPatch{ReminderTime: domain.Some[*string](nil)}); err != nil {
		t.Fatal(err)
	}
	// Next morning: "Baca" (checked only yesterday) is due again; the cleared
	// "Meditasi" must not be.
	next := claim(at("2026-06-11 07:00"))
	if len(next) != 1 || next[0].HabitID != done.ID {
		t.Fatalf("next morning: %+v (only the still-scheduled habit should fire)", next)
	}
}

func TestHabitScheduleRoundTripAndConstraints(t *testing.T) {
	r := newRepos()
	u := user(t, r)
	monWedFri := domain.Schedule{Kind: domain.ScheduleWeekdays, Days: 0b0010101}

	h, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Gym", Type: domain.HabitBuild,
		CreatedOn: domain.MustParseDate("2026-06-01"), Schedule: monWedFri})
	if err != nil {
		t.Fatal(err)
	}
	if h.Schedule != monWedFri {
		t.Fatalf("weekdays round trip: %+v", h.Schedule)
	}

	weekly := domain.Schedule{Kind: domain.ScheduleWeekly, PerWeek: 3}
	h, err = r.habits.Update(ctx, u.ID, h.ID, service.HabitPatch{Schedule: domain.Some(weekly)})
	if err != nil || h.Schedule != weekly {
		t.Fatalf("weekly via update: %+v %v", h.Schedule, err)
	}
	daily, _ := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Read", Type: domain.HabitBuild,
		CreatedOn: domain.MustParseDate("2026-06-01")})
	if daily.Schedule.Kind != domain.ScheduleDaily {
		t.Fatalf("the default must be daily: %+v", daily.Schedule)
	}

	// The schema refuses what the service would never send.
	if _, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Smoke", Type: domain.HabitBreak,
		CreatedOn: domain.MustParseDate("2026-06-01"), Schedule: weekly}); err == nil {
		t.Fatalf("a weekly break habit reached the database")
	}
	if _, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Odd", Type: domain.HabitBuild,
		CreatedOn: domain.MustParseDate("2026-06-01"), Schedule: domain.Schedule{Kind: domain.ScheduleWeekly, PerWeek: 9}}); err == nil {
		t.Fatalf("9 days a week reached the database")
	}

	// Goals see the habit's schedule through the join.
	id, _ := r.goals.Create(ctx, domain.Goal{UserID: u.ID, HabitID: h.ID, Title: "g", Status: domain.GoalActive,
		CreatedOn: domain.MustParseDate("2026-06-01")})
	if g, _ := r.goals.Get(ctx, u.ID, id); g.HabitSchedule != weekly {
		t.Fatalf("goal lost the habit's schedule: %+v", g.HabitSchedule)
	}
}

func TestRemindersHonourSchedules(t *testing.T) {
	r := newRepos()
	reminders := postgres.NewReminderRepo(pool)
	u := user(t, r)
	if _, err := r.users.UpdateDevice(ctx, u.ID, "UTC", "en"); err != nil {
		t.Fatal(err)
	}
	_ = reminders.SaveSubscription(ctx, domain.PushSubscription{UserID: u.ID, Endpoint: "https://push.example/" + t.Name(), P256dh: "k", Auth: "a"})
	at := "09:00"
	mk := func(name string, s domain.Schedule) domain.Habit {
		h, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: name, Type: domain.HabitBuild,
			CreatedOn: domain.MustParseDate("2026-12-01"), ReminderTime: &at, Schedule: s})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	weekdaysOnly := mk("Work out", domain.Schedule{Kind: domain.ScheduleWeekdays, Days: 0b0011111})
	twice := mk("Swim", domain.Schedule{Kind: domain.ScheduleWeekly, PerWeek: 2})
	for _, day := range []string{"2026-12-07", "2026-12-08"} { // Mon, Tue: weekly target met
		_, _ = r.logs.Upsert(ctx, u.ID, domain.HabitLog{HabitID: twice.ID, Date: domain.MustParseDate(day), Status: domain.LogCompleted})
	}

	ids := func(due []domain.DueReminder) map[int64]bool {
		out := map[int64]bool{}
		for _, d := range due {
			out[d.HabitID] = true
		}
		return out
	}

	// Saturday 12th: the weekday habit is off; the weekly one is already met.
	sat, err := reminders.ClaimDue(ctx, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(sat); got[weekdaysOnly.ID] || got[twice.ID] {
		t.Fatalf("Saturday: %+v", sat)
	}

	// Monday 14th: a new week; both are due.
	mon, _ := reminders.ClaimDue(ctx, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), 10*time.Minute)
	if got := ids(mon); !got[weekdaysOnly.ID] || !got[twice.ID] {
		t.Fatalf("Monday: %+v", mon)
	}
}

func TestTargetChangesRederiveStatuses(t *testing.T) {
	r := newRepos()
	u := user(t, r)
	h, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Read", Type: domain.HabitBuild,
		CreatedOn: domain.MustParseDate("2026-06-01")})
	if err != nil {
		t.Fatal(err)
	}
	put := func(day string, status domain.LogStatus, amount *int) {
		t.Helper()
		if _, err := r.logs.Upsert(ctx, u.ID, domain.HabitLog{HabitID: h.ID, Date: domain.MustParseDate(day), Status: status, Amount: amount}); err != nil {
			t.Fatal(err)
		}
	}
	n := func(v int) *int { return &v }
	put("2026-06-01", domain.LogCompleted, nil) // a plain check-in from before the habit was measurable

	h, err = r.habits.Update(ctx, u.ID, h.ID, service.HabitPatch{Target: domain.Some(&domain.Quantity{Amount: 20, Unit: "pages"})})
	if err != nil || h.Target == nil || h.Target.Amount != 20 || h.Target.Unit != "pages" {
		t.Fatalf("target round trip: %+v %v", h.Target, err)
	}
	put("2026-06-02", domain.LogCompleted, n(25))
	put("2026-06-03", domain.LogPartial, n(10))

	statuses := func() map[string]domain.LogStatus {
		logs, _ := r.logs.ListForHabits(ctx, u.ID, []int64{h.ID}, service.LogRange{})
		out := map[string]domain.LogStatus{}
		for _, l := range logs {
			out[l.Date.String()] = l.Status
		}
		return out
	}

	if _, err := r.habits.Update(ctx, u.ID, h.ID, service.HabitPatch{Target: domain.Some(&domain.Quantity{Amount: 30, Unit: "pages"})}); err != nil {
		t.Fatal(err)
	}
	got := statuses()
	if got["2026-06-01"] != domain.LogCompleted || got["2026-06-02"] != domain.LogPartial || got["2026-06-03"] != domain.LogPartial {
		t.Fatalf("after raising the target to 30: %v", got)
	}

	if _, err := r.habits.Update(ctx, u.ID, h.ID, service.HabitPatch{Target: domain.Some[*domain.Quantity](nil)}); err != nil {
		t.Fatal(err)
	}
	if got := statuses(); got["2026-06-02"] != domain.LogCompleted || got["2026-06-03"] != domain.LogCompleted {
		t.Fatalf("with no target any logged amount is a done day: %v", got)
	}

	// The schema keeps measurable break habits out.
	if _, err := r.habits.Create(ctx, domain.Habit{UserID: u.ID, Name: "Smoke", Type: domain.HabitBreak,
		CreatedOn: domain.MustParseDate("2026-06-01"), Target: &domain.Quantity{Amount: 5, Unit: "x"}}); err == nil {
		t.Fatalf("a measurable break habit reached the database")
	}
}

func TestVAPIDSettingIsCreatedOnce(t *testing.T) {
	calls := 0
	gen := func() (string, error) { calls++; return "value-" + strconv.Itoa(calls), nil }
	first, err := postgres.LoadOrCreateSetting(ctx, pool, "test_setting", gen)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := postgres.LoadOrCreateSetting(ctx, pool, "test_setting", gen)
	if first != "value-1" || second != first || calls != 1 {
		t.Fatalf("setting regenerated on second boot: %q then %q (%d calls)", first, second, calls)
	}
}

func TestGoals(t *testing.T) {
	r := newRepos()
	owner, other := user(t, r), user(t, r)
	h := habit(t, r, owner.ID, domain.HabitBreak, "2026-05-01")
	target := 21
	deadline := domain.MustParseDate("2026-07-01")

	id, err := r.goals.Create(ctx, domain.Goal{
		UserID: owner.ID, HabitID: h.ID, Title: "Three clean weeks",
		TargetDays: &target, TargetDate: &deadline, Status: domain.GoalActive,
		CreatedOn: domain.MustParseDate("2026-05-10"),
	})
	if err != nil {
		t.Fatal(err)
	}
	g, err := r.goals.Get(ctx, owner.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	if g.HabitName != "Habit" || g.HabitType != domain.HabitBreak || g.HabitCreatedOn.String() != "2026-05-01" ||
		g.CreatedOn.String() != "2026-05-10" ||
		g.TargetDate == nil || g.TargetDate.String() != "2026-07-01" || *g.TargetDays != 21 {
		t.Fatalf("goal with joined habit: %+v", g)
	}

	if err := r.goals.Update(ctx, owner.ID, id, service.GoalPatch{
		Status: domain.Some(domain.GoalAbandoned), TargetDate: domain.Some[*domain.Date](nil),
	}); err != nil {
		t.Fatal(err)
	}
	list, err := r.goals.List(ctx, owner.ID)
	if err != nil || len(list) != 1 || list[0].Status != domain.GoalAbandoned || list[0].TargetDate != nil {
		t.Fatalf("list after update: %+v %v", list, err)
	}

	// Achieved is derived, never stored; the schema refuses it outright.
	if err := r.goals.Update(ctx, owner.ID, id, service.GoalPatch{Status: domain.Some(domain.GoalAchieved)}); err == nil {
		t.Fatalf("the database accepted a stored 'achieved' status")
	}

	if _, err := r.goals.Get(ctx, other.ID, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another user read the goal: %v", err)
	}
	if err := r.goals.Update(ctx, other.ID, id, service.GoalPatch{Title: domain.Some("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another user updated the goal: %v", err)
	}
	if err := r.goals.Delete(ctx, owner.ID, id); err != nil {
		t.Fatal(err)
	}
}
