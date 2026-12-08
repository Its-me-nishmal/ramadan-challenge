package config

import "testing"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := FromLookup(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.Env != "dev" || c.DBName != "ramadan_challenge" || c.StateCode != "KL" || c.FeeBPS != 500 || c.GatewayBPS != 200 {
		t.Fatalf("%+v", c)
	}
}

func TestProductionGuards(t *testing.T) {
	if _, err := FromLookup(env(map[string]string{"ENV": "production"})); err == nil {
		t.Fatal("production needs required vars")
	}
	full := map[string]string{"ENV": "production", "MONGO_URI": "x", "FIREBASE_PROJECT_ID": "p", "PG_API_KEY": "k", "PG_SALT": "s",
		"PG_RETURN_URL": "https://a/r", "MAHALFLOW_MONGO_URI": "m", "MAHALFLOW_DB_NAME": "d", "PUBLIC_BASE_URL": "https://w", "TRACK_SECRET": "0123456789abcdef", "CORS_ORIGINS": "https://w"}
	if _, err := FromLookup(env(full)); err != nil {
		t.Fatal(err)
	}
	full["AUTH_DEV_BYPASS"] = "true"
	if _, err := FromLookup(env(full)); err == nil {
		t.Fatal("dev bypass in production must fail")
	}
	delete(full, "AUTH_DEV_BYPASS")
	full["PAYMENT_TEST_MODE"] = "true"
	if _, err := FromLookup(env(full)); err == nil {
		t.Fatal("test mode in production must fail")
	}
}

func TestParsing(t *testing.T) {
	c, err := FromLookup(env(map[string]string{"CORS_ORIGINS": " a , b,,", "SUPER_ADMIN_UIDS": "u1,u2", "FEE_BPS": "300", "AUTH_DEV_BYPASS": "true"}))
	if err != nil || len(c.CORSOrigins) != 2 || len(c.SuperAdminUIDs) != 2 || c.FeeBPS != 300 || !c.AuthDevBypass {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := FromLookup(env(map[string]string{"FEE_BPS": "abc", "PORT": "0"})); err == nil {
		t.Fatal("bad numbers")
	}
}
