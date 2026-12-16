package service

import (
	"context"
	"errors"

	"github.com/habitshaper/api/internal/domain"
)

// HabitView is a habit as the dashboard needs it: the stored row, the log for
// the day being viewed, and stats derived from the full history.
type HabitView struct {
	domain.Habit
	TodayLog *domain.HabitLog
	Stats    domain.Stats
}

type CreateHabitInput struct {
	Name        string
	Type        domain.HabitType
	Description *string
	Color       *string
	Icon        *string
	// ReminderTime is "HH:MM" in the user's local time, or nil for none.
	ReminderTime *string
	// Schedule is nil for daily.
	Schedule *ScheduleInput
	// Target is nil for a plain check-in habit.
	Target *TargetInput
}

// TargetInput is a measurable habit's daily goal, e.g. 2000 "ml".
type TargetInput struct {
	Amount int
	Unit   string
}

// ScheduleInput is a schedule as the client sends it: weekdays as a list,
// Monday = 0, rather than the stored bitmask.
type ScheduleInput struct {
	Kind    string
	Days    []int
	PerWeek int
}

type UpdateHabitInput struct {
	Name         domain.Optional[string]
	Description  domain.Optional[*string]
	Color        domain.Optional[*string]
	Icon         domain.Optional[*string]
	Archived     domain.Optional[bool]
	ReminderTime domain.Optional[*string]
	Schedule     domain.Optional[*ScheduleInput]
	Target       domain.Optional[*TargetInput]
	// Type is accepted only so it can be refused with a clear reason: changing
	// it would silently reinterpret every existing log.
	Type domain.Optional[string]
}

type HabitService struct {
	habits HabitRepository
	logs   LogRepository
	clock  Clock
}

func NewHabitService(habits HabitRepository, logs LogRepository, clock Clock) *HabitService {
	return &HabitService{habits: habits, logs: logs, clock: clock}
}

func (s *HabitService) List(ctx context.Context, userID int64, today domain.Date, includeArchived bool) ([]HabitView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return nil, err
	}
	habits, err := s.habits.List(ctx, userID, includeArchived)
	if err != nil || len(habits) == 0 {
		return []HabitView{}, err
	}

	ids := make([]int64, len(habits))
	for i, h := range habits {
		ids[i] = h.ID
	}
	logs, err := s.logs.ListForHabits(ctx, userID, ids, LogRange{})
	if err != nil {
		return nil, err
	}
	byHabit := groupLogs(logs)

	views := make([]HabitView, len(habits))
	for i, h := range habits {
		views[i] = present(h, byHabit[h.ID], today)
	}
	return views, nil
}

func (s *HabitService) Get(ctx context.Context, userID, habitID int64, today domain.Date) (HabitView, error) {
	h, err := s.Owned(ctx, userID, habitID)
	if err != nil {
		return HabitView{}, err
	}
	logs, err := s.logs.ListForHabits(ctx, userID, []int64{h.ID}, LogRange{})
	if err != nil {
		return HabitView{}, err
	}
	return present(h, logs, today), nil
}

func (s *HabitService) Create(ctx context.Context, userID int64, in CreateHabitInput, today domain.Date) (HabitView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return HabitView{}, err
	}
	errs := fieldErrors{}
	name := requiredText("name", in.Name, maxHabitName, errs)
	if !in.Type.Valid() {
		errs.add("type", "Choose build or break")
	}
	desc := optionalText("description", in.Description, maxDescription, errs)
	color := optionalColor(in.Color, errs)
	icon := optionalText("icon", in.Icon, maxIcon, errs)
	reminder := optionalClockTime(in.ReminderTime, errs)
	schedule := checkSchedule(in.Type, in.Schedule, errs)
	target := checkTarget(in.Type, in.Target, errs)
	if err := errs.err(); err != nil {
		return HabitView{}, err
	}

	h, err := s.habits.Create(ctx, domain.Habit{
		UserID: userID, Name: name, Type: in.Type, Description: desc,
		Color: color, Icon: icon, CreatedOn: today, ReminderTime: reminder, Schedule: schedule, Target: target,
	})
	if err != nil {
		return HabitView{}, err
	}
	return present(h, nil, today), nil
}

func (s *HabitService) Update(ctx context.Context, userID, habitID int64, in UpdateHabitInput, today domain.Date) (HabitView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return HabitView{}, err
	}
	errs := fieldErrors{}
	if in.Type.Set {
		errs.add("type", "A habit's type cannot change; create a new habit instead")
	}
	patch := HabitPatch{Archived: in.Archived}
	if in.Name.Set {
		patch.Name = domain.Some(requiredText("name", in.Name.Value, maxHabitName, errs))
	}
	if in.Description.Set {
		patch.Description = domain.Some(optionalText("description", in.Description.Value, maxDescription, errs))
	}
	if in.Color.Set {
		patch.Color = domain.Some(optionalColor(in.Color.Value, errs))
	}
	if in.Icon.Set {
		patch.Icon = domain.Some(optionalText("icon", in.Icon.Value, maxIcon, errs))
	}
	if in.ReminderTime.Set {
		patch.ReminderTime = domain.Some(optionalClockTime(in.ReminderTime.Value, errs))
	}
	if in.Schedule.Set || in.Target.Set {
		// Whether a schedule or target is allowed depends on the habit's type,
		// so the habit is read first; reading it also settles ownership (404).
		h, err := s.Owned(ctx, userID, habitID)
		if err != nil {
			return HabitView{}, err
		}
		if in.Schedule.Set {
			patch.Schedule = domain.Some(checkSchedule(h.Type, in.Schedule.Value, errs))
		}
		if in.Target.Set {
			patch.Target = domain.Some(checkTarget(h.Type, in.Target.Value, errs))
		}
	}
	if err := errs.err(); err != nil {
		return HabitView{}, err
	}

	if _, err := s.habits.Update(ctx, userID, habitID, patch); err != nil {
		return HabitView{}, notFoundAs(err, "Habit")
	}
	return s.Get(ctx, userID, habitID, today)
}

func (s *HabitService) Delete(ctx context.Context, userID, habitID int64) error {
	return notFoundAs(s.habits.Delete(ctx, userID, habitID), "Habit")
}

// Owned returns the habit when it belongs to userID. A habit owned by someone
// else is reported as missing, not forbidden, so the endpoint never confirms
// that another user's id exists.
func (s *HabitService) Owned(ctx context.Context, userID, habitID int64) (domain.Habit, error) {
	h, err := s.habits.Get(ctx, userID, habitID)
	return h, notFoundAs(err, "Habit")
}

func present(h domain.Habit, logs []domain.HabitLog, today domain.Date) HabitView {
	v := HabitView{
		Habit: h,
		Stats: domain.ComputeStats(h.StreakInput(today, logs)),
	}
	for i := range logs {
		if logs[i].Date == today {
			l := logs[i]
			v.TodayLog = &l
			break
		}
	}
	return v
}

func groupLogs(logs []domain.HabitLog) map[int64][]domain.HabitLog {
	out := make(map[int64][]domain.HabitLog)
	for _, l := range logs {
		out[l.HabitID] = append(out[l.HabitID], l)
	}
	return out
}

func notFoundAs(err error, what string) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.NewNotFound(what)
	}
	return err
}

// checkToday validates the client's "today". Dates are the user's local
// calendar day and timezones run from UTC-12 to UTC+14, so a client may
// legitimately be one day ahead of the server's UTC date — but not two.
func checkToday(clock Clock, today domain.Date) error {
	serverToday := domain.DateOf(clock().UTC())
	if today > serverToday.AddDays(1) {
		return domain.NewValidation(map[string]string{"date": "This date is in the future"})
	}
	return nil
}
