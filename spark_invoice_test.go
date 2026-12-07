package branta

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func sparkService() (*BrantaService, *mockClient) {
	stored := map[string]Payment{}
	client := &mockClient{
		getFn: func(lookup string) ([]Payment, error) {
			payment, ok := stored[lookup]
			if !ok {
				return nil, nil
			}
			return []Payment{copyPayment(payment)}, nil
		},
		postFn: func(payment Payment) (*Payment, error) {
			// Round-trip the wire body. IsEncrypted is set only when a GET row has zk true.
			raw, err := json.Marshal(payment)
			if err != nil {
				return nil, err
			}
			var wire Payment
			if err := json.Unmarshal(raw, &wire); err != nil {
				return nil, err
			}
			for _, destination := range wire.Destinations {
				stored[destination.Value] = copyPayment(wire)
			}
			return &wire, nil
		},
	}
	service := NewBrantaServiceWithDeps(
		NewBrantaApiOptions(Localhost),
		client,
		AESEncryptionService{},
		GuidSecretGenerator{},
	)
	return service, client
}

func TestSparkInvoiceDerivedKeyMatchesEverySDK(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	aes := AESEncryptionService{}
	for _, vector := range vectors {
		vector := vector
		t.Run(vector.Name, func(t *testing.T) {
			lowered := strings.ToLower(vector.Invoice)
			if ToNormalizedHash(vector.Invoice) != vector.Secret {
				t.Fatalf("secret %s", ToNormalizedHash(vector.Invoice))
			}
			ciphertext, err := aes.Encrypt(lowered, vector.Secret, true)
			if err != nil {
				t.Fatal(err)
			}
			if ciphertext != vector.LookupValue {
				t.Fatalf("ciphertext %s", ciphertext)
			}
			plain, err := aes.Decrypt(vector.LookupValue, vector.Secret)
			if err != nil || plain != lowered {
				t.Fatalf("plain %q %v", plain, err)
			}
			// The same secret whatever case the invoice was scanned in.
			if ToNormalizedHash(strings.ToUpper(vector.Invoice)) != vector.Secret {
				t.Fatal("uppercase secret")
			}
		})
	}
}

func TestAddPaymentSparkInvoicePostsTheDerivedKeyCiphertext(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	invoice := vectors[0].Invoice
	service, client := sparkService()
	payment := NewPaymentBuilder().AddDestination(invoice, SparkInvoice).SetTTL(3600).Build()

	if _, err := service.AddPayment(context.Background(), payment, nil); err != nil {
		t.Fatal(err)
	}
	if len(client.posted) != 1 {
		t.Fatalf("%d posts", len(client.posted))
	}
	got := client.posted[0].Destinations[0]
	if got.Type != SparkInvoice || got.Value != vectors[0].LookupValue {
		t.Fatalf("%+v", got)
	}
	body, err := json.Marshal(client.posted)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), invoice) || strings.Contains(string(body), invoice[:40]) {
		t.Fatal("plaintext leaked")
	}
	// The caller's Payment is unchanged, so a failed post can be retried.
	if payment.Destinations[0].Value != invoice {
		t.Fatal(payment.Destinations[0].Value)
	}
}

func TestAddPaymentSparkInvoiceWithoutTypeIsDetected(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	service, client := sparkService()
	payment := NewPaymentBuilder().AddDestination(vectors[1].Invoice, "").Build()

	if _, err := service.AddPayment(context.Background(), payment, nil); err != nil {
		t.Fatal(err)
	}
	got := client.posted[0].Destinations[0]
	if got.Type != SparkInvoice || got.Value != vectors[1].LookupValue {
		t.Fatalf("%+v", got)
	}
}

func TestAddPaymentSparkAddressCannotBeEncrypted(t *testing.T) {
	service, client := sparkService()
	address := "spark1pgssyuuuhnrrdjswal5c3s3rafw9w3y5dd4cjy3duxlf7hjzkp0rqx6dj6mrhu"
	payment := NewPaymentBuilder().AddDestination(address, SparkInvoice).Build()

	_, err := service.AddPayment(context.Background(), payment, nil)
	var unsupported *UnsupportedDestinationTypeError
	if !errors.As(err, &unsupported) || unsupported.Error() != "destination type 'spark_invoice' cannot be encrypted" {
		t.Fatal(err)
	}
	if len(client.posted) != 0 {
		t.Fatal("posted")
	}
}

func TestVerifyPostedSparkInvoiceIsAMatch(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	invoice := vectors[0].Invoice
	service, _ := sparkService()
	payment := NewPaymentBuilder().AddDestination(invoice, SparkInvoice).Build()
	if _, err := service.AddPayment(context.Background(), payment, nil); err != nil {
		t.Fatal(err)
	}

	for _, shape := range []struct {
		name  string
		input string
	}{
		{"as scanned", invoice},
		{"uppercase", strings.ToUpper(invoice)},
	} {
		t.Run(shape.name, func(t *testing.T) {
			result, err := service.Verify(context.Background(), shape.input, nil)
			if err != nil || result.Status != VerifyMatch || len(result.MatchedDestinations) != 1 {
				t.Fatalf("%+v %v", result, err)
			}
			if result.MatchedDestinations[0].Type != SparkInvoice || result.MatchedDestinations[0].Value != strings.ToLower(invoice) {
				t.Fatalf("%+v", result.MatchedDestinations[0])
			}
		})
	}
}

func TestVerifyADifferentSparkInvoiceIsUnknown(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	invoice := vectors[0].Invoice
	service, _ := sparkService()
	if _, err := service.AddPayment(context.Background(), NewPaymentBuilder().AddDestination(invoice, SparkInvoice).Build(), nil); err != nil {
		t.Fatal(err)
	}
	// Same length, so the invoice differs only in its last character.
	last := byte('w')
	if invoice[len(invoice)-1] == 'w' {
		last = 'v'
	}
	altered := invoice[:len(invoice)-1] + string(last)
	result, err := service.Verify(context.Background(), altered, nil)
	if err != nil || result.Status != VerifyUnknown {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestVerifySparkAddressIsUnknownWithoutALookup(t *testing.T) {
	service, client := sparkService()
	result, err := service.Verify(context.Background(), "spark1pgssyuuuhnrrdjswal5c3s3rafw9w3y5dd4cjy3duxlf7hjzkp0rqx6dj6mrhu", nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
}

func TestVerifySparkURIIsUnknownWithoutALookup(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	invoice := vectors[0].Invoice
	service, client := sparkService()
	if _, err := service.AddPayment(context.Background(), NewPaymentBuilder().AddDestination(invoice, SparkInvoice).Build(), nil); err != nil {
		t.Fatal(err)
	}
	client.getCalls = nil

	result, err := service.Verify(context.Background(), "spark:"+invoice, nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
}

func TestVerifySparkInvoiceHitWithoutSparkDestinationIsUnknown(t *testing.T) {
	_, vectors := loadSparkInvoices(t)
	invoice := vectors[0].Invoice
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", Bolt11)}}}, nil
	}}
	service := NewBrantaServiceWithDeps(NewBrantaApiOptions(Localhost), client, AESEncryptionService{}, GuidSecretGenerator{})
	result, err := service.Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyUnknown || result.Payments != nil {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestLightningSchemeSparkInvoiceIsLookedUpByFormat(t *testing.T) {
	invoice := sparkSampleInvoice()
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", SparkInvoice)}}}, nil
	}}
	aes := &mockAES{
		encryptFn: func(value, secret string, det bool) (string, error) {
			if value != invoice || secret != ToNormalizedHash(invoice) || !det {
				t.Fatalf("encrypt %q det=%v", value, det)
			}
			return "lookup", nil
		},
		decryptFn: func(value, secret string) (string, error) {
			if value == "cipher" && secret == ToNormalizedHash(invoice) {
				return invoice, nil
			}
			return "", errors.New("miss")
		},
	}
	result, err := svc(client, aes, nil).Verify(context.Background(), "lightning:"+invoice, nil)
	if err != nil || result.Status != VerifyMatch || len(client.getCalls) != 1 || client.getCalls[0] != "lookup" {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
	if len(result.MatchedDestinations) != 1 || result.MatchedDestinations[0].Type != SparkInvoice || result.MatchedDestinations[0].Value != invoice {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestSparkInvoiceInDerivedKeyParamIsLookedUpByFormat(t *testing.T) {
	invoice := sparkSampleInvoice()
	for _, param := range []string{"lightning", "ark", "silent_payment", "sp"} {
		t.Run(param, func(t *testing.T) {
			client := &mockClient{getFn: func(lookup string) ([]Payment, error) {
				if lookup != "cipher-id" {
					t.Fatal(lookup)
				}
				return []Payment{{Destinations: []Destination{
					encDest("cipher-btc", "zk-btc", BitcoinAddress),
					encDest("cipher-spark", "zk-spark", SparkInvoice),
				}}}, nil
			}}
			aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
				if value == "cipher-btc" && secret == "the-secret" {
					return addr, nil
				}
				if value == "cipher-spark" && secret == ToNormalizedHash(invoice) {
					return invoice, nil
				}
				return "", errors.New("miss")
			}}
			qr := "bitcoin:" + addr + "?" + param + "=" + invoice + "&branta_id=cipher-id&branta_secret=the-secret"
			result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
			if err != nil || result.Status != VerifyMatch || len(result.MatchedDestinations) != 2 {
				t.Fatalf("%+v %v", result, err)
			}
			if result.MatchedDestinations[1].Type != SparkInvoice || result.MatchedDestinations[1].Value != invoice {
				t.Fatalf("%+v", result.MatchedDestinations)
			}
		})
	}
}

func TestSparkParamIsNotLookedUp(t *testing.T) {
	invoice := sparkSampleInvoice()
	client := &mockClient{}
	bare, err := svc(client, nil, nil).Verify(context.Background(), "bitcoin:?spark="+invoice, nil)
	if err != nil || bare.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", bare, err, client.getCalls)
	}

	// A spark param next to a payable address is ignored, so the address still matches.
	client = &mockClient{getFn: func(lookup string) ([]Payment, error) {
		if lookup != "cipher-id" {
			t.Fatal(lookup)
		}
		return []Payment{{Destinations: []Destination{encDest("cipher-btc", "zk-btc", BitcoinAddress)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		if value == "cipher-btc" && secret == "the-secret" {
			return addr, nil
		}
		return "", errors.New("miss")
	}}
	qr := "bitcoin:" + addr + "?spark=" + invoice + "&branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyMatch || len(result.MatchedDestinations) != 1 || result.MatchedDestinations[0].Type != BitcoinAddress {
		t.Fatalf("%+v %v", result, err)
	}
}
