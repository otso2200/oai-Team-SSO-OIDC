package middleware

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggingUsesPathWithoutSecrets(t *testing.T) {
	var buffer bytes.Buffer
	logger := log.New(&buffer, "", 0)
	handler := Logging(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}), logger)
	request := httptest.NewRequest(http.MethodPost, "/login?client_secret=secret&code=abc&access_token=tok", nil)
	request.RemoteAddr = "127.0.0.1:1"

	handler.ServeHTTP(httptest.NewRecorder(), request)

	line := buffer.String()
	for _, want := range []string{"method=POST", "path=/login", "status=400", "remote=127.0.0.1:1"} {
		if !strings.Contains(line, want) {
			t.Fatalf("expected %q in log line %q", want, line)
		}
	}
	for _, forbidden := range []string{"secret", "abc", "tok", "client_secret", "access_token"} {
		if strings.Contains(line, forbidden) {
			t.Fatalf("log line leaked %q: %s", forbidden, line)
		}
	}
}
