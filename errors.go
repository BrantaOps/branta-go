package branta

import "fmt"

// Sentinel errors returned by fallible SDK operations.
//
// A tampered destination and an unfinished lookup are VerifyTampered and
// VerifyIncomplete, not errors. A logo URL on the wrong origin still returns
// LogoURLDomainMismatchError.
var (
	ErrUnauthorized = fmt.Errorf("Unauthorized")

	ErrNoPaymentReturned = fmt.Errorf("No payment returned from server")

	ErrEncryptedDataTooShort = fmt.Errorf("invalid encrypted data: too short")

	// ErrAPIKeyWrongEnvironment matches an APIKeyWrongEnvironmentError with errors.Is.
	ErrAPIKeyWrongEnvironment = fmt.Errorf("api key issued for another environment")

	errTampered = fmt.Errorf("tampered")

	errIncomplete = fmt.Errorf("incomplete")
)

// RequestFailedError is returned when a POST receives a non-2xx status.
type RequestFailedError struct {
	Status int
}

func (e *RequestFailedError) Error() string {
	return fmt.Sprintf("request failed with status %d", e.Status)
}

// UnsupportedDestinationTypeError is returned when AddPayment is asked to
// encrypt a value that is not a supported DestinationType (bitcoin, bolt11,
// Ark, silent payment, Spark invoice, or a stablecoin rail).
type UnsupportedDestinationTypeError struct {
	Type DestinationType
}

func (e *UnsupportedDestinationTypeError) Error() string {
	if e.Type == "" {
		return "destination type '' cannot be encrypted"
	}
	return fmt.Sprintf("destination type '%s' cannot be encrypted", e.Type)
}

// LogoURLDomainMismatchError is returned when a GET response contains a logo
// URL whose origin does not match the configured base URL.
type LogoURLDomainMismatchError struct {
	Field string
}

func (e *LogoURLDomainMismatchError) Error() string {
	return fmt.Sprintf("%s domain does not match the configured base_url domain", e.Field)
}

// EncryptionError wraps a failed encrypt operation.
type EncryptionError struct {
	Err error
}

func (e *EncryptionError) Error() string {
	if e.Err == nil {
		return "encryption failed"
	}
	return "encryption failed: " + e.Err.Error()
}

func (e *EncryptionError) Unwrap() error { return e.Err }

// DecryptionError wraps a failed decrypt operation.
type DecryptionError struct {
	Err error
}

func (e *DecryptionError) Error() string {
	if e.Err == nil {
		return "decryption failed"
	}
	return "decryption failed: " + e.Err.Error()
}

func (e *DecryptionError) Unwrap() error { return e.Err }

// ReasonAPIKeyWrongEnvironment is the stable name of APIKeyWrongEnvironmentError,
// the same in every Branta SDK.
const ReasonAPIKeyWrongEnvironment = "api_key_wrong_environment"

// APIKeyWrongEnvironmentError is returned by AddPayment when the API key was
// issued for a different environment than the one the SDK is set to. Nothing
// was sent. IsAPIKeyValid reports false in this case instead of returning it.
// Keys with no recognized prefix, which are all keys issued before prefixes
// existed, are not checked.
type APIKeyWrongEnvironmentError struct {
	// KeyEnvironment is the environment the key was issued for.
	KeyEnvironment BrantaEnvironment
	// Environment is the environment the SDK is set to.
	Environment BrantaEnvironment
}

func (e *APIKeyWrongEnvironmentError) Error() string {
	return fmt.Sprintf("This API key was issued for %s but the SDK is set to %s. Use a %s key, or change the environment.",
		e.KeyEnvironment.label(), e.Environment.label(), e.Environment.label())
}

// Reason returns ReasonAPIKeyWrongEnvironment.
func (e *APIKeyWrongEnvironmentError) Reason() string { return ReasonAPIKeyWrongEnvironment }

// Is makes errors.Is(err, ErrAPIKeyWrongEnvironment) true.
func (e *APIKeyWrongEnvironmentError) Is(target error) bool {
	return target == ErrAPIKeyWrongEnvironment
}
