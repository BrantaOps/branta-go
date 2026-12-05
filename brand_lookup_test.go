package branta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// brandLookupFixture is shared by every Branta SDK. Each case is the raw lookup body for a
// shared-key brand and what the wallet must be able to read after verify. A null expectation
// means the field is absent.
const brandLookupFixture = "testdata/brand-lookups.json"

const fixtureOrigin = "https://staging.guardrail.branta.pro"

type brandExpectedPlatform struct {
	Name         string  `json:"name"`
	LogoURL      *string `json:"logoUrl"`
	LogoLightURL *string `json:"logoLightUrl"`
}

type brandCase struct {
	Name     string          `json:"name"`
	URI      string          `json:"uri"`
	Response json.RawMessage `json:"response"`
	Expected struct {
		Platform             string                 `json:"platform"`
		PlatformLogoURL      *string                `json:"platformLogoUrl"`
		PlatformLogoLightURL *string                `json:"platformLogoLightUrl"`
		ParentPlatform       *brandExpectedPlatform `json:"parentPlatform"`
	} `json:"expected"`
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestVerifyOfASharedKeyBrandLookupExposesTheBrandAndTheParent(t *testing.T) {
	raw, err := os.ReadFile(brandLookupFixture)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []brandCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) != 5 {
		t.Fatalf("expected 5 cases, got %d", len(file.Cases))
	}

	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// The fixture logos are staging urls. Serve them from the test server so the client's
			// same-origin check runs against a real origin.
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(strings.ReplaceAll(string(c.Response), fixtureOrigin, server.URL)))
			}))
			defer server.Close()
			local := func(s string) string { return strings.ReplaceAll(s, fixtureOrigin, server.URL) }

			svc := NewBrantaServiceWithDeps(
				NewBrantaApiOptions(Staging), clientFor(server), AESEncryptionService{}, GuidSecretGenerator{},
			)
			result, err := svc.Verify(context.Background(), c.URI, nil)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != VerifyMatch || len(result.Payments) != 1 {
				t.Fatalf("%+v", result)
			}
			payment := result.Payments[0]
			want := c.Expected

			// The brand arrives as the main card, in the same fields as any platform.
			if payment.Platform != want.Platform ||
				payment.PlatformLogoURL != local(deref(want.PlatformLogoURL)) ||
				payment.PlatformLogoLightURL != local(deref(want.PlatformLogoLightURL)) {
				t.Fatalf("%+v", payment)
			}

			if want.ParentPlatform == nil {
				if payment.ParentPlatform != nil {
					t.Fatalf("parent %+v", payment.ParentPlatform)
				}
			} else {
				got := payment.ParentPlatform
				if got == nil ||
					got.Name != want.ParentPlatform.Name ||
					got.LogoURL != local(deref(want.ParentPlatform.LogoURL)) ||
					got.LogoLightURL != local(deref(want.ParentPlatform.LogoLightURL)) {
					t.Fatalf("parent %+v", got)
				}
			}

			// A lookup carries the brand as the platform, never as a separate brand.
			if payment.Brand != nil || payment.ChildPlatform != nil { //nolint:staticcheck
				t.Fatalf("brand %+v", payment)
			}
			if len(result.MatchedDestinations) != 1 ||
				result.MatchedDestinations[0].Value != "bc1qgw3dzmhnyvcswc9r0v0z0ajtp8ulm4nuyeahwr" {
				t.Fatalf("%+v", result.MatchedDestinations)
			}
		})
	}
}
