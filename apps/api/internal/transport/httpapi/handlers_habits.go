package httpapi

import (
	"net/http"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

type createHabitRequest struct {
	Name         string                 `json:"name"`
	Type         domain.HabitType       `json:"type"`
	Description  *string                `json:"description"`
	Color        *string                `json:"color"`
	Icon         *string                `json:"icon"`
	ReminderTime *string                `json:"reminderTime"`
	Schedule     *service.ScheduleInput `json:"schedule"`
	Target       *service.TargetInput   `json:"target"`
}

type updateHabitRequest struct {
	Name         domain.Optional[string]                 `json:"name"`
	Description  domain.Optional[*string]                `json:"description"`
	Color        domain.Optional[*string]                `json:"color"`
	Icon         domain.Optional[*string]                `json:"icon"`
	Archived     domain.Optional[bool]                   `json:"archived"`
	ReminderTime domain.Optional[*string]                `json:"reminderTime"`
	Schedule     domain.Optional[*service.ScheduleInput] `json:"schedule"`
	Target       domain.Optional[*service.TargetInput]   `json:"target"`
	Type         domain.Optional[string]                 `json:"type"`
}

type markRequest struct {
	Note   *string `json:"note"`
	Amount *int    `json:"amount"`
}

func (a *API) handleListHabits(w http.ResponseWriter, r *http.Request) {
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	includeArchived := r.URL.Query().Get("includeArchived") == "true"
	habits, err := a.svc.Habits.List(r.Context(), userID(r), today, includeArchived)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"habits": mapSlice(habits, toHabit)})
}

func (a *API) handleGetHabit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.svc.Habits.Get(r.Context(), userID(r), id, today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toHabit(h))
}

func (a *API) handleCreateHabit(w http.ResponseWriter, r *http.Request) {
	var req createHabitRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.svc.Habits.Create(r.Context(), userID(r), service.CreateHabitInput(req), today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toHabit(h))
}

func (a *API) handleUpdateHabit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var req updateHabitRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h, err := a.svc.Habits.Update(r.Context(), userID(r), id, service.UpdateHabitInput(req), today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toHabit(h))
}

func (a *API) handleDeleteHabit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.Habits.Delete(r.Context(), userID(r), id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleListLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	from, to, err := dateRange(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	logs, err := a.svc.Logs.List(r.Context(), userID(r), id, from, to)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": mapSlice(logs, toLog)})
}

// handleMarkDay is idempotent: the day is in the path, and `?date=` is the
// user's today, against which the returned stats are computed.
func (a *API) handleMarkDay(w http.ResponseWriter, r *http.Request) {
	id, day, today, err := logTarget(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var req markRequest
	if r.ContentLength > 0 {
		if err := decode(w, r, &req); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	log, stats, err := a.svc.Logs.Mark(r.Context(), userID(r), id, day, service.MarkInput(req), today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"log": toLog(log), "stats": stats})
}

func (a *API) handleUnmarkDay(w http.ResponseWriter, r *http.Request) {
	id, day, today, err := logTarget(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	stats, err := a.svc.Logs.Unmark(r.Context(), userID(r), id, day, today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": stats})
}

func logTarget(r *http.Request) (int64, domain.Date, domain.Date, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, 0, 0, err
	}
	day, err := pathDate(r, "date")
	if err != nil {
		return 0, 0, 0, err
	}
	today, err := clientToday(r)
	return id, day, today, err
}

func dateRange(r *http.Request) (from, to *domain.Date, err error) {
	for key, dst := range map[string]**domain.Date{"from": &from, "to": &to} {
		raw := r.URL.Query().Get(key)
		if raw == "" {
			continue
		}
		d, perr := domain.ParseDate(raw)
		if perr != nil {
			return nil, nil, domain.NewValidation(map[string]string{key: "Use a real date in YYYY-MM-DD form"})
		}
		*dst = &d
	}
	return from, to, nil
}
