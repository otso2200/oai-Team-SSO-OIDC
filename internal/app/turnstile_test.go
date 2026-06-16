package app

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripClient func(req *http.Request) (*http.Response, error)

func (c roundTripClient) Do(req *http.Request) (*http.Response, error) {
	return c(req)
}

func TestCloudflareTurnstileVerifierAcceptsSuccessfulResponse(t *testing.T) {
	var posted url.Values
	verifier := &CloudflareTurnstileVerifier{
		SecretKey: "secret-key",
		Endpoint:  "https://turnstile.example.test/siteverify",
		Client: roundTripClient(func(req *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			posted, err = url.ParseQuery(string(body))
			if err != nil {
				t.Fatalf("parse body: %v", err)
			}
			return jsonResponse(http.StatusOK, `{"success":true}`), nil
		}),
	}

	if err := verifier.Verify(context.Background(), " token ", "203.0.113.10"); err != nil {
		t.Fatalf("expected token to verify: %v", err)
	}
	if posted.Get("secret") != "secret-key" || posted.Get("response") != "token" {
		t.Fatalf("unexpected form: %s", posted.Encode())
	}
	if posted.Get("remoteip") != "203.0.113.10" {
		t.Fatalf("unexpected remoteip: %q", posted.Get("remoteip"))
	}
}

func TestCloudflareTurnstileVerifierRejectsFailedResponse(t *testing.T) {
	verifier := &CloudflareTurnstileVerifier{
		SecretKey: "secret-key",
		Endpoint:  "https://turnstile.example.test/siteverify",
		Client: roundTripClient(func(_ *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `{"success":false,"error-codes":["invalid-input-response"]}`), nil
		}),
	}

	err := verifier.Verify(context.Background(), "bad-token", "")
	if err == nil {
		t.Fatal("expected failed verification error")
	}
	if !strings.Contains(err.Error(), "invalid-input-response") {
		t.Fatalf("expected error code in error, got %q", err.Error())
	}
}

func TestCloudflareTurnstileVerifierSkipsWhenDisabled(t *testing.T) {
	verifier := &CloudflareTurnstileVerifier{}

	if err := verifier.Verify(context.Background(), "", ""); err != nil {
		t.Fatalf("expected disabled verifier to skip: %v", err)
	}
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": {"application/json"}},
	}
}
