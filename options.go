package branta

import "time"

// defaultTimeout is the wall-clock limit for each HTTP call when Timeout is not set.
const defaultTimeout = 30 * time.Second

// BrantaApiOptions is the service configuration, overridable per call.
// A nil per-call pointer leaves the service defaults in place.
// Environment zero means "unset" and does not override.
type BrantaApiOptions struct {
	Environment BrantaEnvironment
	APIKey      string
	// HMACSecret is the Secret from the Secrets tab in Guardrail. It signs POST /v2/payments
	// with X-HMAC-Signature and X-HMAC-Timestamp. Needed when your platform has Require HMAC on.
	// Server-side only. See https://developer.branta.pro/setup/receive/hmac-signing
	HMACSecret string
	// Timeout is the wall-clock limit for each HTTP call (Verify, AddPayment, IsAPIKeyValid).
	// Zero or negative means 30 seconds. A lookup that times out is VerifyIncomplete. A post that
	// times out returns an error. It applies to the service, not per call: set it in the options
	// you pass to NewBrantaService. For a limit on one call, pass a context with a deadline.
	Timeout time.Duration
}

// NewBrantaApiOptions returns options for environment with no API key or HMAC secret.
func NewBrantaApiOptions(environment BrantaEnvironment) BrantaApiOptions {
	return BrantaApiOptions{Environment: environment}
}

// GetBaseURL resolves the effective base URL.
func (o BrantaApiOptions) GetBaseURL(overrides *BrantaApiOptions) string {
	if overrides != nil && overrides.Environment != envUnset {
		return overrides.Environment.URL()
	}
	return o.Environment.URL()
}

// GetAPIKey resolves the effective API key. An override wins when non-empty.
func (o BrantaApiOptions) GetAPIKey(overrides *BrantaApiOptions) string {
	if overrides != nil && overrides.APIKey != "" {
		return overrides.APIKey
	}
	return o.APIKey
}

// GetHMACSecret resolves the effective HMAC secret. An override wins when non-empty.
func (o BrantaApiOptions) GetHMACSecret(overrides *BrantaApiOptions) string {
	if overrides != nil && overrides.HMACSecret != "" {
		return overrides.HMACSecret
	}
	return o.HMACSecret
}

func (o BrantaApiOptions) timeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}
	return defaultTimeout
}

// effectiveEnvironment is the environment a call goes to. Unset means staging,
// the same as URL().
func (o BrantaApiOptions) effectiveEnvironment(overrides *BrantaApiOptions) BrantaEnvironment {
	environment := o.Environment
	if overrides != nil && overrides.Environment != envUnset {
		environment = overrides.Environment
	}
	if environment == envUnset {
		return Staging
	}
	return environment
}
