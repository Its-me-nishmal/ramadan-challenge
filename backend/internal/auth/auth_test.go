package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const proj = "rc-test"

type signer struct {
	key *rsa.PrivateKey
	kid string
}

func newSigner(t *testing.T, kid string) *signer {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return &signer{k, kid}
}

func (s *signer) certJSON(t *testing.T) []byte {
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "t"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &s.key.PublicKey, s.key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]string{s.kid: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))})
	return b
}

func (s *signer) token(t *testing.T, mod func(c map[string]any)) string {
	now := time.Now()
	c := map[string]any{"aud": proj, "iss": "https://securetoken.google.com/" + proj, "sub": "uid-1",
		"iat": now.Add(-time.Minute).Unix(), "auth_time": now.Add(-time.Minute).Unix(), "exp": now.Add(time.Hour).Unix(),
		"phone_number": "+919999999999"}
	if mod != nil {
		mod(c)
	}
	hb, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": s.kid, "typ": "JWT"})
	cb, _ := json.Marshal(c)
	signing := base64.RawURLEncoding.EncodeToString(hb) + "." + base64.RawURLEncoding.EncodeToString(cb)
	d := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func verifier(t *testing.T, s *signer) (*FirebaseVerifier, *int) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(s.certJSON(t))
	}))
	t.Cleanup(srv.Close)
	v, _ := NewFirebaseVerifier(proj, nil)
	v.keys = &HTTPKeySource{URL: srv.URL, HTTP: srv.Client()}
	return v, &hits
}

func TestFirebaseVerifier(t *testing.T) {
	s := newSigner(t, "k1")
	v, hits := verifier(t, s)
	ctx := context.Background()

	tok, err := v.Verify(ctx, s.token(t, nil))
	if err != nil || tok.UID != "uid-1" || tok.Phone != "+919999999999" {
		t.Fatalf("%+v %v", tok, err)
	}
	v.Verify(ctx, s.token(t, nil))
	if *hits != 1 {
		t.Fatalf("certs not cached: %d fetches", *hits)
	}

	cases := map[string]struct {
		mod  func(map[string]any)
		want error
	}{
		"expired":    {func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, ErrExpired},
		"wrong aud":  {func(c map[string]any) { c["aud"] = "other" }, ErrClaims},
		"wrong iss":  {func(c map[string]any) { c["iss"] = "https://securetoken.google.com/other" }, ErrClaims},
		"no sub":     {func(c map[string]any) { c["sub"] = "" }, ErrClaims},
		"future iat": {func(c map[string]any) { c["iat"] = time.Now().Add(time.Hour).Unix() }, ErrClaims},
	}
	for name, tc := range cases {
		if _, err := v.Verify(ctx, s.token(t, tc.mod)); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v want %v", name, err, tc.want)
		}
	}
	// signed by a different key with same kid
	evil := newSigner(t, "k1")
	if _, err := v.Verify(ctx, evil.token(t, nil)); !errors.Is(err, ErrSignature) {
		t.Errorf("forged: %v", err)
	}
	// unknown kid
	if _, err := v.Verify(ctx, newSigner(t, "zzz").token(t, nil)); !errors.Is(err, ErrSignature) {
		t.Errorf("kid: %v", err)
	}
	for _, bad := range []string{"", "a.b", "a.b.c", "not-a-jwt"} {
		if _, err := v.Verify(ctx, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

type fakeDir struct {
	admins map[string]string // phone -> mahal
	err    error
}

func (f fakeDir) ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error) {
	if f.err != nil {
		return nil, f.err
	}
	if m, ok := f.admins[phone]; ok {
		return &domain.AdminRef{MahalID: m}, nil
	}
	return nil, ports.ErrNotFound
}

type fakeVols struct {
	ports.VolunteerRepo
	byUID   map[string]string
	byPhone map[string]string
}

func (f fakeVols) ByFirebaseUID(ctx context.Context, uid string) (*domain.Volunteer, error) {
	if id, ok := f.byUID[uid]; ok {
		return &domain.Volunteer{ID: id}, nil
	}
	return nil, ports.ErrNotFound
}

func (f fakeVols) ByPhone(ctx context.Context, phone string) (*domain.Volunteer, error) {
	if id, ok := f.byPhone[ports.Last10Digits(phone)]; ok {
		return &domain.Volunteer{ID: id}, nil
	}
	return nil, ports.ErrNotFound
}

type okVerifier struct{}

func (okVerifier) Verify(ctx context.Context, tok string) (*Token, error) {
	if tok == "bad" {
		return nil, ErrSignature
	}
	if strings.HasPrefix(tok, "nophone-") {
		return &Token{UID: tok}, nil
	}
	return &Token{UID: tok, Phone: "+91" + tok}, nil
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrForbidden) {
		w.WriteHeader(403)
		return
	}
	w.WriteHeader(401)
}

func call(mw func(http.Handler) http.Handler, req *http.Request) (int, ports.Actor) {
	var got ports.Actor
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = ActorFrom(r.Context()); w.WriteHeader(200) })).ServeHTTP(rec, req)
	return rec.Code, got
}

func TestRoleResolution(t *testing.T) {
	a := NewAuthenticator(okVerifier{}, []string{" boss ", ""}, fakeDir{admins: map[string]string{"+91adm": "m1"}},
		fakeVols{byUID: map[string]string{"vol": "v1", "adm": "v2"}}, false, false)
	get := func(path, bearer string) *http.Request {
		r := httptest.NewRequest("GET", path, nil)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		return r
	}
	sup := a.RequireRole(ports.RoleSuper, false, fail)
	adm := a.RequireRole(ports.RoleMahalAdmin, false, fail)
	vol := a.RequireRole(ports.RoleVolunteer, false, fail)

	if c, ac := call(sup, get("/", "boss")); c != 200 || ac.Role != ports.RoleSuper {
		t.Fatalf("super %d %+v", c, ac)
	}
	if c, _ := call(sup, get("/", "adm")); c != 403 {
		t.Fatal("admin must not be super")
	}
	if c, ac := call(adm, get("/", "adm")); c != 200 || ac.MahalID != "m1" {
		t.Fatalf("admin %d %+v", c, ac)
	}
	if c, ac := call(vol, get("/", "adm")); c != 200 || ac.VolunteerID != "v2" {
		t.Fatalf("same uid, volunteer role: %d %+v", c, ac)
	}
	if c, _ := call(adm, get("/", "vol")); c != 403 {
		t.Fatal("unknown phone is not admin")
	}
	if c, _ := call(adm, get("/", "nophone-adm")); c != 403 {
		t.Fatal("token without phone_number claim cannot be admin")
	}
	if c, _ := call(vol, get("/", "")); c != 401 {
		t.Fatal("missing token")
	}
	if c, _ := call(vol, get("/", "bad")); c != 401 {
		t.Fatal("bad token")
	}
	// access_token only when allowed
	if c, _ := call(vol, get("/?access_token=vol", "")); c != 401 {
		t.Fatal("query token must be refused on non-SSE routes")
	}
	if c, ac := call(a.RequireRole(ports.RoleVolunteer, true, fail), get("/?access_token=vol", "")); c != 200 || ac.VolunteerID != "v1" {
		t.Fatalf("sse query token %d", c)
	}
	// directory outage is not a silent 403 pass; resolved error bubbles to fail()
	a2 := NewAuthenticator(okVerifier{}, nil, fakeDir{err: errors.New("mongo down")}, nil, false, false)
	if c, _ := call(a2.RequireRole(ports.RoleMahalAdmin, false, func(w http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, ErrForbidden) {
			t.Error("outage must not look like forbidden")
		}
		w.WriteHeader(503)
	}), get("/", "adm")); c != 503 {
		t.Fatal("outage")
	}
}

func TestDevBypass(t *testing.T) {
	mk := func(production, bypass bool) *Authenticator {
		return NewAuthenticator(okVerifier{}, nil, fakeDir{}, fakeVols{}, production, bypass)
	}
	req := func() *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Dev-Role", "mahal_admin")
		r.Header.Set("X-Dev-Mahal", "m9")
		return r
	}
	if c, ac := call(mk(false, true).RequireRole(ports.RoleMahalAdmin, false, fail), req()); c != 200 || ac.MahalID != "m9" {
		t.Fatalf("dev bypass %d %+v", c, ac)
	}
	if c, _ := call(mk(true, true).RequireRole(ports.RoleMahalAdmin, false, fail), req()); c != 401 {
		t.Fatal("bypass must be dead in production")
	}
	if c, _ := call(mk(false, false).RequireRole(ports.RoleMahalAdmin, false, fail), req()); c != 401 {
		t.Fatal("bypass requires flag")
	}
	if c, _ := call(mk(false, true).RequireRole(ports.RoleSuper, false, fail), req()); c != 403 {
		t.Fatal("dev role mismatch")
	}
}

func TestDevPhoneBypass(t *testing.T) {
	a := NewAuthenticator(okVerifier{}, nil, fakeDir{admins: map[string]string{"9876543210": "m1"}},
		fakeVols{byPhone: map[string]string{"9876543211": "v1"}}, false, true).
		WithSuperPhones([]string{"+919000000000"})

	reqPhone := func(path, phone string) *http.Request {
		r := httptest.NewRequest("GET", path, nil)
		if phone != "" {
			r.Header.Set("X-Dev-Phone", phone)
		}
		return r
	}

	if c, ac := call(a.RequireRole(ports.RoleSuper, false, fail), reqPhone("/", "9000000000")); c != 200 || ac.Role != ports.RoleSuper {
		t.Fatalf("super phone: %d %+v", c, ac)
	}
	if c, ac := call(a.RequireRole(ports.RoleMahalAdmin, false, fail), reqPhone("/", "+91 9876543210")); c != 200 || ac.MahalID != "m1" {
		t.Fatalf("admin phone: %d %+v", c, ac)
	}
	if c, ac := call(a.RequireRole(ports.RoleVolunteer, false, fail), reqPhone("/", "9876543211")); c != 200 || ac.VolunteerID != "v1" {
		t.Fatalf("vol phone: %d %+v", c, ac)
	}
	if c, _ := call(a.RequireRole(ports.RoleVolunteer, false, fail), reqPhone("/?dev_phone=9876543211", "")); c != 401 {
		t.Fatalf("dev_phone query must be refused on non-SSE routes: %d", c)
	}
	if c, ac := call(a.RequireRole(ports.RoleVolunteer, true, fail), reqPhone("/?dev_phone=9876543211", "")); c != 200 || ac.VolunteerID != "v1" {
		t.Fatalf("sse dev_phone query: %d %+v", c, ac)
	}
}
