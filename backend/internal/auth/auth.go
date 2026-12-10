package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

var (
	ErrUnauthenticated = errors.New("auth: unauthenticated")
	ErrForbidden       = errors.New("auth: forbidden")
)

// Identity is an authenticated caller. Role is only set once a role was required and resolved.
type Identity struct {
	UID   string
	Phone string
	// Dev is set when produced by the dev bypass; DevActor holds the claimed actor.
	Dev      bool
	DevActor ports.Actor
}

// AdminPhoneResolver resolves MahalFlow admins by phone (they have no Firebase uid).
// Structurally identical to ports.AdminByPhone (Agent A), declared here so auth compiles standalone.
type AdminPhoneResolver interface {
	ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error)
}

// Authenticator authenticates requests and resolves roles.
type Authenticator struct {
	Verifier    TokenVerifier
	SuperUIDs   map[string]bool
	SuperPhones map[string]bool
	AdminPhones AdminPhoneResolver
	Volunteers  ports.VolunteerRepo
	DevBypass   bool // caller must already have checked ENV != production
	Log         *slog.Logger
	seen        sync.Map // role|uid -> time of last "granted" log (throttle)
}

// WithLogger enables auth diagnostics (token failures, role decisions). Never logs tokens.
func (a *Authenticator) WithLogger(l *slog.Logger) *Authenticator {
	a.Log = l
	return a
}

// MaskPhone keeps only the country prefix hint and last 4 digits: "+91******4567".
func MaskPhone(p string) string {
	if len(p) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(p)-4) + p[len(p)-4:]
}

func (a *Authenticator) logf(level slog.Level, msg string, args ...any) {
	if a.Log != nil {
		a.Log.Log(context.Background(), level, msg, args...)
	}
}

// logGranted logs a role grant at most once per 10 minutes per (role, uid).
func (a *Authenticator) logGranted(role ports.Role, id *Identity) {
	if a.Log == nil {
		return
	}
	k := string(role) + "|" + id.UID
	if t, ok := a.seen.Load(k); ok && time.Since(t.(time.Time)) < 10*time.Minute {
		return
	}
	a.seen.Store(k, time.Now())
	a.logf(slog.LevelInfo, "auth: role granted", "role", role, "uid", id.UID, "phone", MaskPhone(id.Phone))
}

// NewAuthenticator builds one. devBypass is honoured only if production is false.
func NewAuthenticator(v TokenVerifier, superUIDs []string, m AdminPhoneResolver, vr ports.VolunteerRepo, production, devBypass bool) *Authenticator {
	set := map[string]bool{}
	for _, u := range superUIDs {
		if u = strings.TrimSpace(u); u != "" {
			set[u] = true
		}
	}
	return &Authenticator{Verifier: v, SuperUIDs: set, AdminPhones: m, Volunteers: vr, DevBypass: devBypass && !production}
}

// WithSuperPhones configures phone numbers (last 10 digits) that resolve to RoleSuper.
func (a *Authenticator) WithSuperPhones(phones []string) *Authenticator {
	set := map[string]bool{}
	for _, p := range phones {
		if k := ports.Last10Digits(p); k != "" {
			set[k] = true
		}
	}
	a.SuperPhones = set
	return a
}

// Authenticate extracts the caller. allowQuery enables the ?access_token= fallback (SSE routes only).
func (a *Authenticator) Authenticate(r *http.Request, allowQuery bool) (*Identity, error) {
	if a.DevBypass {
		// Dev only (DevBypass is forced false in production). SSE routes (allowQuery) also accept the
		// same values as ?dev_role= &dev_mahal= &dev_volunteer= &dev_uid= because EventSource cannot set headers.
		get := func(header, query string) string {
			if v := r.Header.Get(header); v != "" {
				return v
			}
			if allowQuery {
				return r.URL.Query().Get(query)
			}
			return ""
		}
		role, uid := get("X-Dev-Role", "dev_role"), get("X-Dev-UID", "dev_uid")
		rawPhone := get("X-Dev-Phone", "dev_phone")
		phone := ports.Last10Digits(rawPhone)
		if phone == "" {
			phone = rawPhone
		}
		if role != "" || uid != "" {
			if uid == "" {
				uid = "dev-uid"
			}
			return &Identity{UID: uid, Phone: phone, Dev: true, DevActor: ports.Actor{
				Role: ports.Role(role), UID: uid,
				MahalID: get("X-Dev-Mahal", "dev_mahal"), VolunteerID: get("X-Dev-Volunteer", "dev_volunteer"),
			}}, nil
		}
		if rawPhone != "" {
			norm := ports.Last10Digits(rawPhone)
			if norm == "" {
				return nil, ErrUnauthenticated
			}
			return &Identity{UID: "phone:" + norm, Phone: norm}, nil
		}
	}
	tok := ""
	if h := r.Header.Get("Authorization"); h != "" {
		if len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") {
			return nil, ErrUnauthenticated
		}
		tok = strings.TrimSpace(h[7:])
	} else if allowQuery {
		tok = r.URL.Query().Get("access_token")
	}
	if tok == "" || a.Verifier == nil {
		if tok == "" && r.Header.Get("Authorization") != "" {
			a.logf(slog.LevelWarn, "auth: empty bearer token")
		}
		return nil, ErrUnauthenticated
	}
	t, err := a.Verifier.Verify(r.Context(), tok)
	if err != nil {
		a.logf(slog.LevelWarn, "auth: firebase token rejected", "reason", err.Error())
		return nil, ErrUnauthenticated
	}
	if t.Phone == "" {
		a.logf(slog.LevelWarn, "auth: token has no phone_number claim", "uid", t.UID)
	}
	return &Identity{UID: t.UID, Phone: t.Phone}, nil
}

// Resolve turns an identity into an Actor for the wanted role. ErrForbidden if the identity lacks it.
// Infrastructure errors from directories are returned as-is.
func (a *Authenticator) Resolve(ctx context.Context, id *Identity, want ports.Role) (ports.Actor, error) {
	act, err := a.resolve(ctx, id, want)
	switch {
	case err == nil:
		a.logGranted(want, id)
	case errors.Is(err, ErrForbidden):
		// A mahal admin hitting a super route (or vice versa) is expected: debug only.
		a.logf(slog.LevelDebug, "auth: role denied", "role", want, "uid", id.UID, "phone", MaskPhone(id.Phone))
	default:
		a.logf(slog.LevelError, "auth: role lookup failed", "role", want, "uid", id.UID, "err", err.Error())
	}
	return act, err
}

func (a *Authenticator) resolve(ctx context.Context, id *Identity, want ports.Role) (ports.Actor, error) {
	if id.Dev {
		d := id.DevActor
		if d.Role != want {
			return ports.Actor{}, ErrForbidden
		}
		if want == ports.RoleMahalAdmin && d.MahalID == "" || want == ports.RoleVolunteer && d.VolunteerID == "" {
			return ports.Actor{}, ErrForbidden
		}
		return d, nil
	}
	switch want {
	case ports.RoleSuper:
		if a.SuperUIDs[id.UID] || (id.Phone != "" && a.SuperPhones[ports.Last10Digits(id.Phone)]) {
			return ports.Actor{Role: ports.RoleSuper, UID: id.UID}, nil
		}
	case ports.RoleMahalAdmin:
		// Admins are keyed by the verified phone_number claim, never by uid.
		if a.AdminPhones == nil || id.Phone == "" {
			break
		}
		ad, err := a.AdminPhones.ResolveAdminByPhone(ctx, id.Phone)
		if err == nil && ad != nil && ad.MahalID != "" {
			return ports.Actor{Role: ports.RoleMahalAdmin, UID: id.UID, MahalID: ad.MahalID}, nil
		}
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			return ports.Actor{}, err
		}
	case ports.RoleVolunteer:
		if a.Volunteers == nil {
			break
		}
		if id.UID != "" {
			v, err := a.Volunteers.ByFirebaseUID(ctx, id.UID)
			if err == nil && v != nil {
				return ports.Actor{Role: ports.RoleVolunteer, UID: id.UID, VolunteerID: v.ID}, nil
			}
			if err != nil && !errors.Is(err, ports.ErrNotFound) {
				return ports.Actor{}, err
			}
		}
		if id.Phone != "" {
			if vp, ok := a.Volunteers.(ports.VolunteerByPhone); ok {
				v, err := vp.ByPhone(ctx, ports.Last10Digits(id.Phone))
				if err == nil && v != nil {
					return ports.Actor{Role: ports.RoleVolunteer, UID: id.UID, VolunteerID: v.ID}, nil
				}
				if err != nil && !errors.Is(err, ports.ErrNotFound) {
					return ports.Actor{}, err
				}
			}
		}
	}
	return ports.Actor{}, ErrForbidden
}

type ctxKey int

const (
	actorKey ctxKey = iota
	identityKey
)

func WithActor(ctx context.Context, a ports.Actor) context.Context {
	return context.WithValue(ctx, actorKey, a)
}

// ActorFrom returns the actor placed by RequireRole; zero Actor (RolePublic) if none.
func ActorFrom(ctx context.Context) ports.Actor {
	a, _ := ctx.Value(actorKey).(ports.Actor)
	return a
}

func WithIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, identityKey, id)
}

func IdentityFrom(ctx context.Context) *Identity {
	id, _ := ctx.Value(identityKey).(*Identity)
	return id
}

// ErrorWriter lets the HTTP layer render auth failures in its own JSON envelope.
type ErrorWriter func(w http.ResponseWriter, r *http.Request, err error)

// RequireUID authenticates only (e.g. volunteer register, before any role exists).
func (a *Authenticator) RequireUID(allowQuery bool, fail ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := a.Authenticate(r, allowQuery)
			if err != nil {
				fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), id)))
		})
	}
}

// RequireRole authenticates and resolves want, placing the Actor in the context.
func (a *Authenticator) RequireRole(want ports.Role, allowQuery bool, fail ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := a.Authenticate(r, allowQuery)
			if err != nil {
				fail(w, r, err)
				return
			}
			act, err := a.Resolve(r.Context(), id, want)
			if err != nil {
				fail(w, r, err)
				return
			}
			ctx := WithIdentity(WithActor(r.Context(), act), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
