package httpapi

import (
	"errors"
	"net/http"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/ports"
)

// admOrSuper authenticates a mahal admin or a super admin (service enforces tenant scope).
func (s *Server) admOrSuper(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := s.Auth.Authenticate(r, false)
		if err != nil {
			s.authFail(w, r, err)
			return
		}
		act, err := s.Auth.Resolve(r.Context(), id, ports.RoleMahalAdmin)
		if errors.Is(err, auth.ErrForbidden) {
			act, err = s.Auth.Resolve(r.Context(), id, ports.RoleSuper)
		}
		if err != nil {
			s.authFail(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithIdentity(auth.WithActor(r.Context(), act), id)))
	})
}

func (s *Server) boardSvc(w http.ResponseWriter, r *http.Request) (ports.BoardService, bool) {
	bs, ok := s.Campaigns.(ports.BoardService)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, "not_implemented", "leaderboard settings unavailable")
	}
	return bs, ok
}

func (s *Server) adminBoardGet(w http.ResponseWriter, r *http.Request) {
	bs, ok := s.boardSvc(w, r)
	if !ok {
		return
	}
	v, err := bs.AdminBoard(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, v)
}

func (s *Server) adminBoardPut(w http.ResponseWriter, r *http.Request) {
	bs, ok := s.boardSvc(w, r)
	if !ok {
		return
	}
	var req struct {
		Enabled        *bool    `json:"enabled"`
		ShowVolunteers *bool    `json:"show_volunteers"`
		ShowBuyers     *bool    `json:"show_buyers"`
		Hidden         []string `json:"hidden_volunteer_ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Enabled == nil || req.ShowVolunteers == nil || req.ShowBuyers == nil {
		s.fail(w, r, invalid("enabled, show_volunteers and show_buyers are required"))
		return
	}
	v, err := bs.UpdateBoard(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"), ports.BoardSettingsInput{
		Enabled: *req.Enabled, ShowVolunteers: *req.ShowVolunteers, ShowBuyers: *req.ShowBuyers, HiddenVolunteers: req.Hidden})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}
