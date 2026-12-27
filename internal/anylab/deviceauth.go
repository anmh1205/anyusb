package anylab

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Device flow client (contract section 02) — RFC 8628 with the AnyLab
// endpoint shapes. The HTTP client is injectable so tests stay offline.
type DeviceAuthClient struct {
	HTTP     *http.Client
	BaseURL  string
	ClientID string
}

// DeviceLoginStart is the response of POST /v1/auth/device.
type DeviceLoginStart struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int64  `json:"expires_in"`
	Interval                int64  `json:"interval"`
}

// TokenResponse is the success shape of POST /v1/auth/token.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

// Start begins a device login.
func (c *DeviceAuthClient) Start(ctx context.Context) (*DeviceLoginStart, error) {
	form := url.Values{"client_id": {c.ClientID}}
	body, err := c.postForm(ctx, "/v1/auth/device", form)
	if err != nil {
		return nil, err
	}
	var start DeviceLoginStart
	if err := json.Unmarshal(body, &start); err != nil {
		return nil, err
	}
	return &start, nil
}

// Poll asks the token endpoint once. On protocol errors (authorization_pending,
// slow_down, …) it returns tokenErr set and no error.
func (c *DeviceAuthClient) Poll(ctx context.Context, deviceCode string) (*TokenResponse, string, error) {
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {deviceCode},
		"client_id":   {c.ClientID},
	}
	body, err := c.postForm(ctx, "/v1/auth/token", form)
	if err != nil {
		return nil, "", err
	}
	var mixed struct {
		TokenResponse
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &mixed); err != nil {
		return nil, "", err
	}
	if mixed.Error != "" {
		return nil, mixed.Error, nil
	}
	if mixed.AccessToken == "" || mixed.RefreshToken == "" {
		return nil, "invalid_grant", nil
	}
	tokens := mixed.TokenResponse
	return &tokens, "", nil
}

// AwaitApproval polls on the contract pacing until approval or expiry.
func (c *DeviceAuthClient) AwaitApproval(ctx context.Context, start *DeviceLoginStart) (*TokenResponse, error) {
	interval := time.Duration(start.Interval) * time.Second
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		if time.Now().After(deadline) {
			return nil, errExpiredToken
		}
		tokens, tokenErr, err := c.Poll(ctx, start.DeviceCode)
		if err != nil {
			return nil, err
		}
		switch tokenErr {
		case "":
			return tokens, nil
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
			continue
		default:
			return nil, &TokenError{Code: tokenErr}
		}
	}
}

// TokenError carries an RFC 8628 error code.
type TokenError struct{ Code string }

func (e *TokenError) Error() string { return "device flow: " + e.Code }

type errExpiredTokenString string

func (e errExpiredTokenString) Error() string { return string(e) }

const errExpiredToken = errExpiredTokenString("expired_token")

func (c *DeviceAuthClient) postForm(ctx context.Context, path string, form url.Values) ([]byte, error) {
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.BaseURL, "/")+path,
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, &TokenError{Code: "http_" + http.StatusText(response.StatusCode)}
	}
	return body, nil
}
