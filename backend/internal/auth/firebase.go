// Package auth verifies Firebase ID tokens and resolves roles (CONTRACT section 4).
// Approach mirrors MahalFlow's firebaseauth verifier: Google securetoken x509 certs,
// RS256, aud/iss/exp/iat/sub checks, certs cached per Cache-Control.
package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CertsURL publishes the certificates that sign Firebase ID tokens.
const CertsURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

const clockSkew = 5 * time.Minute

var (
	ErrMalformed = errors.New("auth: malformed token")
	ErrSignature = errors.New("auth: invalid signature")
	ErrExpired   = errors.New("auth: token expired")
	ErrClaims    = errors.New("auth: invalid claims")
)

// Token is the verified subset of an ID token.
type Token struct {
	UID   string
	Phone string
}

// TokenVerifier verifies a bearer token. Fakeable in tests.
type TokenVerifier interface {
	Verify(ctx context.Context, idToken string) (*Token, error)
}

// KeySource returns signing keys by kid.
type KeySource interface {
	Keys(ctx context.Context) (map[string]*rsa.PublicKey, error)
}

// FirebaseVerifier is the production TokenVerifier.
type FirebaseVerifier struct {
	projectID string
	keys      KeySource
	now       func() time.Time
}

func NewFirebaseVerifier(projectID string, hc *http.Client) (*FirebaseVerifier, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, errors.New("auth: firebase project id required")
	}
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return NewFirebaseVerifierWithKeys(projectID, &HTTPKeySource{URL: CertsURL, HTTP: hc}), nil
}

func NewFirebaseVerifierWithKeys(projectID string, ks KeySource) *FirebaseVerifier {
	return &FirebaseVerifier{projectID: projectID, keys: ks, now: time.Now}
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type jwtClaims struct {
	Aud      string `json:"aud"`
	Iss      string `json:"iss"`
	Sub      string `json:"sub"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
	AuthTime int64  `json:"auth_time"`
	Phone    string `json:"phone_number"`
}

func (v *FirebaseVerifier) Verify(ctx context.Context, idToken string) (*Token, error) {
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) != 3 {
		return nil, ErrMalformed
	}
	var h jwtHeader
	if decodeSeg(parts[0], &h) != nil || h.Alg != "RS256" || h.Kid == "" {
		return nil, ErrMalformed
	}
	var c jwtClaims
	if decodeSeg(parts[1], &c) != nil {
		return nil, ErrMalformed
	}
	keys, err := v.keys.Keys(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth: load keys: %w", err)
	}
	pub, ok := keys[h.Kid]
	if !ok {
		return nil, fmt.Errorf("%w: unknown kid", ErrSignature)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrMalformed
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig) != nil {
		return nil, ErrSignature
	}
	now := v.now()
	switch {
	case c.Aud != v.projectID:
		return nil, fmt.Errorf("%w: aud", ErrClaims)
	case c.Iss != "https://securetoken.google.com/"+v.projectID:
		return nil, fmt.Errorf("%w: iss", ErrClaims)
	case c.Sub == "" || len(c.Sub) > 128:
		return nil, fmt.Errorf("%w: sub", ErrClaims)
	case c.Exp == 0 || now.After(time.Unix(c.Exp, 0).Add(clockSkew)):
		return nil, ErrExpired
	case time.Unix(c.Iat, 0).After(now.Add(clockSkew)):
		return nil, fmt.Errorf("%w: iat", ErrClaims)
	case c.AuthTime == 0 || time.Unix(c.AuthTime, 0).After(now.Add(clockSkew)):
		return nil, fmt.Errorf("%w: auth_time", ErrClaims)
	}
	return &Token{UID: c.Sub, Phone: c.Phone}, nil
}

func decodeSeg(seg string, out any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// HTTPKeySource fetches and caches the x509 cert JSON.
type HTTPKeySource struct {
	URL  string
	HTTP *http.Client

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	expires time.Time
}

var maxAgeRe = regexp.MustCompile(`max-age=(\d+)`)

func (s *HTTPKeySource) Keys(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys != nil && time.Now().Before(s.expires) {
		return s.keys, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		if s.keys != nil {
			return s.keys, nil // stale keys through a transient outage
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		if s.keys != nil {
			return s.keys, nil
		}
		return nil, fmt.Errorf("certs endpoint: status %d err %v", resp.StatusCode, err)
	}
	keys, err := ParseCertificates(body)
	if err != nil {
		return nil, err
	}
	ttl := time.Hour
	if m := maxAgeRe.FindStringSubmatch(resp.Header.Get("Cache-Control")); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			ttl = time.Duration(n) * time.Second
		}
	}
	s.keys, s.expires = keys, time.Now().Add(ttl)
	return keys, nil
}

// ParseCertificates decodes {kid: PEM cert} JSON.
func ParseCertificates(body []byte) (map[string]*rsa.PublicKey, error) {
	var raw map[string]string
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse certs: %w", err)
	}
	out := map[string]*rsa.PublicKey{}
	for kid, p := range raw {
		blk, _ := pem.Decode([]byte(p))
		if blk == nil {
			continue
		}
		cert, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			continue
		}
		if pub, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			out[kid] = pub
		}
	}
	if len(out) == 0 {
		return nil, errors.New("parse certs: no usable RSA certificates")
	}
	return out, nil
}
