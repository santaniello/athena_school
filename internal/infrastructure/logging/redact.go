package logging

import (
	"log/slog"
	"regexp"
	"strings"
)

const redacted = "[REDACTED]"

var sensitiveKeys = map[string]bool{
	"api_key": true, "apikey": true, "authorization": true, "token": true,
	"password": true, "secret": true, "credential": true,
	// raw content: modules log sizes or identifiers instead
	"prompt": true, "response": true, "content": true, "note": true,
}

var credentialPatterns = []*regexp.Regexp{
	regexp.MustCompile(`sk-or-[A-Za-z0-9_\-]+`),
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/\-]+=*`),
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	if sensitiveKeys[k] {
		return true
	}
	for s := range sensitiveKeys {
		if strings.HasSuffix(k, "_"+s) || strings.HasSuffix(k, "-"+s) {
			return true
		}
	}
	return false
}

func maskCredentials(s string) string {
	for _, p := range credentialPatterns {
		s = p.ReplaceAllString(s, redacted)
	}
	return s
}

// replaceAttr is the slog ReplaceAttr hook applying the defensive redaction.
func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
		return a
	}
	if isSensitiveKey(a.Key) {
		return slog.String(a.Key, redacted)
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, maskCredentials(v.String()))
	case slog.KindAny:
		if err, ok := v.Any().(error); ok && err != nil {
			return slog.String(a.Key, maskCredentials(err.Error()))
		}
	default:
	}
	return a
}
