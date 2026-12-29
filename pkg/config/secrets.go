package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Secrets never live in the config file. A secret-looking provider setting
// must be given as ${ENV_VAR}, as {file: /path}, or be omitted entirely, in
// which case it is read from DDD_<ENDPOINT>_<KEY> or DDD_<ENDPOINT>_<KEY>_FILE.

func normalize(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(s))
}

var (
	secretWords = []string{"key", "token", "secret", "pass", "credential", "auth", "private", "bearer", "cookie", "tsig"}
	// Settings that merely identify or locate something: key_name, access_key_id, ...
	publicSuffixes = []string{"name", "alg", "algorithm", "id", "url", "uri", "type", "file", "path", "endpoint", "server", "host", "region", "user", "storage"}
)

// IsSecretKey reports whether a provider setting looks like a credential.
func IsSecretKey(key string) bool {
	k := normalize(key)
	for _, s := range publicSuffixes {
		if strings.HasSuffix(k, s) {
			return false
		}
	}
	for _, w := range secretWords {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// isFileRef reports whether v is a {file: path} mapping.
func isFileRef(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return "", false
	}
	p, ok := m["file"].(string)
	return p, ok
}

var envRefOnly = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*\}`)

// checkNoLiteralSecrets runs on the config as written, before ${VAR} expansion.
func checkNoLiteralSecrets(c *Config) error {
	for name, ep := range c.Endpoints {
		for k, v := range ep.Config {
			if !IsSecretKey(k) {
				continue
			}
			if _, ok := isFileRef(v); ok {
				continue
			}
			if s, ok := v.(string); ok && (s == "" || envRefOnly.MatchString(s)) {
				continue
			}
			return fmt.Errorf("endpoint %q: %q looks like a secret and must not be written in the config file; "+
				"use ${VAR}, {file: /path}, or omit it and set %s (or %s_FILE)",
				name, k, EnvName(name, k), EnvName(name, k))
		}
	}
	return nil
}

// EnvName is the environment variable consulted for endpoint's setting key.
func EnvName(endpoint, key string) string {
	up := func(s string) string {
		return strings.Trim(regexp.MustCompile(`[^A-Z0-9]+`).ReplaceAllString(strings.ToUpper(s), "_"), "_")
	}
	return "DDD_" + up(endpoint) + "_" + up(key)
}

// ResolveConfig returns the provider settings for endpoint name with
// {file:} references read and missing string settings filled in from the
// environment. stringKeys are the provider's canonical string-typed setting
// keys (the only ones eligible for environment lookup).
func (e Endpoint) ResolveConfig(name string, stringKeys []string) (map[string]any, error) {
	out := make(map[string]any, len(e.Config))
	have := map[string]bool{}
	for k, v := range e.Config {
		have[normalize(k)] = true
		if path, ok := isFileRef(v); ok {
			s, err := readSecretFile(path)
			if err != nil {
				return nil, fmt.Errorf("endpoint %q: %q: %w", name, k, err)
			}
			v = s
		}
		out[k] = v
	}
	for _, k := range stringKeys {
		if have[normalize(k)] {
			continue
		}
		env := EnvName(name, k)
		val, hasVal := os.LookupEnv(env)
		path, hasFile := os.LookupEnv(env + "_FILE")
		switch {
		case hasVal && hasFile:
			return nil, fmt.Errorf("endpoint %q: both %s and %s_FILE are set", name, env, env)
		case hasVal:
			out[k] = val
		case hasFile:
			s, err := readSecretFile(path)
			if err != nil {
				return nil, fmt.Errorf("endpoint %q: %s_FILE: %w", name, env, err)
			}
			out[k] = s
		}
	}
	return out, nil
}

func readSecretFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}
