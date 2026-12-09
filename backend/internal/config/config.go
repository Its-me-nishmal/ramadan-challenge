// Package config parses environment variables (CONTRACT section 3).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port        string
	Env         string // dev|production
	CORSOrigins []string
	WebDir      string // optional: built web app (web/dist) served by this server; empty = API only

	MongoURI         string
	DBName           string
	MahalFlowURI     string
	MahalFlowDBName  string
	FirebaseProject  string
	AuthDevBypass    bool
	SuperAdminUIDs   []string
	SuperAdminPhones []string

	PGAPIURL        string
	PGAPIKey        string
	PGSalt          string
	PGInfoAPIURL    string
	PGReturnURL     string
	PGFallbackEmail string // optional extra: PG_FALLBACK_EMAIL
	PaymentTest     bool

	PublicBaseURL string
	StateCode     string
	FeeBPS        int64
	GatewayBPS    int64

	TrustProxy bool // optional extra: TRUST_PROXY (use X-Forwarded-For for rate limiting)
	// TrackSecret (TRACK_SECRET) keys the order track tokens; must be stable across restarts.
	TrackSecret string
}

func (c *Config) Production() bool { return c.Env == "production" }

// DevSimulator reports whether the dev payment simulator may be exposed (never in production).
func (c *Config) DevSimulator() bool { return !c.Production() && c.PaymentTest }

// Load reads os.Getenv.
func Load() (*Config, error) { return FromLookup(os.Getenv) }

// FromLookup parses using get (tests inject a map).
func FromLookup(get func(string) string) (*Config, error) {
	str := func(k, def string) string {
		if v := strings.TrimSpace(get(k)); v != "" {
			return v
		}
		return def
	}
	var errs []error
	boolean := func(k string) bool {
		v := strings.TrimSpace(get(k))
		if v == "" {
			return false
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: not a boolean", k))
		}
		return b
	}
	num := func(k string, def int64) int64 {
		v := strings.TrimSpace(get(k))
		if v == "" {
			return def
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 || n > 10000 {
			errs = append(errs, fmt.Errorf("%s: want integer 0..10000", k))
			return def
		}
		return n
	}
	list := func(k string) []string {
		var out []string
		for _, p := range strings.Split(get(k), ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}

	c := &Config{
		Port:             str("PORT", "8080"),
		Env:              strings.ToLower(str("ENV", "dev")),
		CORSOrigins:      list("CORS_ORIGINS"),
		WebDir:           str("WEB_DIR", ""),
		MongoURI:         str("MONGO_URI", ""),
		DBName:           str("DB_NAME", "ramadan_challenge"),
		MahalFlowURI:     str("MAHALFLOW_MONGO_URI", ""),
		MahalFlowDBName:  str("MAHALFLOW_DB_NAME", ""),
		FirebaseProject:  str("FIREBASE_PROJECT_ID", ""),
		AuthDevBypass:    boolean("AUTH_DEV_BYPASS"),
		SuperAdminUIDs:   list("SUPER_ADMIN_UIDS"),
		SuperAdminPhones: list("SUPER_ADMIN_PHONES"),
		PGAPIURL:         str("PG_API_URL", ""),
		PGAPIKey:         str("PG_API_KEY", ""),
		PGSalt:           str("PG_SALT", ""),
		PGInfoAPIURL:     str("PG_INFO_API_URL", ""),
		PGReturnURL:      str("PG_RETURN_URL", ""),
		PGFallbackEmail:  str("PG_FALLBACK_EMAIL", ""),
		PaymentTest:      boolean("PAYMENT_TEST_MODE"),
		PublicBaseURL:    strings.TrimRight(str("PUBLIC_BASE_URL", "http://localhost:5173"), "/"),
		StateCode:        str("CAMPAIGN_STATE_CODE", "KL"),
		FeeBPS:           num("FEE_BPS", 500),
		GatewayBPS:       num("GATEWAY_BPS", 200),
		TrustProxy:       boolean("TRUST_PROXY"),
		TrackSecret:      str("TRACK_SECRET", ""),
	}
	if c.Env != "dev" && c.Env != "production" {
		errs = append(errs, fmt.Errorf("ENV: want dev|production, got %q", c.Env))
	}
	if !c.Production() && len(c.SuperAdminPhones) == 0 && strings.TrimSpace(get("SUPER_ADMIN_PHONES")) == "" {
		c.SuperAdminPhones = []string{"9000000000"}
	}
	if n, err := strconv.Atoi(c.Port); err != nil || n < 1 || n > 65535 {
		errs = append(errs, fmt.Errorf("PORT: invalid %q", c.Port))
	}
	if c.Production() {
		if c.AuthDevBypass {
			errs = append(errs, errors.New("AUTH_DEV_BYPASS must not be true in production"))
		}
		for k, v := range map[string]string{
			"MONGO_URI": c.MongoURI, "FIREBASE_PROJECT_ID": c.FirebaseProject, "PG_API_KEY": c.PGAPIKey,
			"PG_SALT": c.PGSalt, "PG_RETURN_URL": c.PGReturnURL, "MAHALFLOW_MONGO_URI": c.MahalFlowURI,
			"MAHALFLOW_DB_NAME": c.MahalFlowDBName, "TRACK_SECRET": c.TrackSecret, "PUBLIC_BASE_URL": get("PUBLIC_BASE_URL"),
		} {
			if strings.TrimSpace(v) == "" {
				errs = append(errs, fmt.Errorf("%s is required in production", k))
			}
		}
		if len(c.CORSOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ORIGINS is required in production"))
		}
		if c.PaymentTest {
			errs = append(errs, errors.New("PAYMENT_TEST_MODE must be false in production"))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}
