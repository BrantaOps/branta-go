package branta

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// sdkVersion is this SDK's released version, sent as `X-Branta-SDK: go/<sdkVersion>`
// on the payment POST. Go has no version file, so it must be updated at release
// time to match the `vX.Y.Z` git tag (without the `v`).
const sdkVersion = "5.0.1"

// sdkHeaderValue is the value of the X-Branta-SDK header.
const sdkHeaderValue = "go/" + sdkVersion

// Client is the raw HTTP layer. Consumers should never call this directly —
// go through BrantaService.
type Client interface {
	GetPayments(ctx context.Context, destinationValue string, options *BrantaApiOptions) ([]Payment, error)
	PostPayment(ctx context.Context, payment Payment, options *BrantaApiOptions) (*Payment, error)
	IsAPIKeyValid(ctx context.Context, options *BrantaApiOptions) (bool, error)
}

// BrantaClient is the production HTTP client.
type BrantaClient struct {
	http                    *http.Client
	defaultOptions          BrantaApiOptions
	baseURLOverride         string // test-only: point at httptest.Server
	integrationMetricsToken string
}

// NewBrantaClient constructs a client with the given default options.
// The HTTP client times out after defaultOptions.Timeout, or 30s when that is
// zero or negative, so hung networks become Incomplete on Verify.
func NewBrantaClient(defaultOptions BrantaApiOptions) *BrantaClient {
	return &BrantaClient{
		http:           &http.Client{Timeout: defaultOptions.timeout()},
		defaultOptions: defaultOptions,
	}
}

// SetIntegrationMetricsToken sets the secret sent on payment lookups.
// Live integration tests set it from BRANTA_INTEGRATION_METRICS_TOKEN so Guardrail
// can leave that traffic out of GET metrics. An empty token sends no header.
func (c *BrantaClient) SetIntegrationMetricsToken(token string) {
	c.integrationMetricsToken = token
}

func (c *BrantaClient) baseURL(options *BrantaApiOptions) string {
	if c.baseURLOverride != "" {
		return strings.TrimRight(c.baseURLOverride, "/")
	}
	return strings.TrimRight(c.defaultOptions.GetBaseURL(options), "/")
}

func (c *BrantaClient) resolveAPIKey(options *BrantaApiOptions) (string, error) {
	key := c.defaultOptions.GetAPIKey(options)
	if key == "" {
		return "", ErrUnauthorized
	}
	return key, nil
}

// checkAPIKeyEnvironment returns an error when apiKey was issued for another
// environment than the one the request goes to. Keys with no recognized prefix
// are not checked. It does nothing when a test points the client at a local server.
func (c *BrantaClient) checkAPIKeyEnvironment(apiKey string, options *BrantaApiOptions) error {
	if c.baseURLOverride != "" {
		return nil
	}
	keyEnvironment, ok := apiKeyEnvironment(apiKey)
	if !ok {
		return nil
	}
	environment := c.defaultOptions.effectiveEnvironment(options)
	if keyEnvironment == environment {
		return nil
	}
	return &APIKeyWrongEnvironmentError{KeyEnvironment: keyEnvironment, Environment: environment}
}

func (c *BrantaClient) hmacHeaders(baseURL, jsonBody string, options *BrantaApiOptions) (signature, timestamp string, ok bool) {
	hmacSecret := c.defaultOptions.GetHMACSecret(options)
	if hmacSecret == "" {
		return "", "", false
	}
	ts := time.Now().Unix()
	message := fmt.Sprintf("POST|%s/v2/payments|%s|%d", strings.TrimRight(baseURL, "/"), jsonBody, ts)
	mac := hmac.New(sha256.New, []byte(hmacSecret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil)), fmt.Sprintf("%d", ts), true
}

func (c *BrantaClient) verifyLogoURLs(baseURL string, payments []Payment) error {
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil
	}
	baseOrigin := originOf(base)

	check := func(logoURL, field string) error {
		if logoURL == "" {
			return nil
		}
		u, err := url.Parse(logoURL)
		if err != nil || originOf(u) != baseOrigin {
			return &LogoURLDomainMismatchError{Field: field}
		}
		return nil
	}

	for i := range payments {
		p := &payments[i]
		if err := check(p.PlatformLogoURL, "platform_logo_url"); err != nil {
			return err
		}
		if err := check(p.PlatformLogoLightURL, "platform_logo_light_url"); err != nil {
			return err
		}
		if p.ParentPlatform != nil {
			if err := check(p.ParentPlatform.LogoURL, "parent_platform.logo_url"); err != nil {
				return err
			}
			if err := check(p.ParentPlatform.LogoLightURL, "parent_platform.logo_light_url"); err != nil {
				return err
			}
		}
		if brand := p.Brand; brand != nil {
			if err := check(brand.LogoURL, "brand.logo_url"); err != nil {
				return err
			}
			if err := check(brand.LogoLightURL, "brand.logo_light_url"); err != nil {
				return err
			}
		}
	}
	return nil
}

func originOf(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// GetPayments looks up payments by destination value.
// A 404 or an empty body is an empty slice. Any other non-2xx status, a
// transport failure, http.Client timeout, caller context deadline, and
// malformed JSON / a bad row shape are errIncomplete. Explicit context
// cancel still returns context.Canceled. A logo on the wrong origin still
// returns LogoURLDomainMismatchError. Non-array 200 bodies decode as an
// empty list (match the other SDKs).
func (c *BrantaClient) GetPayments(ctx context.Context, destinationValue string, options *BrantaApiOptions) ([]Payment, error) {
	baseURL := c.baseURL(options)
	encoded := pathEscape(destinationValue)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/v2/payments/"+encoded, nil)
	if err != nil {
		return nil, errIncomplete
	}
	if c.integrationMetricsToken != "" {
		req.Header.Set("X-Branta-Integration-Token", c.integrationMetricsToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// Cancel stays an error. DeadlineExceeded (and client/transport
		// timeouts) map to Incomplete so Verify surfaces VerifyIncomplete.
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, errIncomplete
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return []Payment{}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errIncomplete
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errIncomplete
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return []Payment{}, nil
	}
	var raw json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		// Malformed JSON — unfinished lookup, not a crash.
		return nil, errIncomplete
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '[' {
		// Match the other SDKs: non-array 200 bodies decode as an empty list.
		return []Payment{}, nil
	}
	var payments []Payment
	if err := json.Unmarshal(raw, &payments); err != nil {
		// Bad row shape — unfinished lookup, not a crash.
		return nil, errIncomplete
	}
	if err := c.verifyLogoURLs(baseURL, payments); err != nil {
		return nil, err
	}
	return payments, nil
}

// PostPayment registers a payment. Unlike GetPayments, failures propagate.
func (c *BrantaClient) PostPayment(ctx context.Context, payment Payment, options *BrantaApiOptions) (*Payment, error) {
	baseURL := c.baseURL(options)
	apiKey, err := c.resolveAPIKey(options)
	if err != nil {
		return nil, err
	}
	if err := c.checkAPIKeyEnvironment(apiKey, options); err != nil {
		return nil, err
	}
	jsonBody, err := json.Marshal(payment)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v2/payments", bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-Branta-SDK", sdkHeaderValue)
	if signature, timestamp, ok := c.hmacHeaders(baseURL, string(jsonBody), options); ok {
		req.Header.Set("X-HMAC-Signature", signature)
		req.Header.Set("X-HMAC-Timestamp", timestamp)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &RequestFailedError{Status: resp.StatusCode}
	}
	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(text) == 0 {
		return nil, nil
	}
	var result Payment
	if err := json.Unmarshal(text, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// IsAPIKeyValid hits the API-key health-check endpoint.
func (c *BrantaClient) IsAPIKeyValid(ctx context.Context, options *BrantaApiOptions) (bool, error) {
	baseURL := c.baseURL(options)
	apiKey, err := c.resolveAPIKey(options)
	if err != nil {
		return false, err
	}
	// A key issued for another environment is not valid here. Skip the request.
	if c.checkAPIKeyEnvironment(apiKey, options) != nil {
		return false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/v2/api-keys/health-check", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300, nil
}

// pathEscape percent-encodes everything except unreserved characters
// (ALPHA / DIGIT / "-" / "." / "_" / "~"), per RFC 3986.
// Crucially this encodes `+`, `/`, and `=`, which routinely appear in base64
// ciphertext lookup values — QueryEscape is the wrong tool here.
func pathEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isUnreserved(c) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '-', '_', '.', '~':
		return true
	}
	return false
}
