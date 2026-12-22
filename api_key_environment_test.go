package branta

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

var (
	liveKey    = "branta_live_" + strings.Repeat("a", 64)
	stagingKey = "branta_staging_" + strings.Repeat("a", 64)
	devKey     = "branta_dev_" + strings.Repeat("a", 64)
	legacyKey  = strings.Repeat("a", 64)
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// recordingClient is a production client whose HTTP calls go to a recorder, not the network.
func recordingClient(opts BrantaApiOptions, requests *[]*http.Request) *BrantaClient {
	c := NewBrantaClient(opts)
	c.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*requests = append(*requests, r)
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     http.Header{},
			Request:    r,
		}, nil
	})}
	return c
}

func optionsWithKey(environment BrantaEnvironment, key string) BrantaApiOptions {
	opts := NewBrantaApiOptions(environment)
	opts.APIKey = key
	return opts
}

func TestAPIKeyEnvironment(t *testing.T) {
	cases := []struct {
		key  string
		want BrantaEnvironment
		ok   bool
	}{
		{liveKey, Production, true},
		{stagingKey, Staging, true},
		{devKey, Localhost, true},
		{legacyKey, envUnset, false},
		{"", envUnset, false},
		{"BRANTA_LIVE_" + strings.Repeat("a", 64), envUnset, false},
		{"branta_live" + strings.Repeat("a", 64), envUnset, false},
		{"x" + liveKey, envUnset, false},
	}
	for _, tc := range cases {
		got, ok := apiKeyEnvironment(tc.key)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%q: got %v %v, want %v %v", tc.key, got, ok, tc.want, tc.ok)
		}
	}
}

func TestEnvironmentLabel(t *testing.T) {
	if Production.label() != "Production" || Staging.label() != "Staging" || Localhost.label() != "Localhost" {
		t.Fatal("labels")
	}
	if envUnset.label() != "Staging" {
		t.Fatal("unset is staging, the same as URL()")
	}
}

func TestEffectiveEnvironment(t *testing.T) {
	opts := NewBrantaApiOptions(Production)
	if opts.effectiveEnvironment(nil) != Production {
		t.Fatal("default")
	}
	if opts.effectiveEnvironment(&BrantaApiOptions{Environment: Staging}) != Staging {
		t.Fatal("override")
	}
	if opts.effectiveEnvironment(&BrantaApiOptions{}) != Production {
		t.Fatal("unset override does not override")
	}
	if (BrantaApiOptions{}).effectiveEnvironment(nil) != Staging {
		t.Fatal("unset is staging")
	}
}

func TestAPIKeyWrongEnvironmentError(t *testing.T) {
	var err error = &APIKeyWrongEnvironmentError{KeyEnvironment: Staging, Environment: Production}
	want := "This API key was issued for Staging but the SDK is set to Production. Use a Production key, or change the environment."
	if err.Error() != want {
		t.Fatalf("%q", err.Error())
	}
	if !errors.Is(err, ErrAPIKeyWrongEnvironment) {
		t.Fatal("errors.Is")
	}
	if errors.Is(err, ErrUnauthorized) {
		t.Fatal("must not match other sentinels")
	}
	var wrong *APIKeyWrongEnvironmentError
	if !errors.As(err, &wrong) || wrong.Reason() != "api_key_wrong_environment" || wrong.Reason() != ReasonAPIKeyWrongEnvironment {
		t.Fatalf("%+v", wrong)
	}
}

func TestPostPaymentChecksKeyEnvironment(t *testing.T) {
	cases := []struct {
		name        string
		environment BrantaEnvironment
		key         string
		wantErr     bool
	}{
		{"live key on production", Production, liveKey, false},
		{"staging key on staging", Staging, stagingKey, false},
		{"dev key on localhost", Localhost, devKey, false},
		{"staging key on production", Production, stagingKey, true},
		{"live key on staging", Staging, liveKey, true},
		{"live key on localhost", Localhost, liveKey, true},
		{"dev key on production", Production, devKey, true},
		{"live key with environment unset (staging)", envUnset, liveKey, true},
		{"legacy key on production", Production, legacyKey, false},
		{"legacy key on staging", Staging, legacyKey, false},
		{"legacy key on localhost", Localhost, legacyKey, false},
	}
	for _, tc := range cases {
		var requests []*http.Request
		c := recordingClient(optionsWithKey(tc.environment, tc.key), &requests)
		_, err := c.PostPayment(context.Background(), Payment{}, nil)
		if tc.wantErr {
			var wrong *APIKeyWrongEnvironmentError
			if !errors.As(err, &wrong) {
				t.Errorf("%s: got %v", tc.name, err)
			}
			if len(requests) != 0 {
				t.Errorf("%s: sent %d requests", tc.name, len(requests))
			}
			if err != nil && strings.Contains(err.Error(), strings.Repeat("a", 64)) {
				t.Errorf("%s: the message contains the key", tc.name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if len(requests) != 1 || requests[0].Header.Get("Authorization") != "Bearer "+tc.key {
			t.Errorf("%s: requests %v", tc.name, requests)
		}
	}
}

func TestPostPaymentChecksPerCallOverrides(t *testing.T) {
	var requests []*http.Request
	c := recordingClient(optionsWithKey(Production, liveKey), &requests)

	_, err := c.PostPayment(context.Background(), Payment{}, &BrantaApiOptions{Environment: Staging})
	var wrong *APIKeyWrongEnvironmentError
	if !errors.As(err, &wrong) || wrong.KeyEnvironment != Production || wrong.Environment != Staging {
		t.Fatalf("environment override: %v", err)
	}

	_, err = c.PostPayment(context.Background(), Payment{}, &BrantaApiOptions{APIKey: stagingKey})
	if !errors.As(err, &wrong) || wrong.KeyEnvironment != Staging || wrong.Environment != Production {
		t.Fatalf("key override: %v", err)
	}
	if len(requests) != 0 {
		t.Fatalf("sent %d requests", len(requests))
	}

	// Both overridden to a matching pair works.
	if _, err = c.PostPayment(context.Background(), Payment{}, &BrantaApiOptions{Environment: Staging, APIKey: stagingKey}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("sent %d requests", len(requests))
	}
}

func TestPostPaymentWithoutAKeyIsStillUnauthorized(t *testing.T) {
	var requests []*http.Request
	c := recordingClient(NewBrantaApiOptions(Production), &requests)
	_, err := c.PostPayment(context.Background(), Payment{}, nil)
	if !errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrAPIKeyWrongEnvironment) {
		t.Fatalf("%v", err)
	}
}

func TestIsAPIKeyValidChecksKeyEnvironment(t *testing.T) {
	var requests []*http.Request
	c := recordingClient(optionsWithKey(Production, stagingKey), &requests)
	valid, err := c.IsAPIKeyValid(context.Background(), nil)
	if valid || err != nil || len(requests) != 0 {
		t.Fatalf("valid=%v err=%v requests=%d", valid, err, len(requests))
	}

	c = recordingClient(optionsWithKey(Production, liveKey), &requests)
	valid, err = c.IsAPIKeyValid(context.Background(), nil)
	if !valid || err != nil || len(requests) != 1 || requests[0].URL.Host != "api.branta.pro" {
		t.Fatalf("valid=%v err=%v requests=%v", valid, err, requests)
	}

	valid, err = c.IsAPIKeyValid(context.Background(), &BrantaApiOptions{Environment: Staging})
	if valid || err != nil || len(requests) != 1 {
		t.Fatalf("override: valid=%v err=%v requests=%d", valid, err, len(requests))
	}

	c = recordingClient(optionsWithKey(Production, legacyKey), &requests)
	valid, err = c.IsAPIKeyValid(context.Background(), nil)
	if !valid || err != nil {
		t.Fatalf("legacy: valid=%v err=%v", valid, err)
	}

	c = recordingClient(NewBrantaApiOptions(Production), &requests)
	if _, err = c.IsAPIKeyValid(context.Background(), nil); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("no key: %v", err)
	}
}

func TestGetPaymentsUsesNoKey(t *testing.T) {
	var requests []*http.Request
	c := recordingClient(optionsWithKey(Production, stagingKey), &requests)
	if _, err := c.GetPayments(context.Background(), "value", nil); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Header.Get("Authorization") != "" {
		t.Fatalf("%v", requests)
	}
}

func TestAddPaymentReturnsWrongEnvironmentError(t *testing.T) {
	var requests []*http.Request
	client := recordingClient(optionsWithKey(Production, stagingKey), &requests)
	service := NewBrantaServiceWithDeps(NewBrantaApiOptions(Production), client, &mockAES{}, &mockSecrets{values: []string{"s"}})
	payment := NewPaymentBuilder().AddDestination(addr, BitcoinAddress).Build()
	_, err := service.AddPayment(context.Background(), payment, nil)
	if !errors.Is(err, ErrAPIKeyWrongEnvironment) || len(requests) != 0 {
		t.Fatalf("%v, %d requests", err, len(requests))
	}
	if payment.Destinations[0].Value != addr {
		t.Fatal("the caller's payment must be unchanged")
	}
}

func TestEnvironmentHosts(t *testing.T) {
	if Production.URL() != "https://api.branta.pro" || Staging.URL() != "https://api.staging.branta.pro" {
		t.Fatal("hosts")
	}
}

func TestTimeoutOption(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		want    time.Duration
	}{
		{"unset", 0, 30 * time.Second},
		{"negative is the default", -time.Second, 30 * time.Second},
		{"set", 5 * time.Second, 5 * time.Second},
	} {
		opts := NewBrantaApiOptions(Localhost)
		opts.Timeout = tc.timeout
		if got := NewBrantaClient(opts).http.Timeout; got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTimeoutMakesALookupIncompleteAndAPostFail(t *testing.T) {
	opts := optionsWithKey(Localhost, devKey)
	opts.Timeout = time.Millisecond
	c := NewBrantaClient(opts)
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(2 * time.Second):
			return nil, errors.New("not reached")
		}
	})
	if _, err := c.GetPayments(context.Background(), "value", nil); !errors.Is(err, errIncomplete) {
		t.Fatalf("lookup: %v", err)
	}
	if _, err := c.PostPayment(context.Background(), Payment{}, nil); err == nil {
		t.Fatal("a post that times out must return an error")
	}
}
