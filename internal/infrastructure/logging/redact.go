package logging

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	// Google access tokens, refresh tokens and client secrets
	regexp.MustCompile(`ya29\.[A-Za-z0-9._\-]+`),
	regexp.MustCompile(`\b1//[A-Za-z0-9_\-]+`),
	regexp.MustCompile(`GOCSPX-[A-Za-z0-9_\-]+`),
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
	// slog does not call ReplaceAttr for group attributes, only for their leaves, so a
	// sensitive ancestor group must mask every descendant.
	for _, g := range groups {
		if isSensitiveKey(g) {
			return slog.String(a.Key, redacted)
		}
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, maskCredentials(v.String()))
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			// fmt recovers from nil-pointer receivers, so a typed nil error cannot panic here.
			return slog.String(a.Key, maskCredentials(fmt.Sprint(err)))
		}
		return slog.Any(a.Key, sanitizeComposite(v.Any()))
	default:
	}
	return a
}

// sanitizeComposite redacts sensitive keys and credential patterns inside maps, structs and
// slices, which the JSON handler serializes without calling ReplaceAttr on their fields.
func sanitizeComposite(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return maskCredentials(fmt.Sprintf("%+v", v))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var tree any
	if err := dec.Decode(&tree); err != nil {
		return maskCredentials(string(raw))
	}
	return walk(tree)
}

func walk(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSensitiveKey(k) {
				t[k] = redacted
			} else {
				t[k] = walk(val)
			}
		}
		return t
	case []any:
		for i, val := range t {
			t[i] = walk(val)
		}
		return t
	case string:
		return maskCredentials(t)
	default:
		return v
	}
}
