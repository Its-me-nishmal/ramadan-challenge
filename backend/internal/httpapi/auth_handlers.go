package httpapi

import (
	"context"
	"net/http"
	"strings"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/ports"
)

type authVolunteerView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	RefCode string `json:"ref_code"`
	Status  string `json:"status"`
}

type authMeResp struct {
	Role      string             `json:"role"`
	Phone     string             `json:"phone"`
	MahalID   string             `json:"mahal_id,omitempty"`
	MahalName string             `json:"mahal_name,omitempty"`
	Volunteer *authVolunteerView `json:"volunteer,omitempty"`
}

func (s *Server) resolveAuthMe(ctx context.Context, id *auth.Identity) authMeResp {
	phone := ports.Last10Digits(id.Phone)
	if phone == "" {
		phone = id.Phone
	}
	res := authMeResp{Role: string(ports.RolePublic), Phone: phone}

	if id.Dev {
		if id.DevActor.Role != "" {
			res.Role = string(id.DevActor.Role)
		}
		if id.DevActor.MahalID != "" {
			res.MahalID = id.DevActor.MahalID
			res.MahalName = s.mahalName(ctx, id.DevActor.MahalID)
		}
		if id.DevActor.VolunteerID != "" {
			if v, err := s.Store.Volunteers.ByID(ctx, id.DevActor.VolunteerID); err == nil && v != nil {
				res.Volunteer = &authVolunteerView{ID: v.ID, Name: v.Name, RefCode: v.RefCode, Status: v.Status}
			}
		}
		return res
	}

	if _, err := s.Auth.Resolve(ctx, id, ports.RoleSuper); err == nil {
		res.Role = string(ports.RoleSuper)
		return res
	}
	if act, err := s.Auth.Resolve(ctx, id, ports.RoleMahalAdmin); err == nil {
		res.Role = string(ports.RoleMahalAdmin)
		res.MahalID = act.MahalID
		res.MahalName = s.mahalName(ctx, act.MahalID)
		return res
	}
	if act, err := s.Auth.Resolve(ctx, id, ports.RoleVolunteer); err == nil {
		res.Role = string(ports.RoleVolunteer)
		if v, err := s.Store.Volunteers.ByID(ctx, act.VolunteerID); err == nil && v != nil {
			res.Volunteer = &authVolunteerView{ID: v.ID, Name: v.Name, RefCode: v.RefCode, Status: v.Status}
		}
		return res
	}
	return res
}

func (s *Server) authMe(w http.ResponseWriter, r *http.Request) {
	id := auth.IdentityFrom(r.Context())
	if id == nil {
		s.authFail(w, r, auth.ErrUnauthenticated)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, s.resolveAuthMe(r.Context(), id))
}

func (s *Server) devOtpSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	phone := ports.Last10Digits(req.Phone)
	if phone == "" {
		s.fail(w, r, invalid("valid 10-digit phone required"))
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":      true,
		"dev_otp": "123456",
	})
}

func (s *Server) devOtpVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
		OTP   string `json:"otp"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	phone := ports.Last10Digits(req.Phone)
	if phone == "" {
		s.fail(w, r, invalid("valid 10-digit phone required"))
		return
	}
	if strings.TrimSpace(req.OTP) != "123456" {
		writeError(w, r, http.StatusUnauthorized, "invalid_otp", "invalid OTP")
		return
	}
	id := &auth.Identity{UID: "phone:" + phone, Phone: phone}
	me := s.resolveAuthMe(r.Context(), id)
	out := map[string]any{
		"ok":    true,
		"phone": phone,
		"role":  me.Role,
	}
	if me.MahalID != "" {
		out["mahal_id"] = me.MahalID
		out["mahal_name"] = me.MahalName
	}
	if me.Volunteer != nil {
		out["volunteer"] = me.Volunteer
	}
	writeJSON(w, 200, out)
}
