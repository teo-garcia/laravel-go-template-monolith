package settings

import (
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

func TestDefaultsAreSafe(t *testing.T) {
	s, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.ThrottleLimit != 100 || !s.MetricsEnabled || !s.DocsEnabled || len(s.CORSOrigins) != 0 || s.TrustProxyHops != 0 {
		t.Fatalf("defaults = %+v", s)
	}
}

func TestParsesOrigins(t *testing.T) {
	s, err := Load(env(map[string]string{"CORS_ORIGINS": " https://a.example.com, http://localhost:3000 "}))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.CORSOrigins) != 2 || s.CORSOrigins[1] != "http://localhost:3000" {
		t.Fatalf("origins = %v", s.CORSOrigins)
	}
}

func TestRejectsEveryInvalidValueAtOnce(t *testing.T) {
	_, err := Load(env(map[string]string{
		"THROTTLE_LIMIT":   "0",
		"METRICS_ENABLED":  "yes please",
		"CORS_ORIGINS":     "example.com",
		"TRUST_PROXY_HOPS": "-1",
	}))
	if err == nil {
		t.Fatal("invalid settings were accepted")
	}
	for _, name := range []string{"THROTTLE_LIMIT", "METRICS_ENABLED", "CORS_ORIGINS", "TRUST_PROXY_HOPS"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
}
