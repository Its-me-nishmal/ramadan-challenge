package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/ports"
)

func withReqID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, reqIDKey, id)
}

func reqIDFrom(ctx context.Context) string {
	s, _ := ctx.Value(reqIDKey).(string)
	return s
}

type errBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	var b errBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

// fail maps domain/port errors onto the JSON error envelope. Unknown errors are logged, never leaked.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		writeError(w, r, 401, "unauthenticated", "authentication required")
	case errors.Is(err, auth.ErrForbidden), errors.Is(err, ports.ErrForbidden):
		writeError(w, r, 403, "forbidden", "not allowed")
	case errors.Is(err, ports.ErrNotFound):
		writeError(w, r, 404, "not_found", "not found")
	case errors.Is(err, ports.ErrOutOfStock):
		writeError(w, r, 409, "out_of_stock", "out of stock")
	case errors.Is(err, ports.ErrStateLocked):
		writeError(w, r, 409, "state_not_allowed", "state change not allowed")
	case errors.Is(err, ports.ErrConflict), errors.Is(err, ports.ErrDuplicate):
		writeError(w, r, 409, "conflict", "conflict")
	case errors.Is(err, ports.ErrInvalid):
		msg := "invalid input"
		if m := strings.TrimPrefix(err.Error(), ports.ErrInvalid.Error()); strings.HasPrefix(m, ": ") && len(m) < 200 {
			msg = strings.TrimPrefix(m, ": ")
		}
		writeError(w, r, 400, "invalid_input", msg)
	default:
		s.Log.Error("request failed", "request_id", reqIDFrom(r.Context()), "path", r.URL.Path, "err", err)
		writeError(w, r, 500, "internal", "internal error")
	}
}

// authFail is the auth middleware error writer. Directory outages become 503, not 403.
func (s *Server) authFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		w.Header().Set("WWW-Authenticate", `Bearer realm="rc"`)
		writeError(w, r, 401, "unauthenticated", "authentication required")
	case errors.Is(err, auth.ErrForbidden):
		writeError(w, r, 403, "forbidden", "not allowed")
	default:
		s.Log.Error("auth backend failure", "request_id", reqIDFrom(r.Context()), "err", err)
		writeError(w, r, 503, "unavailable", "try again shortly")
	}
}

const maxJSONBody = 64 << 10

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return invalid("body too large")
		}
		return invalid("malformed JSON body")
	}
	if _, err := dec.Token(); err != io.EOF {
		return invalid("unexpected data after JSON body")
	}
	return nil
}

type invalidErr struct{ msg string }

func (e invalidErr) Error() string { return ports.ErrInvalid.Error() + ": " + e.msg }
func (e invalidErr) Unwrap() error { return ports.ErrInvalid }

func invalid(msg string) error { return invalidErr{msg} }
