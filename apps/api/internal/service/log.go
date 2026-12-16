package service

import (
	"context"

	"github.com/habitshaper/api/internal/domain"
)

// maxLogRangeDays caps one history query so a client cannot ask for decades.
const maxLogRangeDays = 400

type LogService struct {
	habits *HabitService
	logs   LogRepository
	clock  Clock
}

func NewLogService(habits *HabitService, logs LogRepository, clock Clock) *LogService {
	return &LogService{habits: habits, logs: logs, clock: clock}
}

func (s *LogService) List(ctx context.Context, userID, habitID int64, from, to *domain.Date) ([]domain.HabitLog, error) {
	if from != nil && to != nil {
		if *from > *to {
			return nil, domain.NewValidation(map[string]string{"from": "Start must be before end"})
		}
		if to.DaysSince(*from) > maxLogRangeDays {
			return nil, domain.NewValidation(map[string]string{"from": "Ask for at most 400 days at a time"})
		}
	}
	if _, err := s.habits.Owned(ctx, userID, habitID); err != nil {
		return nil, err
	}
	return s.logs.ListForHabits(ctx, userID, []int64{habitID}, LogRange{From: from, To: to})
}

// MarkInput is what a check-in carries besides the day.
type MarkInput struct {
	Note *string
	// Amount is the day's total for a measurable habit (not an increment, so
	// a repeated request stays idempotent). It must be absent otherwise.
	Amount *int
}

// Mark records date as completed (build) or relapsed (break) — or, for a
// measurable habit, its total, completed once it reaches the target and
// partial before. It is idempotent: marking a day again replaces its note and
// amount. `today` is the day the returned stats are computed against, not the
// day being marked.
func (s *LogService) Mark(ctx context.Context, userID, habitID int64, date domain.Date, in MarkInput, today domain.Date) (domain.HabitLog, domain.Stats, error) {
	h, err := s.habits.Owned(ctx, userID, habitID)
	if err != nil {
		return domain.HabitLog{}, domain.Stats{}, err
	}
	errs := fieldErrors{}
	if err := s.checkMarkable(h, date, today, errs); err != nil {
		return domain.HabitLog{}, domain.Stats{}, err
	}
	cleanNote := optionalText("note", in.Note, maxNote, errs)
	switch {
	case h.Target != nil && in.Amount == nil:
		errs.add("amount", "Enter how much you did")
	case h.Target != nil && (*in.Amount < 1 || *in.Amount > maxLogAmount):
		errs.add("amount", "Use a whole number between 1 and 1000000")
	case h.Target == nil && in.Amount != nil:
		errs.add("amount", "This habit is a simple check-in")
	}
	if err := errs.err(); err != nil {
		return domain.HabitLog{}, domain.Stats{}, err
	}

	log, err := s.logs.Upsert(ctx, userID, domain.HabitLog{
		HabitID: h.ID, Date: date, Status: h.LogStatusFor(in.Amount), Note: cleanNote, Amount: in.Amount,
	})
	if err != nil {
		return domain.HabitLog{}, domain.Stats{}, err
	}
	stats, err := s.stats(ctx, userID, h, today)
	return log, stats, err
}

// Unmark removes the day's entry. Removing a day that was never marked is not
// an error: the caller asked for there to be no row, and there is none.
func (s *LogService) Unmark(ctx context.Context, userID, habitID int64, date domain.Date, today domain.Date) (domain.Stats, error) {
	h, err := s.habits.Owned(ctx, userID, habitID)
	if err != nil {
		return domain.Stats{}, err
	}
	if err := checkToday(s.clock, today); err != nil {
		return domain.Stats{}, err
	}
	if h.ArchivedAt != nil {
		return domain.Stats{}, archivedError()
	}
	if err := s.logs.Delete(ctx, userID, h.ID, date); err != nil {
		return domain.Stats{}, err
	}
	return s.stats(ctx, userID, h, today)
}

func (s *LogService) checkMarkable(h domain.Habit, date, today domain.Date, errs fieldErrors) error {
	if err := checkToday(s.clock, today); err != nil {
		return err
	}
	if h.ArchivedAt != nil {
		return archivedError()
	}
	switch {
	case date > today:
		errs.add("date", "You cannot log a day that has not happened yet")
	case today.DaysSince(date) > maxBackfillDays:
		errs.add("date", "You can only log the last 365 days")
	case date < h.CreatedOn:
		errs.add("date", "This day is before the habit was created")
	}
	return nil
}

func (s *LogService) stats(ctx context.Context, userID int64, h domain.Habit, today domain.Date) (domain.Stats, error) {
	logs, err := s.logs.ListForHabits(ctx, userID, []int64{h.ID}, LogRange{})
	if err != nil {
		return domain.Stats{}, err
	}
	return present(h, logs, today).Stats, nil
}

func archivedError() error {
	return domain.NewConflict("This habit is archived; restore it to log days again", nil)
}
