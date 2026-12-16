package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/habitshaper/api/internal/domain"
)

const maxBodyBytes = 64 << 10

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// writeErr renders an error in the caller's language (see i18n.go). The code
// stays English: clients branch on it, people read the message.
func writeErr(w http.ResponseWriter, r *http.Request, status int, code, msg string, fields map[string]string) {
	l := languageOf(r)
	w.Header().Set("Content-Language", string(l))
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: localize(l, msg), Fields: localizeFields(l, fields)}})
}

var statusFor = map[domain.Kind]int{
	domain.KindValidation:   http.StatusBadRequest,
	domain.KindUnauthorized: http.StatusUnauthorized,
	domain.KindNotFound:     http.StatusNotFound,
	domain.KindConflict:     http.StatusConflict,
	domain.KindRateLimited:  http.StatusTooManyRequests,
}

// fail renders a service error. Domain errors carry their own message; any
// other error is unexpected, logged in full, and shown to the client only as
// a generic 500 so internals never leak into a response.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	if de, ok := domain.AsError(err); ok {
		writeErr(w, r, statusFor[de.Kind], string(de.Kind), de.Message, de.Fields)
		return
	}
	a.log.ErrorContext(r.Context(), "unhandled error", "err", err, "path", r.URL.Path)
	writeErr(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Something went wrong on our side", nil)
}

func badRequest(msg string, fields map[string]string) error {
	return &domain.Error{Kind: domain.KindValidation, Message: msg, Fields: fields}
}

// decode reads a JSON body into dst, capping its size.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			return badRequest("Request body is too large", nil)
		case errors.Is(err, io.EOF):
			return badRequest("Request body is required", nil)
		default:
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &typeErr) && typeErr.Field != "" {
				return domain.NewValidation(map[string]string{typeErr.Field: "Has the wrong type"})
			}
			return badRequest("Request body is not valid JSON", nil)
		}
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.NewNotFound("Resource")
	}
	return id, nil
}

func pathDate(r *http.Request, name string) (domain.Date, error) {
	d, err := domain.ParseDate(chi.URLParam(r, name))
	if err != nil {
		return 0, domain.NewValidation(map[string]string{name: "Use a real date in YYYY-MM-DD form"})
	}
	return d, nil
}

// clientToday reads the user's local calendar day from `?date=`. Every client
// sends it; the server's UTC date is only a fallback for hand-written calls.
func clientToday(r *http.Request) (domain.Date, error) {
	return optionalDateParam(r, "date", domain.DateOf(time.Now().UTC()))
}

func optionalDateParam(r *http.Request, key string, fallback domain.Date) (domain.Date, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback, nil
	}
	d, err := domain.ParseDate(raw)
	if err != nil {
		return 0, domain.NewValidation(map[string]string{key: "Use a real date in YYYY-MM-DD form"})
	}
	return d, nil
}
