package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsSecretKey(t *testing.T) {
	secret := []string{"api_token", "APIToken", "key", "secret_access_key", "password", "client_secret", "tsig", "private_key", "AccKeySecret"}
	public := []string{"key_name", "key_alg", "access_key_id", "region", "server", "username", "zone", "api_url", "private_key_path", "sub_auth_user", "tenant_id"}
	for _, k := range secret {
		if !IsSecretKey(k) {
			t.Errorf("%q should be secret", k)
		}
	}
	for _, k := range public {
		if IsSecretKey(k) {
			t.Errorf("%q should not be secret", k)
		}
	}
}

func withEndpointConfig(cfg string) string {
	return strings.Replace(base, "{provider: stub, zone: example.com}", "{provider: stub, zone: example.com, config: "+cfg+"}", 1)
}

func TestLiteralSecretsRejected(t *testing.T) {
	t.Setenv("DDD_T_TOK", "x")
	_, err := Parse([]byte(withEndpointConfig(`{api_token: hunter2}`)))
	if err == nil || !strings.Contains(err.Error(), "DDD_E_API_TOKEN") {
		t.Fatalf("expected literal secret error naming the env var, got %v", err)
	}
	for _, ok := range []string{`{api_token: "${DDD_T_TOK}"}`, `{api_token: {file: /run/secrets/x}}`, `{region: eu-west-1, key_name: k.}`} {
		if _, err := Parse([]byte(withEndpointConfig(ok))); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
}

func TestResolveConfig(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "tok")
	os.WriteFile(f, []byte("from-file\n"), 0o600)
	t.Setenv("DDD_HOME_RFC_API_TOKEN", "from-env")
	t.Setenv("DDD_HOME_RFC_KEY_FILE", f)

	ep := Endpoint{Config: map[string]any{"server": "s", "Password": map[string]any{"file": f}}}
	got, err := ep.ResolveConfig("home-rfc", []string{"server", "api_token", "key", "password", "zone_token"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"server": "s", "Password": "from-file", "api_token": "from-env", "key": "from-file"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}

	t.Setenv("DDD_HOME_RFC_KEY", "both")
	if _, err := ep.ResolveConfig("home-rfc", []string{"key"}); err == nil {
		t.Fatal("expected error when both VAR and VAR_FILE are set")
	}
	if _, err := (Endpoint{Config: map[string]any{"x": map[string]any{"file": "/nonexistent"}}}).ResolveConfig("e", nil); err == nil {
		t.Fatal("expected missing file error")
	}
}
