package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"openaitemsssooidc/internal/config"
)

const defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

type TurnstileVerifier interface {
	Verify(ctx context.Context, token string, remoteIP string) error
}

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type CloudflareTurnstileVerifier struct {
	SecretKey string
	Endpoint  string
	Client    HTTPClient
}

type turnstileResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

func NewTurnstileVerifier(cfg config.Config) TurnstileVerifier {
	return &CloudflareTurnstileVerifier{
		SecretKey: cfg.TurnstileSecretKey,
		Endpoint:  defaultTurnstileVerifyURL,
		Client:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (v *CloudflareTurnstileVerifier) Verify(ctx context.Context, token string, remoteIP string) error {
	if v.SecretKey == "" {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return errors.New("missing response token")
	}

	request, err := v.newRequest(ctx, token, remoteIP)
	if err != nil {
		return err
	}
	response, err := v.Client.Do(request)
	if err != nil {
		return fmt.Errorf("call siteverify: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("siteverify returned status %d", response.StatusCode)
	}

	var body turnstileResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return fmt.Errorf("decode siteverify response: %w", err)
	}
	if !body.Success {
		return fmt.Errorf("siteverify rejected token: %s", strings.Join(body.ErrorCodes, ","))
	}

	return nil
}

func (v *CloudflareTurnstileVerifier) newRequest(ctx context.Context, token string, remoteIP string) (*http.Request, error) {
	values := url.Values{
		"secret":   {v.SecretKey},
		"response": {strings.TrimSpace(token)},
	}
	if strings.TrimSpace(remoteIP) != "" {
		values.Set("remoteip", strings.TrimSpace(remoteIP))
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint(), strings.NewReader(values.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build siteverify request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return request, nil
}

func (v *CloudflareTurnstileVerifier) endpoint() string {
	if strings.TrimSpace(v.Endpoint) != "" {
		return v.Endpoint
	}
	return defaultTurnstileVerifyURL
}
