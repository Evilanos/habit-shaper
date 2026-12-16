package httpapi

import (
	"net/http"

	"github.com/habitshaper/api/internal/service"
)

type deviceRequest struct {
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
}

// subscriptionRequest is the browser's PushSubscription.toJSON() as-is.
type subscriptionRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type unsubscribeRequest struct {
	Endpoint string `json:"endpoint"`
}

func (a *API) handleUpdateDevice(w http.ResponseWriter, r *http.Request) {
	var req deviceRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	u, err := a.svc.Auth.UpdateDevice(r.Context(), userID(r), service.DeviceInput(req))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUser(u))
}

func (a *API) handlePushPublicKey(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": a.svc.Reminders.PublicKey()})
}

func (a *API) handleSubscribe(w http.ResponseWriter, r *http.Request) {
	var req subscriptionRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	err := a.svc.Reminders.Subscribe(r.Context(), userID(r), service.SubscribeInput{
		Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req unsubscribeRequest
	if err := decode(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.Reminders.Unsubscribe(r.Context(), userID(r), req.Endpoint); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handlePushTest(w http.ResponseWriter, r *http.Request) {
	u, err := a.svc.Auth.Me(r.Context(), userID(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	n, err := a.svc.Reminders.SendTest(r.Context(), u.ID, u.Locale)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"delivered": n})
}
