package config

import (
	"regexp"
	"strings"
)

var redactPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	// tsubasa://SECRET@host:port
	{regexp.MustCompile(`(?i)(tsubasa://)[^@\s"']+(@)`), `${1}[REDACTED]${2}`},
	// generic user:pass@ in URLs
	{regexp.MustCompile(`(?i)(https?://[^:/@\s]+:)[^@\s"']+(@)`), `${1}[REDACTED]${2}`},
	// Bearer tokens
	{regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._\-+/=]{8,}`), `${1}[REDACTED]`},
	// password/token/secret key-value pairs in TOML/YAML/JSON/env/logs
	{regexp.MustCompile(`(?i)((?:TSUBASA_PASSWORD|password|passwd|secret|api[_-]?key|access[_-]?token|auth[_-]?token|session[_-]?token)\s*[:=]\s*["']?)[^"',\s}\]]+`), `${1}[REDACTED]`},
	// via= query param in share links
	{regexp.MustCompile(`(?i)([?&](?:via|token|key|password|secret)=)[^&\s"']+`), `${1}[REDACTED]`},
	// PEM private keys
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`), `[REDACTED_PRIVATE_KEY]`},
	// Cookie header values
	{regexp.MustCompile(`(?i)(linklab_session=)[^;\s]+`), `${1}[REDACTED]`},
}

// RedactString scrubs secrets, credentials, share-link passwords, tokens, and
// private keys from logs, errors, events, and exports.
func RedactString(s string) string {
	if s == "" {
		return s
	}
	out := s
	for _, p := range redactPatterns {
		out = p.re.ReplaceAllString(out, p.repl)
	}
	return out
}

// RedactError returns a redacted error message string.
func RedactError(err error) string {
	if err == nil {
		return ""
	}
	return RedactString(err.Error())
}

// RedactMap deep-scrubs string values and sensitive keys in maps before logging or export.
func RedactMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "password") || strings.Contains(lk, "secret") ||
			strings.Contains(lk, "token") || strings.Contains(lk, "private_key") ||
			lk == "authorization" || lk == "cookie" {
			out[k] = "[REDACTED]"
			continue
		}
		switch tv := v.(type) {
		case string:
			out[k] = RedactString(tv)
		case map[string]any:
			out[k] = RedactMap(tv)
		default:
			out[k] = v
		}
	}
	return out
}
