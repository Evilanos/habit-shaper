package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/platform/security"
	"github.com/habitshaper/api/internal/repository/memory"
	"github.com/habitshaper/api/internal/service"
	"github.com/habitshaper/api/internal/transport/httpapi"
)

// The whole HTTP stack against the in-memory store: real routing, middleware,
// JWT and services. Only the database is swapped out.

const today = "2026-06-10"

type harness struct {
	t     *testing.T
	srv   *httptest.Server
	store *memory.Store
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	store := memory.New()
	clock := service.Clock(func() time.Time { return time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC) })
	hasher := security.BcryptHasher{Cost: 4}
	tokens := security.NewJWT("test-secret-at-least-16", time.Hour)
	habits := service.NewHabitService(store.Habits(), store.Logs(), clock)

	api := httpapi.New(httpapi.Options{
		Services: httpapi.Services{
			Auth:     service.NewAuthService(store.Users(), hasher, tokens),
			Habits:   habits,
			Logs:     service.NewLogService(habits, store.Logs(), clock),
			Goals:    service.NewGoalService(store.Goals(), habits, store.Logs(), clock),
			Insights: service.NewInsightService(store.Habits(), store.Logs(), clock),
			Reminders: service.NewReminderService(store.Reminders(), &countingSender{}, "test-public-key", clock,
				slog.New(slog.NewTextHandler(io.Discard, nil))),
		},
		Tokens:        tokens,
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		AuthRateLimit: 1000,
	})
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return &harness{t: t, srv: srv, store: store}
}

type resp struct {
	status int
	body   map[string]any
}

func (r resp) errorCode() string {
	e, _ := r.body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func (r resp) field(name string) string {
	e, _ := r.body["error"].(map[string]any)
	f, _ := e["fields"].(map[string]any)
	v, _ := f[name].(string)
	return v
}

func (h *harness) do(method, path, token string, body any) resp {
	h.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, rdr)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	out := resp{status: res.StatusCode, body: map[string]any{}}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.body)
	}
	return out
}

func (h *harness) register(email string) string {
	h.t.Helper()
	r := h.do("POST", "/api/auth/register", "", map[string]any{"email": email, "password": "password123"})
	if r.status != 201 {
		h.t.Fatalf("register %s: %d %v", email, r.status, r.body)
	}
	return r.body["token"].(string)
}

func (h *harness) createHabit(token, name, kind string) int64 {
	h.t.Helper()
	r := h.do("POST", "/api/habits?date="+today, token, map[string]any{"name": name, "type": kind})
	if r.status != 201 {
		h.t.Fatalf("create habit: %d %v", r.status, r.body)
	}
	return int64(r.body["id"].(float64))
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

func TestAuthFlow(t *testing.T) {
	h := newHarness(t)

	token := h.register("Ana@Example.com")
	if r := h.do("GET", "/api/auth/me", token, nil); r.status != 200 || r.body["email"] != "ana@example.com" {
		t.Fatalf("me: %d %v", r.status, r.body)
	}

	dup := h.do("POST", "/api/auth/register", "", map[string]any{"email": "ana@example.com", "password": "password123"})
	if dup.status != 409 || dup.field("email") == "" {
		t.Fatalf("duplicate email: %d %v", dup.status, dup.body)
	}

	wrongPw := h.do("POST", "/api/auth/login", "", map[string]any{"email": "ana@example.com", "password": "nope-nope"})
	noUser := h.do("POST", "/api/auth/login", "", map[string]any{"email": "nobody@example.com", "password": "nope-nope"})
	if wrongPw.status != 401 || noUser.status != 401 {
		t.Fatalf("bad credentials: %d / %d", wrongPw.status, noUser.status)
	}
	if wrongPw.body["error"].(map[string]any)["message"] != noUser.body["error"].(map[string]any)["message"] {
		t.Fatalf("login responses reveal whether an email is registered")
	}

	weak := h.do("POST", "/api/auth/register", "", map[string]any{"email": "not-an-email", "password": "short"})
	if weak.status != 400 || weak.field("email") == "" || weak.field("password") == "" {
		t.Fatalf("validation should report every field: %v", weak.body)
	}

	// The same error in Indonesian: fields and message translated, code not.
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/auth/register", bytes.NewBufferString(`{"email":"x","password":"short"}`))
	req.Header.Set("Accept-Language", "id-ID,id;q=0.9")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var idBody struct {
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Fields  map[string]string `json:"fields"`
		} `json:"error"`
	}
	_ = json.NewDecoder(res.Body).Decode(&idBody)
	res.Body.Close()
	if idBody.Error.Code != "VALIDATION_ERROR" || idBody.Error.Fields["password"] != "Minimal 8 karakter" ||
		res.Header.Get("Content-Language") != "id" {
		t.Fatalf("Indonesian error: %+v (Content-Language %q)", idBody.Error, res.Header.Get("Content-Language"))
	}

	if r := h.do("GET", "/api/habits", "", nil); r.status != 401 {
		t.Fatalf("unauthenticated request: %d", r.status)
	}
	if r := h.do("GET", "/api/habits", "garbage", nil); r.status != 401 {
		t.Fatalf("garbage token: %d", r.status)
	}
}

func TestMarkingIsIdempotentAndScored(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	habit := h.createHabit(token, "Meditate", "build")

	for i := 0; i < 2; i++ {
		r := h.do("PUT", "/api/habits/"+id(habit)+"/logs/"+today+"?date="+today, token, nil)
		if r.status != 200 {
			t.Fatalf("mark: %d %v", r.status, r.body)
		}
		stats := r.body["stats"].(map[string]any)
		if stats["currentStreak"].(float64) != 1 || stats["weeklyWindowDays"].(float64) != 1 {
			t.Fatalf("stats after mark: %v", stats)
		}
	}
	if h.store.Count() != 1 {
		t.Fatalf("double tap created %d rows", h.store.Count())
	}

	list := h.do("GET", "/api/habits?date="+today, token, nil)
	habits := list.body["habits"].([]any)
	if len(habits) != 1 || habits[0].(map[string]any)["todayLog"] == nil {
		t.Fatalf("list: %v", list.body)
	}

	for i := 0; i < 2; i++ {
		r := h.do("DELETE", "/api/habits/"+id(habit)+"/logs/"+today+"?date="+today, token, nil)
		if r.status != 200 || r.body["stats"].(map[string]any)["currentStreak"].(float64) != 0 {
			t.Fatalf("unmark #%d: %d %v", i, r.status, r.body)
		}
	}

	future := h.do("PUT", "/api/habits/"+id(habit)+"/logs/2026-06-11?date="+today, token, nil)
	if future.status != 400 || future.field("date") == "" {
		t.Fatalf("future day accepted: %d %v", future.status, future.body)
	}
	before := h.do("PUT", "/api/habits/"+id(habit)+"/logs/2026-06-01?date="+today, token, nil)
	if before.status != 400 {
		t.Fatalf("day before creation accepted: %d", before.status)
	}
	farFuture := h.do("GET", "/api/habits?date=2026-06-20", token, nil)
	if farFuture.status != 400 {
		t.Fatalf("a client 'today' ten days ahead of the server was accepted")
	}
}

func TestTypeIsImmutable(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	habit := h.createHabit(token, "Smoking", "break")

	r := h.do("PATCH", "/api/habits/"+id(habit)+"?date="+today, token, map[string]any{"type": "build"})
	if r.status != 400 || r.field("type") == "" {
		t.Fatalf("type change: %d %v", r.status, r.body)
	}
	r = h.do("PATCH", "/api/habits/"+id(habit)+"?date="+today, token, map[string]any{"description": nil, "archived": true})
	if r.status != 200 || r.body["archivedAt"] == nil {
		t.Fatalf("archive: %d %v", r.status, r.body)
	}
	if r := h.do("PUT", "/api/habits/"+id(habit)+"/logs/"+today+"?date="+today, token, nil); r.status != 409 {
		t.Fatalf("logging an archived habit: %d", r.status)
	}
}

func TestOwnershipIsNotFoundNotForbidden(t *testing.T) {
	h := newHarness(t)
	alice := h.register("alice@example.com")
	bob := h.register("bob@example.com")
	habit := h.createHabit(alice, "Read", "build")
	path := "/api/habits/" + id(habit)

	checks := []struct{ method, path string }{
		{"GET", path + "?date=" + today},
		{"PATCH", path + "?date=" + today},
		{"DELETE", path},
		{"GET", path + "/logs"},
		{"PUT", path + "/logs/" + today + "?date=" + today},
		{"DELETE", path + "/logs/" + today + "?date=" + today},
	}
	for _, c := range checks {
		var body any
		if c.method == "PATCH" {
			body = map[string]any{"name": "Hijacked"}
		}
		if r := h.do(c.method, c.path, bob, body); r.status != 404 {
			t.Errorf("%s %s as another user: %d", c.method, c.path, r.status)
		}
	}

	goal := h.do("POST", "/api/goals?date="+today, bob, map[string]any{"habitId": habit, "title": "Steal"})
	if goal.status != 404 || goal.field("habitId") == "" {
		t.Fatalf("goal on someone else's habit: %d %v", goal.status, goal.body)
	}
	if r := h.do("GET", "/api/habits?date="+today, bob, nil); len(r.body["habits"].([]any)) != 0 {
		t.Fatalf("bob can see alice's habits")
	}
}

func firstGoal(r resp) map[string]any { return r.body["goals"].([]any)[0].(map[string]any) }

func TestGoalAchievementIsDerivedAndReadsNeverWrite(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	habit := h.createHabit(token, "Run", "build")

	g := h.do("POST", "/api/goals?date="+today, token, map[string]any{"habitId": habit, "title": "One day", "targetDays": 1})
	if g.status != 201 || g.body["status"] != "active" || g.body["progressRate"].(float64) != 0 || g.body["achievedOn"] != nil {
		t.Fatalf("create goal: %d %v", g.status, g.body)
	}
	goalID := int64(g.body["id"].(float64))

	h.do("PUT", "/api/habits/"+id(habit)+"/logs/"+today+"?date="+today, token, nil)
	got := firstGoal(h.do("GET", "/api/goals?date="+today, token, nil))
	if got["status"] != "achieved" || got["achievedOn"] != today || got["progressDays"].(float64) != 1 {
		t.Fatalf("goal after reaching target: %v", got)
	}

	// The read derived "achieved" without storing it.
	userID := int64(h.do("GET", "/api/auth/me", token, nil).body["id"].(float64))
	stored, _ := h.store.Goals().Get(context.Background(), userID, goalID)
	if stored.Status != domain.GoalActive {
		t.Fatalf("GET /goals wrote status %q to the store", stored.Status)
	}

	// Un-marking corrects the record: the day never happened, so neither did
	// the achievement.
	h.do("DELETE", "/api/habits/"+id(habit)+"/logs/"+today+"?date="+today, token, nil)
	if got := firstGoal(h.do("GET", "/api/goals?date="+today, token, nil)); got["status"] != "active" {
		t.Fatalf("goal after un-marking the only day: %v", got)
	}

	set := h.do("PATCH", "/api/goals/"+id(goalID)+"?date="+today, token, map[string]any{"status": "achieved"})
	if set.status != 400 || set.field("status") == "" {
		t.Fatalf("a client declared a goal achieved: %d %v", set.status, set.body)
	}

	bad := h.do("POST", "/api/goals?date="+today, token, map[string]any{"habitId": habit, "title": "", "targetDays": 0, "targetDate": "2026-01-01"})
	if bad.status != 400 || bad.field("title") == "" || bad.field("targetDays") == "" || bad.field("targetDate") == "" {
		t.Fatalf("goal validation: %v", bad.body)
	}
}

func TestBreakGoalStaysAchievedAfterASlip(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	userID := int64(h.do("GET", "/api/auth/me", token, nil).body["id"].(float64))

	// A break habit five clean days old; the API only creates habits "today",
	// so the history is put in place through the store.
	habit, err := h.store.Habits().Create(context.Background(), domain.Habit{
		UserID: userID, Name: "Smoking", Type: domain.HabitBreak, CreatedOn: domain.MustParseDate("2026-06-05"),
	})
	if err != nil {
		t.Fatal(err)
	}

	g := h.do("POST", "/api/goals?date="+today, token, map[string]any{"habitId": habit.ID, "title": "Three clean days", "targetDays": 3})
	if g.status != 201 || g.body["status"] != "achieved" {
		t.Fatalf("five clean days should meet a three-day target at once: %v", g.body)
	}

	h.do("PUT", "/api/habits/"+id(habit.ID)+"/logs/"+today+"?date="+today, token, nil)
	got := firstGoal(h.do("GET", "/api/goals?date="+today, token, nil))
	if got["status"] != "achieved" || got["progressDays"].(float64) != 0 || got["progressRate"].(float64) != 1 {
		t.Fatalf("a slip retracted an achieved goal: %v", got)
	}
}

func TestInsights(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	build := h.createHabit(token, "Run", "build")
	h.createHabit(token, "Smoking", "break")
	h.do("PUT", "/api/habits/"+id(build)+"/logs/"+today+"?date="+today, token, nil)

	r := h.do("GET", "/api/insights?days=7&date="+today, token, nil)
	if r.status != 200 {
		t.Fatalf("insights: %d %v", r.status, r.body)
	}
	days := r.body["days"].([]any)
	if len(days) != 7 {
		t.Fatalf("expected 7 days, got %d", len(days))
	}
	last := days[6].(map[string]any)
	// Both habits were created today; both went well (run done, no smoking).
	if last["tracked"].(float64) != 2 || last["done"].(float64) != 2 || r.body["perfectDays"].(float64) != 1 {
		t.Fatalf("today's insight: %v / %v", last, r.body)
	}
	if first := days[0].(map[string]any); first["tracked"].(float64) != 0 {
		t.Fatalf("habits counted before they existed: %v", first)
	}
	if r := h.do("GET", "/api/insights?days=500&date="+today, token, nil); r.status != 400 {
		t.Fatalf("days=500 accepted")
	}
}

func TestAccountLifecycle(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")
	h.createHabit(token, "Run", "build")

	if r := h.do("PATCH", "/api/me", token, map[string]any{"displayName": "  Ana  "}); r.status != 200 || r.body["displayName"] != "Ana" {
		t.Fatalf("profile: %v", r.body)
	}
	if r := h.do("PUT", "/api/me/password", token, map[string]any{"currentPassword": "wrong", "newPassword": "newpassword1"}); r.status != 400 || r.field("currentPassword") == "" {
		t.Fatalf("change password with wrong current: %d", r.status)
	}
	changed := h.do("PUT", "/api/me/password", token, map[string]any{"currentPassword": "password123", "newPassword": "newpassword1"})
	if changed.status != 200 || changed.body["token"] == nil {
		t.Fatalf("change password: %d %v", changed.status, changed.body)
	}
	if r := h.do("GET", "/api/auth/me", token, nil); r.status != 401 {
		t.Fatalf("a token issued before the password change still works: %d", r.status)
	}
	token = changed.body["token"].(string)
	if r := h.do("GET", "/api/auth/me", token, nil); r.status != 200 {
		t.Fatalf("the fresh token from the password change was rejected: %d", r.status)
	}
	if r := h.do("POST", "/api/auth/login", "", map[string]any{"email": "a@example.com", "password": "newpassword1"}); r.status != 200 {
		t.Fatalf("login with new password: %d", r.status)
	}
	if r := h.do("DELETE", "/api/me", token, map[string]any{"password": "newpassword1"}); r.status != 204 {
		t.Fatalf("delete account: %d %v", r.status, r.body)
	}
	if r := h.do("GET", "/api/auth/me", token, nil); r.status != 401 {
		t.Fatalf("token of a deleted account still works: %d", r.status)
	}
}

func TestSignOutEverywhere(t *testing.T) {
	h := newHarness(t)
	phone := h.register("a@example.com")
	login := h.do("POST", "/api/auth/login", "", map[string]any{"email": "a@example.com", "password": "password123"})
	laptop := login.body["token"].(string)

	r := h.do("POST", "/api/me/sessions/revoke", laptop, nil)
	if r.status != 200 {
		t.Fatalf("revoke: %d %v", r.status, r.body)
	}
	for name, tok := range map[string]string{"phone": phone, "laptop's old token": laptop} {
		if res := h.do("GET", "/api/habits", tok, nil); res.status != 401 {
			t.Errorf("%s still works after sign-out-everywhere: %d", name, res.status)
		}
	}
	if res := h.do("GET", "/api/auth/me", r.body["token"].(string), nil); res.status != 200 {
		t.Fatalf("the device that revoked lost its own session: %d", res.status)
	}
}

func TestHabitSchedules(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")

	// Monday–Friday. 2026-06-10 (the harness's today) is a Wednesday.
	r := h.do("POST", "/api/habits?date="+today, token, map[string]any{
		"name": "Gym", "type": "build", "schedule": map[string]any{"kind": "weekdays", "days": []int{0, 1, 2, 3, 4}},
	})
	if r.status != 201 {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	sched := r.body["schedule"].(map[string]any)
	stats := r.body["stats"].(map[string]any)
	if sched["kind"] != "weekdays" || len(sched["days"].([]any)) != 5 || stats["scheduledToday"] != true || stats["streakUnit"] != "days" {
		t.Fatalf("weekday habit: %v / %v", sched, stats)
	}
	path := "/api/habits/" + id(int64(r.body["id"].(float64))) + "?date=" + today

	// Switch to 3 a week: the streak unit becomes weeks.
	r = h.do("PATCH", path, token, map[string]any{"schedule": map[string]any{"kind": "weekly", "perWeek": 3}})
	if r.status != 200 || r.body["stats"].(map[string]any)["streakUnit"] != "weeks" ||
		r.body["schedule"].(map[string]any)["perWeek"].(float64) != 3 {
		t.Fatalf("to weekly: %d %v", r.status, r.body)
	}

	// All seven days is stored as plain daily.
	r = h.do("PATCH", path, token, map[string]any{"schedule": map[string]any{"kind": "weekdays", "days": []int{0, 1, 2, 3, 4, 5, 6}}})
	if r.body["schedule"].(map[string]any)["kind"] != "daily" {
		t.Fatalf("seven weekdays should normalise to daily: %v", r.body["schedule"])
	}

	for name, bad := range map[string]map[string]any{
		"no days":      {"kind": "weekdays", "days": []int{}},
		"day 7":        {"kind": "weekdays", "days": []int{7}},
		"7 a week":     {"kind": "weekly", "perWeek": 7},
		"unknown kind": {"kind": "fortnightly"},
	} {
		if r := h.do("PATCH", path, token, map[string]any{"schedule": bad}); r.status != 400 || r.field("schedule") == "" {
			t.Errorf("%s accepted: %d %v", name, r.status, r.body)
		}
	}

	r = h.do("POST", "/api/habits?date="+today, token, map[string]any{
		"name": "Smoking", "type": "break", "schedule": map[string]any{"kind": "weekly", "perWeek": 3},
	})
	if r.status != 400 || r.field("schedule") == "" {
		t.Fatalf("a break habit on a weekly schedule was accepted: %d %v", r.status, r.body)
	}
}

func TestMeasurableHabits(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")

	r := h.do("POST", "/api/habits?date="+today, token, map[string]any{
		"name": "Water", "type": "build", "target": map[string]any{"amount": 2000, "unit": "ml"},
	})
	if r.status != 201 || r.body["target"].(map[string]any)["amount"].(float64) != 2000 {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	habitID := id(int64(r.body["id"].(float64)))
	dayPath := "/api/habits/" + habitID + "/logs/" + today + "?date=" + today

	if r := h.do("PUT", dayPath, token, nil); r.status != 400 || r.field("amount") == "" {
		t.Fatalf("a measurable habit checked without an amount: %d %v", r.status, r.body)
	}

	// 1250 of 2000: kept as partial, not a done day.
	r = h.do("PUT", dayPath, token, map[string]any{"amount": 1250})
	log := r.body["log"].(map[string]any)
	if r.status != 200 || log["status"] != "partial" || log["amount"].(float64) != 1250 ||
		r.body["stats"].(map[string]any)["currentStreak"].(float64) != 0 {
		t.Fatalf("partial: %d %v", r.status, r.body)
	}
	// The total, not an increment: sending it twice changes nothing.
	for i := 0; i < 2; i++ {
		r = h.do("PUT", dayPath, token, map[string]any{"amount": 2000})
	}
	if r.body["log"].(map[string]any)["status"] != "completed" || r.body["stats"].(map[string]any)["currentStreak"].(float64) != 1 ||
		h.store.Count() != 1 {
		t.Fatalf("reaching the target: %v (rows %d)", r.body, h.store.Count())
	}

	// Raising the target re-scores the day already logged.
	path := "/api/habits/" + habitID + "?date=" + today
	r = h.do("PATCH", path, token, map[string]any{"target": map[string]any{"amount": 2500, "unit": "ml"}})
	if r.status != 200 || r.body["todayLog"].(map[string]any)["status"] != "partial" ||
		r.body["stats"].(map[string]any)["currentStreak"].(float64) != 0 {
		t.Fatalf("after raising the target: %d %v", r.status, r.body)
	}

	for name, bad := range map[string]map[string]any{
		"zero":    {"amount": 0, "unit": "ml"},
		"no unit": {"amount": 10, "unit": " "},
		"huge":    {"amount": 100001, "unit": "ml"},
	} {
		if r := h.do("PATCH", path, token, map[string]any{"target": bad}); r.status != 400 || r.field("target") == "" {
			t.Errorf("%s target accepted: %d %v", name, r.status, r.body)
		}
	}

	plain := h.createHabit(token, "Meditate", "build")
	if r := h.do("PUT", "/api/habits/"+id(plain)+"/logs/"+today+"?date="+today, token, map[string]any{"amount": 3}); r.status != 400 || r.field("amount") == "" {
		t.Fatalf("an amount on a plain habit: %d %v", r.status, r.body)
	}
	r = h.do("POST", "/api/habits?date="+today, token, map[string]any{
		"name": "Smoking", "type": "break", "target": map[string]any{"amount": 5, "unit": "cigarettes"},
	})
	if r.status != 400 || r.field("target") == "" {
		t.Fatalf("a measurable break habit was accepted: %d %v", r.status, r.body)
	}
}

type countingSender struct{ n int }

func (c *countingSender) Send(context.Context, domain.PushSubscription, []byte) error {
	c.n++
	return nil
}

func TestRemindersAPI(t *testing.T) {
	h := newHarness(t)
	token := h.register("a@example.com")

	if r := h.do("GET", "/api/push/public-key", token, nil); r.body["publicKey"] != "test-public-key" {
		t.Fatalf("public key: %v", r.body)
	}

	// The device reports its zone and language; nonsense is refused.
	if r := h.do("PUT", "/api/me/device", token, map[string]any{"timezone": "Mars/Olympus", "locale": "xx"}); r.status != 400 ||
		r.field("timezone") == "" || r.field("locale") == "" {
		t.Fatalf("bad device: %d %v", r.status, r.body)
	}
	if r := h.do("PUT", "/api/me/device", token, map[string]any{"timezone": "Asia/Jakarta", "locale": "id"}); r.status != 200 ||
		r.body["timezone"] != "Asia/Jakarta" || r.body["locale"] != "id" {
		t.Fatalf("device: %d %v", r.status, r.body)
	}

	// A reminder time is set, validated and cleared through the habit itself.
	created := h.do("POST", "/api/habits?date="+today, token, map[string]any{"name": "Run", "type": "build", "reminderTime": "06:30"})
	if created.status != 201 || created.body["reminderTime"] != "06:30" {
		t.Fatalf("create with reminder: %d %v", created.status, created.body)
	}
	habitPath := "/api/habits/" + id(int64(created.body["id"].(float64))) + "?date=" + today
	if r := h.do("PATCH", habitPath, token, map[string]any{"reminderTime": "25:00"}); r.status != 400 || r.field("reminderTime") == "" {
		t.Fatalf("invalid time accepted: %d %v", r.status, r.body)
	}
	if r := h.do("PATCH", habitPath, token, map[string]any{"reminderTime": nil}); r.status != 200 || r.body["reminderTime"] != nil {
		t.Fatalf("clearing the reminder: %d %v", r.status, r.body)
	}

	// Test push needs a device; then it reaches it.
	if r := h.do("POST", "/api/push/test", token, nil); r.status != 409 {
		t.Fatalf("test push without a device: %d", r.status)
	}
	sub := map[string]any{"endpoint": "https://push.example/abc", "keys": map[string]any{"p256dh": "k", "auth": "a"}}
	if r := h.do("POST", "/api/push/subscriptions", token, sub); r.status != 204 {
		t.Fatalf("subscribe: %d %v", r.status, r.body)
	}
	if r := h.do("POST", "/api/push/test", token, nil); r.status != 200 || r.body["delivered"].(float64) != 1 {
		t.Fatalf("test push: %d %v", r.status, r.body)
	}
	if r := h.do("POST", "/api/push/subscriptions", token, map[string]any{"endpoint": "http://evil.example", "keys": map[string]any{"p256dh": "k", "auth": "a"}}); r.status != 400 {
		t.Fatalf("plain-http endpoint accepted: %d", r.status)
	}
	if r := h.do("DELETE", "/api/push/subscriptions", token, map[string]any{"endpoint": "https://push.example/abc"}); r.status != 204 {
		t.Fatalf("unsubscribe: %d", r.status)
	}
	if r := h.do("POST", "/api/push/test", token, nil); r.status != 409 {
		t.Fatalf("still subscribed after unsubscribing: %d", r.status)
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	store := memory.New()
	tokens := security.NewJWT("test-secret-at-least-16", time.Hour)
	api := httpapi.New(httpapi.Options{
		Services: httpapi.Services{Auth: service.NewAuthService(store.Users(), security.BcryptHasher{Cost: 4}, tokens)},
		Tokens:   tokens, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuthRateLimit: 3,
	})
	srv := httptest.NewServer(api.Handler())
	defer srv.Close()

	var last int
	for i := 0; i < 4; i++ {
		res, err := http.Post(srv.URL+"/api/auth/login", "application/json",
			bytes.NewBufferString(`{"email":"x@example.com","password":"whatever1"}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		last = res.StatusCode
	}
	if last != 429 {
		t.Fatalf("4th attempt in a minute: %d, want 429", last)
	}
}
