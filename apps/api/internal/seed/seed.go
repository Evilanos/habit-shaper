// Package seed inserts a demo account so a reviewer sees populated screens
// immediately. The numbers are deliberately uneven — streaks of different
// lengths, a recent relapse, no perfect week — so the demo shows what real
// use looks like rather than a demo that always wins.
package seed

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

const (
	DemoEmail    = "demo@habitshaper.test"
	DemoPassword = "demo1234"
)

type Deps struct {
	Users  service.UserRepository
	Habits service.HabitRepository
	Logs   service.LogRepository
	Goals  service.GoalRepository
	Hasher service.PasswordHasher
	Log    *slog.Logger
}

type demoHabit struct {
	name, desc, color, icon string
	kind                    domain.HabitType
	ageDays                 int
	// marked returns whether `daysAgo` carries a log row.
	marked func(daysAgo int) bool
	// schedule is daily when zero.
	schedule domain.Schedule
}

type demoGoal struct {
	habit, title string
	targetDays   int
	deadlineIn   int // days from today; 0 = none
	setDaysAgo   int // when the goal was set
}

// Demo is idempotent: it does nothing when the demo account already exists.
func Demo(ctx context.Context, d Deps) error {
	if _, err := d.Users.FindByEmail(ctx, DemoEmail); err == nil {
		d.Log.Info("demo account already present, skipping seed")
		return nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}

	hash, err := d.Hasher.Hash(DemoPassword)
	if err != nil {
		return err
	}
	name := "Demo"
	user, err := d.Users.Create(ctx, DemoEmail, hash, &name)
	if err != nil {
		return err
	}

	today := domain.DateOf(time.Now().UTC())
	habits := []demoHabit{
		{"Meditate", "Ten quiet minutes after waking up", "#2f7d5d", "🧘", domain.HabitBuild, 60,
			func(n int) bool { return n >= 1 && n <= 12 || (n > 13 && n%5 != 0) }, domain.Schedule{}},
		{"Read 20 pages", "Any book, paper not screen", "#3a6ea5", "📚", domain.HabitBuild, 45,
			func(n int) bool { return n%3 != 1 }, domain.Schedule{}},
		{"Morning run", "", "#c27c0e", "🏃", domain.HabitBuild, 30,
			func(n int) bool { return n <= 3 || (n > 5 && n%4 != 0) }, domain.Schedule{}},
		{"Drink 2L water", "", "#1f8a9e", "💧", domain.HabitBuild, 9,
			func(n int) bool { return n != 2 && n != 5 }, domain.Schedule{}},
		// Three sessions a week on varying days, so the streak is counted in
		// weeks: shows that a rest day is not a missed day.
		{"Gym", "Strength training", "#5b6470", "🏋️", domain.HabitBuild, 35,
			func(n int) bool { return n%7 == 1 || n%7 == 3 || n%7 == 5 },
			domain.Schedule{Kind: domain.ScheduleWeekly, PerWeek: 3}},
		{"Doomscrolling", "No social feeds after 22:00", "#b4543a", "📱", domain.HabitBreak, 40,
			func(n int) bool { return n == 25 || n == 9 }, domain.Schedule{}},
		{"Smoking", "", "#8a4f9e", "🚭", domain.HabitBreak, 50,
			func(n int) bool { return n == 30 || n == 18 || n == 2 }, domain.Schedule{}},
	}

	// Two habits are measurable, so the demo shows amounts and a partial day.
	targets := map[string]*domain.Quantity{
		"Drink 2L water": {Amount: 2000, Unit: "ml"},
		"Read 20 pages":  {Amount: 20, Unit: "pages"},
	}

	ids := map[string]int64{}
	for _, h := range habits {
		created, err := d.Habits.Create(ctx, domain.Habit{
			UserID: user.ID, Name: h.name, Type: h.kind, Description: nonEmpty(h.desc),
			Color: nonEmpty(h.color), Icon: nonEmpty(h.icon), CreatedOn: today.AddDays(-h.ageDays),
			Schedule: h.schedule, Target: targets[h.name],
		})
		if err != nil {
			return err
		}
		ids[h.name] = created.ID
		for n := 0; n <= h.ageDays; n++ {
			if !h.marked(n) {
				continue
			}
			var note *string
			if h.kind == domain.HabitBreak {
				note = nonEmpty("Stressful day at work")
			}
			var amount *int
			if t := created.Target; t != nil {
				v := t.Amount + (n%3)*t.Amount/10 // full days, some over target
				if n == 0 {
					v = t.Amount * 5 / 8 // today: still on the way
				}
				amount = &v
			}
			if _, err := d.Logs.Upsert(ctx, user.ID, domain.HabitLog{
				HabitID: created.ID, Date: today.AddDays(-n), Status: created.LogStatusFor(amount), Note: note, Amount: amount,
			}); err != nil {
				return err
			}
		}
	}

	goals := []demoGoal{
		{"Meditate", "Meditate 30 days straight", 30, 0, 20},
		{"Read 20 pages", "Two weeks of reading", 14, 21, 10},
		{"Doomscrolling", "Three clean weeks", 21, 0, 30},
		{"Smoking", "Smoke-free month", 30, 45, 5},
		// Already met by the run going when the goal was set, so it shows as
		// achieved with an achievedOn date.
		{"Morning run", "Three mornings in a row", 3, 0, 20},
	}
	for _, g := range goals {
		target := g.targetDays
		var deadline *domain.Date
		if g.deadlineIn > 0 {
			dl := today.AddDays(g.deadlineIn)
			deadline = &dl
		}
		if _, err := d.Goals.Create(ctx, domain.Goal{
			UserID: user.ID, HabitID: ids[g.habit], Title: g.title, TargetDays: &target,
			TargetDate: deadline, Status: domain.GoalActive, CreatedOn: today.AddDays(-g.setDaysAgo),
		}); err != nil {
			return err
		}
	}

	d.Log.Info("seeded demo account", "email", DemoEmail)
	return nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
