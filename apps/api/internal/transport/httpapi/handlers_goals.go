package httpapi

import (
	"net/http"
	"strconv"

	"github.com/habitshaper/api/internal/domain"
	"github.com/habitshaper/api/internal/service"
)

type createGoalRequest struct {
	HabitID     int64        `json:"habitId"`
	Title       string       `json:"title"`
	Description *string      `json:"description"`
	TargetDays  *int         `json:"targetDays"`
	TargetDate  *domain.Date `json:"targetDate"`
}

type updateGoalRequest struct {
	Title       domain.Optional[string]            `json:"title"`
	Description domain.Optional[*string]           `json:"description"`
	TargetDays  domain.Optional[*int]              `json:"targetDays"`
	TargetDate  domain.Optional[*domain.Date]      `json:"targetDate"`
	Status      domain.Optional[domain.GoalStatus] `json:"status"`
}

func (a *API) handleListGoals(w http.ResponseWriter, r *http.Request) {
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var status *domain.GoalStatus
	if raw := r.URL.Query().Get("status"); raw != "" {
		s := domain.GoalStatus(raw)
		status = &s
	}
	goals, err := a.svc.Goals.List(r.Context(), userID(r), today, status)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"goals": mapSlice(goals, toGoal)})
}

func (a *API) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	var req createGoalRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	g, err := a.svc.Goals.Create(r.Context(), userID(r), service.CreateGoalInput(req), today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toGoal(g))
}

func (a *API) handleUpdateGoal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var req updateGoalRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	g, err := a.svc.Goals.Update(r.Context(), userID(r), id, service.UpdateGoalInput(req), today)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGoal(g))
}

func (a *API) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.Goals.Delete(r.Context(), userID(r), id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleInsights(w http.ResponseWriter, r *http.Request) {
	today, err := clientToday(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	days := 0
	if raw := r.URL.Query().Get("days"); raw != "" {
		if days, err = strconv.Atoi(raw); err != nil {
			a.fail(w, r, domain.NewValidation(map[string]string{"days": "Must be a number"}))
			return
		}
	}
	in, err := a.svc.Insights.Summary(r.Context(), userID(r), today, days)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toInsights(in))
}
