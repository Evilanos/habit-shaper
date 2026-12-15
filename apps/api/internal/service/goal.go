package service

import (
	"context"

	"github.com/habitshaper/api/internal/domain"
)

type GoalView struct {
	domain.Goal
	Progress domain.GoalProgress
}

type CreateGoalInput struct {
	HabitID     int64
	Title       string
	Description *string
	TargetDays  *int
	TargetDate  *domain.Date
}

type UpdateGoalInput struct {
	Title       domain.Optional[string]
	Description domain.Optional[*string]
	TargetDays  domain.Optional[*int]
	TargetDate  domain.Optional[*domain.Date]
	Status      domain.Optional[domain.GoalStatus]
}

type GoalService struct {
	goals  GoalRepository
	habits *HabitService
	logs   LogRepository
	clock  Clock
}

func NewGoalService(goals GoalRepository, habits *HabitService, logs LogRepository, clock Clock) *GoalService {
	return &GoalService{goals: goals, habits: habits, logs: logs, clock: clock}
}

func (s *GoalService) List(ctx context.Context, userID int64, today domain.Date, status *domain.GoalStatus) ([]GoalView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return nil, err
	}
	if status != nil && !status.Valid() {
		return nil, domain.NewValidation(map[string]string{"status": "Unknown status"})
	}
	goals, err := s.goals.List(ctx, userID, status)
	if err != nil || len(goals) == 0 {
		return []GoalView{}, err
	}

	ids := uniqueHabitIDs(goals)
	logs, err := s.logs.ListForHabits(ctx, userID, ids, LogRange{})
	if err != nil {
		return nil, err
	}
	byHabit := groupLogs(logs)

	out := make([]GoalView, 0, len(goals))
	for _, g := range goals {
		v, err := s.present(ctx, userID, g, byHabit[g.HabitID], today)
		if err != nil {
			return nil, err
		}
		// A goal this read just auto-achieved no longer belongs to an
		// "active" listing, so it is dropped rather than shown mislabelled.
		if status != nil && v.Status != *status {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *GoalService) Get(ctx context.Context, userID, goalID int64, today domain.Date) (GoalView, error) {
	g, err := s.goals.Get(ctx, userID, goalID)
	if err != nil {
		return GoalView{}, notFoundAs(err, "Goal")
	}
	logs, err := s.logs.ListForHabits(ctx, userID, []int64{g.HabitID}, LogRange{})
	if err != nil {
		return GoalView{}, err
	}
	return s.present(ctx, userID, g, logs, today)
}

func (s *GoalService) Create(ctx context.Context, userID int64, in CreateGoalInput, today domain.Date) (GoalView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return GoalView{}, err
	}
	errs := fieldErrors{}
	title := requiredText("title", in.Title, maxGoalTitle, errs)
	desc := optionalText("description", in.Description, maxDescription, errs)
	checkTargets(in.TargetDays, in.TargetDate, today, errs)
	if err := errs.err(); err != nil {
		return GoalView{}, err
	}

	habit, err := s.habits.Owned(ctx, userID, in.HabitID)
	if err != nil {
		return GoalView{}, withField(err, "habitId", "That habit does not exist")
	}
	// Ownership allows reading an archived habit; starting a new goal on one
	// makes no sense, so it is refused as missing.
	if habit.ArchivedAt != nil {
		return GoalView{}, domain.NewValidation(map[string]string{"habitId": "That habit is archived"})
	}

	id, err := s.goals.Create(ctx, domain.Goal{
		UserID: userID, HabitID: habit.ID, Title: title, Description: desc,
		TargetDays: in.TargetDays, TargetDate: in.TargetDate, Status: domain.GoalActive,
	})
	if err != nil {
		return GoalView{}, err
	}
	return s.Get(ctx, userID, id, today)
}

// Update never re-points a goal at another habit: the habit is what makes it a
// build or a break goal, and changing it would reinterpret progress already
// shown. Delete and re-add instead.
func (s *GoalService) Update(ctx context.Context, userID, goalID int64, in UpdateGoalInput, today domain.Date) (GoalView, error) {
	if err := checkToday(s.clock, today); err != nil {
		return GoalView{}, err
	}
	current, err := s.goals.Get(ctx, userID, goalID)
	if err != nil {
		return GoalView{}, notFoundAs(err, "Goal")
	}

	errs := fieldErrors{}
	patch := GoalPatch{TargetDays: in.TargetDays, TargetDate: in.TargetDate, Status: in.Status}
	if in.Title.Set {
		patch.Title = domain.Some(requiredText("title", in.Title.Value, maxGoalTitle, errs))
	}
	if in.Description.Set {
		patch.Description = domain.Some(optionalText("description", in.Description.Value, maxDescription, errs))
	}
	if in.Status.Set && !in.Status.Value.Valid() {
		errs.add("status", "Unknown status")
	}
	var days *int
	if in.TargetDays.Set {
		days = in.TargetDays.Value
	}
	// A deadline that has since passed may be re-sent unchanged by an edit
	// form; only a newly chosen deadline has to lie in the future.
	var date *domain.Date
	if in.TargetDate.Set && !sameDate(in.TargetDate.Value, current.TargetDate) {
		date = in.TargetDate.Value
	}
	checkTargets(days, date, today, errs)
	if err := errs.err(); err != nil {
		return GoalView{}, err
	}

	if err := s.goals.Update(ctx, userID, goalID, patch); err != nil {
		return GoalView{}, notFoundAs(err, "Goal")
	}
	return s.Get(ctx, userID, goalID, today)
}

func (s *GoalService) Delete(ctx context.Context, userID, goalID int64) error {
	return notFoundAs(s.goals.Delete(ctx, userID, goalID), "Goal")
}

// present derives progress from the linked habit's live streak. Reaching the
// target is an event, so it is persisted once: a relapse next week must not
// retract a goal the user already completed. Abandoned goals are left alone.
func (s *GoalService) present(ctx context.Context, userID int64, g domain.Goal, logs []domain.HabitLog, today domain.Date) (GoalView, error) {
	stats := domain.ComputeStats(domain.StreakInput{
		Type: g.HabitType, Today: today, CreatedOn: g.HabitCreatedOn, Logs: logs,
	})
	progress := domain.ComputeGoalProgress(stats.CurrentStreak, g.TargetDays)

	if g.Status == domain.GoalActive && domain.ReachedTarget(progress.Days, g.TargetDays) {
		if err := s.goals.Update(ctx, userID, g.ID, GoalPatch{Status: domain.Some(domain.GoalAchieved)}); err != nil {
			return GoalView{}, err
		}
		g.Status = domain.GoalAchieved
	}
	return GoalView{Goal: g, Progress: progress}, nil
}

func checkTargets(days *int, date *domain.Date, today domain.Date, errs fieldErrors) {
	if days != nil && (*days < 1 || *days > maxTargetDays) {
		errs.add("targetDays", "Use a number of days between 1 and 3650")
	}
	if date != nil && *date < today {
		errs.add("targetDate", "Pick a deadline that is today or later")
	}
}

func sameDate(a, b *domain.Date) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func uniqueHabitIDs(goals []domain.Goal) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	for _, g := range goals {
		if !seen[g.HabitID] {
			seen[g.HabitID] = true
			ids = append(ids, g.HabitID)
		}
	}
	return ids
}

// withField attaches a form field to a NotFound error so the client can show
// it on the habit picker instead of as an unattached banner.
func withField(err error, field, msg string) error {
	if de, ok := domain.AsError(err); ok && de.Kind == domain.KindNotFound && de.Fields == nil {
		return &domain.Error{Kind: de.Kind, Message: de.Message, Fields: map[string]string{field: msg}}
	}
	return err
}
