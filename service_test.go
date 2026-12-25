package branta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

type mockClient struct {
	getFn    func(destinationValue string) ([]Payment, error)
	postFn   func(payment Payment) (*Payment, error)
	validFn  func() (bool, error)
	getCalls []string
	posted   []Payment
}

func (m *mockClient) GetPayments(_ context.Context, destinationValue string, _ *BrantaApiOptions) ([]Payment, error) {
	m.getCalls = append(m.getCalls, destinationValue)
	if m.getFn == nil {
		return nil, nil
	}
	return m.getFn(destinationValue)
}

func (m *mockClient) PostPayment(_ context.Context, payment Payment, _ *BrantaApiOptions) (*Payment, error) {
	m.posted = append(m.posted, payment)
	if m.postFn == nil {
		p := payment
		return &p, nil
	}
	return m.postFn(payment)
}

func (m *mockClient) IsAPIKeyValid(_ context.Context, _ *BrantaApiOptions) (bool, error) {
	if m.validFn == nil {
		return false, nil
	}
	return m.validFn()
}

type mockAES struct {
	encryptFn func(value, secret string, det bool) (string, error)
	decryptFn func(value, secret string) (string, error)
}

func (m *mockAES) Encrypt(value, secret string, det bool) (string, error) {
	if m.encryptFn == nil {
		return "enc:" + value, nil
	}
	return m.encryptFn(value, secret, det)
}

func (m *mockAES) Decrypt(value, secret string) (string, error) {
	if m.decryptFn == nil {
		return "", errors.New("no decrypt")
	}
	return m.decryptFn(value, secret)
}

type mockSecrets struct {
	values []string
	i      int
	det    bool
}

func (m *mockSecrets) Generate() string {
	if m.i >= len(m.values) {
		return "secret"
	}
	v := m.values[m.i]
	m.i++
	return v
}

func (m *mockSecrets) DeterministicNonce() bool { return m.det }

func svc(client *mockClient, aes *mockAES, secrets *mockSecrets) *BrantaService {
	if client == nil {
		client = &mockClient{}
	}
	if aes == nil {
		aes = &mockAES{}
	}
	if secrets == nil {
		secrets = &mockSecrets{values: []string{"bitcoin-secret"}}
	}
	return NewBrantaServiceWithDeps(NewBrantaApiOptions(Localhost), client, aes, secrets)
}

func encDest(value, id string, destType DestinationType) Destination {
	return Destination{Value: value, IsEncrypted: true, Type: destType, ID: id}
}

const addr = "bc1q6745z6cy3u0k9nprurh3x804c4r7u3u8vxca2n"
const invoice = "lnbc10u1p4w23tzpp5example"

func TestBareAddressIsUnknownWithoutLookup(t *testing.T) {
	client := &mockClient{}
	result, err := svc(client, nil, nil).Verify(context.Background(), "bitcoin:"+addr, nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
	if result.VerifyURL != "" {
		t.Fatal(result.VerifyURL)
	}
}

func TestResultsWithNothingEncryptedHaveNoVerifyURL(t *testing.T) {
	client := &mockClient{}
	for _, input := range []string{
		addr,
		"bitcoin:" + addr,
		"0x1111111111111111111111111111111111111111",
		"not a payment",
		"",
		"bitcoin:" + addr + "?lno=lno1qqexample",
		"bitcoin:?lightning=" + invoice,
		// Not bound, so branta_id is not read and the whole URI is the destination.
		"ethereum:0x1111111111111111111111111111111111111111?branta_id=cipher-id&branta_secret=the-secret",
	} {
		result, err := svc(client, nil, nil).Verify(context.Background(), input, nil)
		if err != nil || result.Status != VerifyUnknown || result.VerifyURL != "" {
			t.Fatalf("%q: %+v %v", input, result, err)
		}
	}
	if len(client.getCalls) != 0 {
		t.Fatal(client.getCalls)
	}
}

func encryptedLink(t *testing.T, value string) string {
	t.Helper()
	lowered := strings.ToLower(value)
	ciphertext, err := Encrypt(lowered, ToNormalizedHash(lowered), true)
	if err != nil {
		t.Fatal(err)
	}
	return "http://localhost:3000/v2/verify/" + pathEscape(ciphertext)
}

func TestIncompleteDerivedKeyLookupLinksTheEncryptedValue(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return nil, errIncomplete
	}}
	service := NewBrantaServiceWithDeps(NewBrantaApiOptions(Localhost), client, AESEncryptionService{}, &mockSecrets{})
	result, err := service.Verify(context.Background(), "lightning:"+strings.ToUpper(invoice), nil)
	if err != nil || result.Status != VerifyIncomplete {
		t.Fatalf("%+v %v", result, err)
	}
	want := encryptedLink(t, invoice)
	if result.VerifyURL != want {
		t.Fatalf("got %s, want %s", result.VerifyURL, want)
	}
	// The link holds the same value the lookup sent.
	if len(client.getCalls) != 1 || !strings.HasSuffix(want, "/"+pathEscape(client.getCalls[0])) {
		t.Fatal(client.getCalls)
	}
}

func TestUnverifiableInstructionWithInvoiceLinksTheEncryptedValue(t *testing.T) {
	client := &mockClient{}
	service := NewBrantaServiceWithDeps(NewBrantaApiOptions(Localhost), client, AESEncryptionService{}, &mockSecrets{})
	result, err := service.Verify(context.Background(), "lightning:"+invoice+"?lno=lno1qqq", nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
	if want := encryptedLink(t, invoice); result.VerifyURL != want {
		t.Fatalf("got %s, want %s", result.VerifyURL, want)
	}
}

func TestEncryptionFailureLeavesVerifyURLEmpty(t *testing.T) {
	client := &mockClient{}
	aes := &mockAES{encryptFn: func(string, string, bool) (string, error) {
		return "", errors.New("encryption is not available")
	}}
	result, err := svc(client, aes, nil).Verify(context.Background(), "lightning:"+invoice+"?lno=lno1qqq", nil)
	if err != nil || result.Status != VerifyUnknown || result.VerifyURL != "" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestEncryptionFailureKeepsTheStatusOfAFailedLookup(t *testing.T) {
	// The lookup encrypts once and then fails. Only the link's encryption fails.
	calls := 0
	aes := &mockAES{encryptFn: func(string, string, bool) (string, error) {
		calls++
		if calls == 1 {
			return "cipher", nil
		}
		return "", errors.New("encryption is not available")
	}}
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return nil, errIncomplete
	}}
	result, err := svc(client, aes, nil).Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyIncomplete || result.VerifyURL != "" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestUnresolvedResultsPreferBrantaID(t *testing.T) {
	for _, input := range []string{
		"bitcoin:" + addr + "?branta_id=cipher-id",
		"bitcoin:?branta_id=cipher-id&branta_secret=the-secret",
		"lightning:" + invoice + "?lno=lno1qqq&branta_id=cipher-id",
	} {
		result, err := svc(nil, nil, nil).Verify(context.Background(), input, nil)
		if err != nil || result.VerifyURL != "http://localhost:3000/v2/verify/cipher-id" {
			t.Fatalf("%q: %+v %v", input, result, err)
		}
	}
}

func TestTestnetAddressIsUnknownWithoutLookup(t *testing.T) {
	client := &mockClient{}
	tb1 := "tb1qshra2mlujc9wfscvn4d8aqpyqgxzl55853xg7s"
	result, err := svc(client, nil, nil).Verify(context.Background(), tb1, nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestBolt11MatchDecryptsToTheScannedInvoice(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", Bolt11)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		if value == "cipher" && secret == ToNormalizedHash(invoice) {
			return invoice, nil
		}
		return "", errors.New("miss")
	}}
	result, err := svc(client, aes, nil).Verify(context.Background(), "lightning:"+invoice, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Payments[0].Destinations[0].Value != invoice {
		t.Fatal(result.Payments[0].Destinations[0].Value)
	}
	if !strings.Contains(result.VerifyURL, "#k-zk-1=") {
		t.Fatal(result.VerifyURL)
	}
	if client.getCalls[0] != "enc:"+strings.ToLower(invoice) {
		t.Fatal(client.getCalls)
	}
}

func TestBolt11DifferentPlaintextIsTampered(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", Bolt11)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		return "lnbc1other", nil
	}}
	result, err := svc(client, aes, nil).Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyTampered || result.Payments != nil {
		t.Fatalf("%+v %v", result, err)
	}
	if result.VerifyURL != "http://localhost:3000/v2/verify/"+pathEscape("enc:"+invoice) {
		t.Fatal(result.VerifyURL)
	}
}

func TestBolt11MatchIsCaseInsensitive(t *testing.T) {
	upper := strings.ToUpper(invoice)
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", Bolt11)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		return invoice, nil
	}}
	result, err := svc(client, aes, nil).Verify(context.Background(), upper, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Payments[0].Destinations[0].Value != invoice {
		t.Fatal(result.Payments[0].Destinations[0].Value)
	}
}

func TestOnChainMatch(t *testing.T) {
	client := &mockClient{getFn: func(lookup string) ([]Payment, error) {
		if lookup != "cipher-id" {
			t.Fatal(lookup)
		}
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", BitcoinAddress)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		return addr, nil
	}}
	qr := "bitcoin:" + addr + "?branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Payments[0].Destinations[0].Value != addr {
		t.Fatal(result.Payments[0].Destinations[0].Value)
	}
	if len(result.MatchedDestinations) != 1 || result.MatchedDestinations[0].Value != addr {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
	if !strings.HasSuffix(result.VerifyURL, "/v2/verify/cipher-id#k-zk-1=the-secret") {
		t.Fatal(result.VerifyURL)
	}
}

func TestCombinedBrantaQrDecryptsAddressAndInvoice(t *testing.T) {
	client := &mockClient{getFn: func(lookup string) ([]Payment, error) {
		if lookup != "cipher-id" {
			t.Fatal(lookup)
		}
		return []Payment{{Destinations: []Destination{
			encDest("cipher-btc", "zk-btc", BitcoinAddress),
			encDest("cipher-bolt11", "zk-bolt11", Bolt11),
		}}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		if value == "cipher-btc" && secret == "the-secret" {
			return addr, nil
		}
		if value == "cipher-bolt11" && secret == ToNormalizedHash(invoice) {
			return invoice, nil
		}
		return "", errors.New("miss")
	}}
	qr := "bitcoin:" + addr + "?lightning=" + invoice + "&branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	dests := result.Payments[0].Destinations
	if dests[0].Value != addr || dests[1].Value != invoice {
		t.Fatalf("%+v", dests)
	}
	if len(result.MatchedDestinations) != 2 ||
		result.MatchedDestinations[0].Type != BitcoinAddress ||
		result.MatchedDestinations[0].Value != addr ||
		result.MatchedDestinations[1].Type != Bolt11 ||
		result.MatchedDestinations[1].Value != invoice {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestCombinedBrantaQrSwappedAddressIsTampered(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{
			encDest("cipher-btc", "zk-btc", BitcoinAddress),
			encDest("cipher-bolt11", "zk-bolt11", Bolt11),
		}}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		if value == "cipher-btc" {
			return "bc1qother", nil
		}
		if value == "cipher-bolt11" {
			return invoice, nil
		}
		return "", errors.New("miss")
	}}
	qr := "bitcoin:" + addr + "?lightning=" + invoice + "&branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyTampered || result.Payments != nil {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestCombinedBrantaQrAttackerLightningIsUnknown(t *testing.T) {
	// Payment only has bitcoin — attacker bolt11 cannot bind (same as the other SDKs).
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{
			encDest("cipher-btc", "zk-btc", BitcoinAddress),
		}}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		if value == "cipher-btc" && secret == "the-secret" {
			return addr, nil
		}
		return "", errors.New("miss")
	}}
	qr := "bitcoin:" + addr + "?lightning=lnbc1attacker&branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyUnknown {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestSwappedAddressIsTampered(t *testing.T) {
	other := "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "zk-1", BitcoinAddress)}}}, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		return addr, nil
	}}
	qr := "bitcoin:" + other + "?branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyTampered || result.Payments != nil {
		t.Fatalf("%+v %v", result, err)
	}
	if strings.Contains(result.VerifyURL, "#") {
		t.Fatal(result.VerifyURL)
	}
}

func TestBrantaParamsWithoutPayableDestinationAreUnknown(t *testing.T) {
	client := &mockClient{}
	qr := "bitcoin:?branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, nil, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
}

func TestUnverifiableInstructionIsUnknownWithoutLookup(t *testing.T) {
	client := &mockClient{}
	qr := "bitcoin:" + addr + "?lno=lno1qqexample"
	result, err := svc(client, nil, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyUnknown || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestServerErrorIsIncomplete(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return nil, errIncomplete
	}}
	result, err := svc(client, nil, nil).Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyIncomplete {
		t.Fatalf("%+v %v", result, err)
	}
	if result.VerifyURL != "http://localhost:3000/v2/verify/"+pathEscape("enc:"+invoice) {
		t.Fatal(result.VerifyURL)
	}
}

func TestLogoMismatchStillErrors(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return nil, &LogoURLDomainMismatchError{Field: "platform_logo_url"}
	}}
	_, err := svc(client, nil, nil).Verify(context.Background(), invoice, nil)
	var mismatch *LogoURLDomainMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatal(err)
	}
}

func TestNotFoundIsUnknown(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{}, nil
	}}
	result, err := svc(client, nil, nil).Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyUnknown || result.Payments != nil {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestAddPaymentLeavesCallerPlaintext(t *testing.T) {
	client := &mockClient{}
	payment := NewPaymentBuilder().
		AddDestination(addr, BitcoinAddress).
		SetDescription("Invoice").
		Build()
	payment.Destinations[0].ID = "zk-1"
	result, err := svc(client, nil, &mockSecrets{values: []string{"dek", "bitcoin-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != addr || payment.Description != "Invoice" || payment.Metadata != "" {
		t.Fatalf("caller changed: %+v", payment)
	}
	posted := client.posted[0]
	if posted.Destinations[0].Value != "enc:"+addr || posted.Description != "" {
		t.Fatalf("posted %+v", posted)
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(posted.Metadata), &meta); err == nil {
		t.Fatal("metadata should be ciphertext, got", posted.Metadata)
	}
	if result.Secret != "bitcoin-secret" {
		t.Fatal(result.Secret)
	}
}

func TestAddPaymentLeavesCallerBrandUnchangedAndCopyCarriesBrand(t *testing.T) {
	client := &mockClient{}
	payment := NewPaymentBuilder().AddDestination(addr, BitcoinAddress).
		SetBrand("Shop", "https://example.com/l.png", "").Build()
	beforeBrand := *payment.Brand
	if _, err := svc(client, nil, nil).AddPayment(context.Background(), payment, nil); err != nil {
		t.Fatal(err)
	}
	if *payment.Brand != beforeBrand {
		t.Fatalf("caller Brand changed: %+v vs %+v", *payment.Brand, beforeBrand)
	}
	if payment.Destinations[0].Value != addr {
		t.Fatalf("caller destination changed: %+v", payment.Destinations[0])
	}
	posted := client.posted[0]
	if posted.Brand == nil || posted.Brand.Name != "Shop" || posted.Brand.LogoURL != "https://example.com/l.png" {
		t.Fatalf("posted brand %+v", posted.Brand)
	}
	if posted.Brand == payment.Brand {
		t.Fatal("posted brand must be a copy")
	}
	obj := wireObject(t, posted)
	if _, ok := obj["child_platform"]; ok || obj["brand"] == nil {
		t.Fatalf("wire %v", obj)
	}
}

func TestAddPaymentRetryEncryptsTheOriginalAddress(t *testing.T) {
	calls := 0
	client := &mockClient{postFn: func(payment Payment) (*Payment, error) {
		calls++
		if calls == 1 {
			return nil, &RequestFailedError{Status: 500}
		}
		return &payment, nil
	}}
	aes := &mockAES{encryptFn: func(value, secret string, det bool) (string, error) {
		return "enc-" + secret + ":" + value, nil
	}}
	payment := Payment{Destinations: []Destination{{Value: addr, Type: BitcoinAddress, ID: "zk-1"}}}
	service := svc(client, aes, &mockSecrets{values: []string{"first", "retry"}})
	if _, err := service.AddPayment(context.Background(), payment, nil); err == nil {
		t.Fatal("expected post failure")
	}
	if payment.Destinations[0].Value != addr {
		t.Fatal(payment.Destinations[0].Value)
	}
	result, err := service.AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Payment.Destinations[0].Value, "retry:"+addr) {
		t.Fatal(result.Payment.Destinations[0].Value)
	}
	if strings.Contains(client.posted[1].Destinations[0].Value, "enc-first") {
		t.Fatal("retried the ciphertext")
	}
}

func TestAddPaymentBolt11UsesDerivedKey(t *testing.T) {
	client := &mockClient{}
	aes := &mockAES{encryptFn: func(value, secret string, det bool) (string, error) {
		if !det || secret != ToNormalizedHash(invoice) || value != invoice {
			t.Fatalf("encrypt %q %q det=%v", value, secret, det)
		}
		return "cipher", nil
	}}
	payment := Payment{Destinations: []Destination{{Value: strings.ToUpper(invoice), Type: Bolt11, ID: "zk-1"}}}
	_, err := svc(client, aes, nil).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != strings.ToUpper(invoice) {
		t.Fatal("caller mutated")
	}
	if client.posted[0].Destinations[0].Value != "cipher" {
		t.Fatal(client.posted[0].Destinations[0].Value)
	}
}

func TestAddPaymentUnsupportedTypeLeavesCallerUnchanged(t *testing.T) {
	payment := Payment{Destinations: []Destination{{Value: "user@example.com", ID: "zk-1"}}}
	_, err := svc(nil, nil, nil).AddPayment(context.Background(), payment, nil)
	var unsupported *UnsupportedDestinationTypeError
	if !errors.As(err, &unsupported) {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != "user@example.com" {
		t.Fatal(payment.Destinations[0].Value)
	}
}

func TestAddPaymentEmptyResponseErrors(t *testing.T) {
	client := &mockClient{postFn: func(Payment) (*Payment, error) { return nil, nil }}
	payment := Payment{Destinations: []Destination{{Value: addr, Type: BitcoinAddress}}}
	_, err := svc(client, nil, nil).AddPayment(context.Background(), payment, nil)
	if !errors.Is(err, ErrNoPaymentReturned) {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != addr {
		t.Fatal("caller mutated")
	}
}

func TestFragmentEncodesReservedCharacters(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: []Destination{encDest("cipher", "a b", Bolt11)}}}, nil
	}}
	aes := &mockAES{
		encryptFn: func(value, secret string, det bool) (string, error) { return "lookup", nil },
		decryptFn: func(string, string) (string, error) { return invoice, nil },
	}
	result, err := svc(client, aes, nil).Verify(context.Background(), invoice, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	if !strings.Contains(result.VerifyURL, "#k-a%20b=") {
		t.Fatal(result.VerifyURL)
	}
}

func TestMetadataDecryptLiftsDescription(t *testing.T) {
	meta := `{"description":"Invoice"}`
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{
			Metadata: "enc-meta",
			Destinations: []Destination{{
				Value: "cipher", IsEncrypted: true, Type: BitcoinAddress, ID: "zk-1", EncryptedDEK: "enc-dek",
			}},
		}}, nil
	}}
	aes := &mockAES{decryptFn: func(value, secret string) (string, error) {
		switch value {
		case "cipher":
			return addr, nil
		case "enc-dek":
			return "dek", nil
		case "enc-meta":
			return meta, nil
		}
		return "", errors.New(value)
	}}
	qr := "bitcoin:" + addr + "?branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyMatch {
		t.Fatalf("%+v %v", result, err)
	}
	if result.Payments[0].Description != "Invoice" || result.Payments[0].Metadata != meta {
		t.Fatalf("%+v", result.Payments[0])
	}
}

func TestConflictingOnChainAddressesAreTamperedBeforeLookup(t *testing.T) {
	client := &mockClient{}
	other := "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa"
	qr := "bitcoin:" + addr + "?bc=" + other + "&branta_id=cipher-id&branta_secret=the-secret"
	result, err := svc(client, nil, nil).Verify(context.Background(), qr, nil)
	if err != nil || result.Status != VerifyTampered || len(client.getCalls) != 0 {
		t.Fatalf("%+v %v calls=%v", result, err, client.getCalls)
	}
}

func TestIsAPIKeyValidPassesThrough(t *testing.T) {
	client := &mockClient{validFn: func() (bool, error) { return true, nil }}
	ok, err := svc(client, nil, nil).IsAPIKeyValid(context.Background(), nil)
	if err != nil || !ok {
		t.Fatal(err)
	}
}

const (
	usdtPolygonAddr  = "0x278297528c32eCa01295B0d2135984d3442ec963"
	usdcPolygonAddr  = "0xAb5801a7D398351b8bE11C439e05C5B3259aeC9B"
	siblingUsdtAddr  = "0x2222222222222222222222222222222222222222"
	swappedEvmAddr   = "0x3333333333333333333333333333333333333333"
	usdtEthereumAddr = "0xBF5550253939187432Ef4dccE8089765d3DCb47f"
	usdcEthereumAddr = "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"
	usdtTronAddr     = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"
	usdtTonAddr      = "EQDtFpEwcFAEcRe5mLVh2N6C0y-_tur3BYOM93pEZPw390by"
	usdcSolanaAddr   = "7EqQdEULxWcraVx3mXKFjc84LhCkMGZCkRuDofycyinf"
)

func railFor(t *testing.T, destType DestinationType) evmTokenRail {
	t.Helper()
	for _, rail := range evmTokenRails {
		if rail.destType == destType {
			return rail
		}
	}
	t.Fatalf("no rail for %s", destType)
	return evmTokenRail{}
}

// transferURI builds an ERC-681 transfer URI for one EVM rail, as a wallet would show it.
func transferURI(t *testing.T, destType DestinationType, address, encrypted, secret string) string {
	t.Helper()
	rail := railFor(t, destType)
	return "ethereum:" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10) +
		"/transfer?address=" + address + "&uint256=1000000&branta_id=" + encrypted + "&branta_secret=" + secret
}

// depositFor returns one mixed-case deposit per rail, so a lowercase scan still
// differs from the stored text.
func depositFor(destType DestinationType) string {
	for i, rail := range evmTokenRails {
		if rail.destType == destType {
			hex := strconv.FormatInt(int64(i+1), 16)
			return "0xAb" + strings.Repeat("1", 38-len(hex)) + hex
		}
	}
	return ""
}

// freshClient returns a client that builds a new payment on every GET, so a
// test can verify twice without sharing mutated destinations.
func freshClient(dests ...Destination) *mockClient {
	return &mockClient{getFn: func(string) ([]Payment, error) {
		return []Payment{{Destinations: append([]Destination(nil), dests...)}}, nil
	}}
}

// decryptTable decrypts a ciphertext to its plaintext when the secret is "the-secret".
func decryptTable(table map[string]string) *mockAES {
	return &mockAES{decryptFn: func(value, secret string) (string, error) {
		plain, ok := table[value]
		if !ok || secret != "the-secret" {
			return "", errors.New("wrong key")
		}
		return plain, nil
	}}
}

func verifyQR(t *testing.T, client *mockClient, aes *mockAES, qr string) VerifyResult {
	t.Helper()
	result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
	if err != nil {
		t.Fatalf("%.60s: %v", qr, err)
	}
	return result
}

func wantStatus(t *testing.T, result VerifyResult, want VerifyStatus, label string) {
	t.Helper()
	if result.Status != want {
		t.Fatalf("%s: want %s got %s (%+v)", label, want, result.Status, result)
	}
}

func matchedTypes(result VerifyResult) []DestinationType {
	var out []DestinationType
	for _, d := range result.MatchedDestinations {
		out = append(out, d.Type)
	}
	return out
}

func wantTypes(t *testing.T, got []DestinationType, want ...DestinationType) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("want %v got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v got %v", want, got)
		}
	}
}

// ---- Polygon

func TestPolygonUsdtMatchIgnoresAmountAndSetsMatchedDestinations(t *testing.T) {
	client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtPolygon))
	aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtPolygon, usdtPolygonAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	if len(client.getCalls) != 1 || client.getCalls[0] != "enc-usdt" {
		t.Fatal(client.getCalls)
	}
	dest := result.Payments[0].Destinations[0]
	if dest.Type != UsdtPolygon || dest.Value != usdtPolygonAddr {
		t.Fatalf("%+v", dest)
	}
	wantTypes(t, matchedTypes(result), UsdtPolygon)
}

func TestAmountIsNotPartOfTheMatch(t *testing.T) {
	for _, amount := range []string{"1", "50000000", "999999999999"} {
		client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtPolygon))
		aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr})
		qr := strings.Replace(transferURI(t, UsdtPolygon, usdtPolygonAddr, "enc-usdt", "the-secret"), "uint256=1000000", "uint256="+amount, 1)
		wantStatus(t, verifyQR(t, client, aes, qr), VerifyMatch, amount)
	}
}

func TestPolygonUsdtCaseInsensitiveAnd0XPrefixMatch(t *testing.T) {
	for _, address := range []string{strings.ToLower(usdtPolygonAddr), "0X" + usdtPolygonAddr[2:]} {
		client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtPolygon))
		aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr})
		wantStatus(t, verifyQR(t, client, aes, transferURI(t, UsdtPolygon, address, "enc-usdt", "the-secret")), VerifyMatch, address)
	}
}

func TestPolygonUsdtSwappedIsTampered(t *testing.T) {
	client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtPolygon))
	aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtPolygon, swappedEvmAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyTampered, "swapped")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestPolygonScanIgnoresSiblingBitcoinRail(t *testing.T) {
	client := freshClient(
		encDest("cipher-btc", "zk-btc", BitcoinAddress),
		encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
	)
	aes := decryptTable(map[string]string{"cipher-btc": addr, "cipher-usdt": usdtPolygonAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtPolygon, usdtPolygonAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[0].Type != BitcoinAddress {
		t.Fatalf("bitcoin should stay encrypted: %+v", dests[0])
	}
	if dests[1].IsEncrypted || dests[1].Value != usdtPolygonAddr {
		t.Fatalf("%+v", dests[1])
	}
}

func TestBitcoinScanIgnoresSiblingUsdtRail(t *testing.T) {
	client := freshClient(
		encDest("cipher-btc", "zk-btc", BitcoinAddress),
		encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
	)
	aes := decryptTable(map[string]string{"cipher-btc": addr, "cipher-usdt": usdtPolygonAddr})
	result := verifyQR(t, client, aes, "bitcoin:"+addr+"?branta_id=cipher-id&branta_secret=the-secret")
	wantStatus(t, result, VerifyMatch, "match")
	dests := result.Payments[0].Destinations
	if dests[0].IsEncrypted || dests[0].Value != addr {
		t.Fatalf("%+v", dests[0])
	}
	if !dests[1].IsEncrypted || dests[1].Type != UsdtPolygon {
		t.Fatalf("usdt should stay encrypted: %+v", dests[1])
	}
}

func TestPolygonSwappedIsStillTamperedWithSiblingBitcoin(t *testing.T) {
	client := freshClient(
		encDest("cipher-btc", "zk-btc", BitcoinAddress),
		encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
	)
	aes := decryptTable(map[string]string{"cipher-btc": addr, "cipher-usdt": usdtPolygonAddr})
	wantStatus(t, verifyQR(t, client, aes, transferURI(t, UsdtPolygon, swappedEvmAddr, "enc-usdt", "the-secret")), VerifyTampered, "swapped")
}

func TestASecondUsdtDestinationWithAnotherAddressStaysEncrypted(t *testing.T) {
	client := freshClient(
		encDest("cipher-sib", "zk-sib", UsdtPolygon),
		encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
	)
	aes := decryptTable(map[string]string{"cipher-sib": siblingUsdtAddr, "cipher-usdt": usdtPolygonAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtPolygon, usdtPolygonAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[0].Value != "cipher-sib" {
		t.Fatalf("%+v", dests[0])
	}
	if dests[1].IsEncrypted || dests[1].Value != usdtPolygonAddr {
		t.Fatalf("%+v", dests[1])
	}
}

func TestSwappedIsTamperedWhenNoDestinationOfTheTypeMatches(t *testing.T) {
	client := freshClient(
		encDest("cipher-sib", "zk-sib", UsdtPolygon),
		encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
	)
	aes := decryptTable(map[string]string{"cipher-sib": siblingUsdtAddr, "cipher-usdt": usdtPolygonAddr})
	wantStatus(t, verifyQR(t, client, aes, transferURI(t, UsdtPolygon, swappedEvmAddr, "enc-usdt", "the-secret")), VerifyTampered, "swapped")
}

func TestPolygonUsdcMatchAndSwapped(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdc": usdcPolygonAddr})
	match := verifyQR(t, freshClient(encDest("cipher-usdc", "zk-usdc", UsdcPolygon)), aes,
		transferURI(t, UsdcPolygon, usdcPolygonAddr, "enc-usdc", "the-secret"))
	wantStatus(t, match, VerifyMatch, "match")
	wantTypes(t, matchedTypes(match), UsdcPolygon)
	swapped := verifyQR(t, freshClient(encDest("cipher-usdc", "zk-usdc", UsdcPolygon)), aes,
		transferURI(t, UsdcPolygon, swappedEvmAddr, "enc-usdc", "the-secret"))
	wantStatus(t, swapped, VerifyTampered, "swapped")
}

func TestAScanBindsTheScannedTokenAndLeavesTheOtherEncrypted(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr, "cipher-usdc": usdcPolygonAddr})
	cases := []struct {
		scan       DestinationType
		address    string
		boundIndex int
	}{
		{UsdtPolygon, usdtPolygonAddr, 0},
		{UsdcPolygon, usdcPolygonAddr, 1},
	}
	for _, tc := range cases {
		client := freshClient(
			encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
			encDest("cipher-usdc", "zk-usdc", UsdcPolygon),
		)
		result := verifyQR(t, client, aes, transferURI(t, tc.scan, tc.address, "enc-scan", "the-secret"))
		wantStatus(t, result, VerifyMatch, string(tc.scan))
		for i, d := range result.Payments[0].Destinations {
			if d.IsEncrypted == (i == tc.boundIndex) {
				t.Fatalf("%s #%d: %+v", tc.scan, i, d)
			}
		}
	}
}

func TestPolygonWrongSecretIsUnknown(t *testing.T) {
	client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtPolygon))
	aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr})
	wantStatus(t, verifyQR(t, client, aes, transferURI(t, UsdtPolygon, usdtPolygonAddr, "enc-usdt", "wrong-secret")), VerifyUnknown, "wrong secret")
}

func TestTheSameAddressUnderTwoTokensBindsOnlyTheScannedToken(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdt": usdtPolygonAddr, "cipher-usdc": usdtPolygonAddr})
	for _, scan := range []DestinationType{UsdtPolygon, UsdcPolygon} {
		client := freshClient(
			encDest("cipher-usdt", "zk-usdt", UsdtPolygon),
			encDest("cipher-usdc", "zk-usdc", UsdcPolygon),
		)
		result := verifyQR(t, client, aes, transferURI(t, scan, usdtPolygonAddr, "enc-both", "the-secret"))
		wantStatus(t, result, VerifyMatch, string(scan))
		wantTypes(t, matchedTypes(result), scan)
	}
}

func TestAddPaymentEncryptsUsdtPolygon(t *testing.T) {
	client := &mockClient{}
	payment := Payment{Destinations: []Destination{{Value: usdtPolygonAddr, Type: UsdtPolygon, ID: "zk-1"}}}
	added, err := svc(client, nil, &mockSecrets{values: []string{"polygon-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != usdtPolygonAddr {
		t.Fatal("caller mutated")
	}
	if client.posted[0].Destinations[0].Value == usdtPolygonAddr || client.posted[0].Destinations[0].Type != UsdtPolygon {
		t.Fatalf("%+v", client.posted[0].Destinations[0])
	}
	if added.Secret != "polygon-secret" {
		t.Fatal(added.Secret)
	}
}

func TestAddPaymentEncryptsUsdcPolygon(t *testing.T) {
	client := &mockClient{}
	payment := Payment{Destinations: []Destination{{Value: usdcPolygonAddr, Type: UsdcPolygon, ID: "zk-1"}}}
	_, err := svc(client, nil, &mockSecrets{values: []string{"polygon-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if client.posted[0].Destinations[0].Type != UsdcPolygon {
		t.Fatalf("%+v", client.posted[0].Destinations[0])
	}
}

func TestAddPaymentBareOxWithoutTypeUnsupported(t *testing.T) {
	client := &mockClient{}
	payment := Payment{Destinations: []Destination{{Value: usdtPolygonAddr}}}
	_, err := svc(client, nil, nil).AddPayment(context.Background(), payment, nil)
	var unsupported *UnsupportedDestinationTypeError
	if !errors.As(err, &unsupported) {
		t.Fatal(err)
	}
}

// ---- Every EVM rail

func TestEveryEVMRailMatchesAndReturnsTheScannedType(t *testing.T) {
	for _, rail := range evmTokenRails {
		destType := rail.destType
		address := depositFor(destType)
		aes := decryptTable(map[string]string{"cipher": address})

		client := freshClient(encDest("cipher", "zk", destType))
		result := verifyQR(t, client, aes, transferURI(t, destType, address, "enc-"+string(destType), "the-secret"))
		wantStatus(t, result, VerifyMatch, string(destType))
		if len(client.getCalls) != 1 || client.getCalls[0] != "enc-"+string(destType) {
			t.Fatalf("%s: %v", destType, client.getCalls)
		}
		wantTypes(t, matchedTypes(result), destType)
		if result.MatchedDestinations[0].Value != address {
			t.Fatalf("%s: %+v", destType, result.MatchedDestinations)
		}

		lower := verifyQR(t, freshClient(encDest("cipher", "zk", destType)), aes,
			transferURI(t, destType, strings.ToLower(address), "enc", "the-secret"))
		wantStatus(t, lower, VerifyMatch, string(destType)+" lowercase")

		tampered := verifyQR(t, freshClient(encDest("cipher", "zk", destType)), aes,
			transferURI(t, destType, swappedEvmAddr, "enc", "the-secret"))
		wantStatus(t, tampered, VerifyTampered, string(destType)+" swapped")
		if len(tampered.MatchedDestinations) != 0 {
			t.Fatalf("%s: %+v", destType, tampered.MatchedDestinations)
		}
	}
}

func TestEveryEVMRailOnTheWrongChainOrWithoutBrantaParamsIsUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	for _, rail := range evmTokenRails {
		address := depositFor(rail.destType)
		wrongChain := verifyQR(t, client, nil,
			"ethereum:"+rail.contract+"@999999/transfer?address="+address+"&branta_id=enc&branta_secret=the-secret")
		wantStatus(t, wrongChain, VerifyUnknown, string(rail.destType)+" wrong chain")
		noParams := verifyQR(t, client, nil,
			"ethereum:"+rail.contract+"@"+strconv.FormatInt(rail.chainID, 10)+"/transfer?address="+address+"&uint256=1000000")
		wantStatus(t, noParams, VerifyUnknown, string(rail.destType)+" no params")
	}
}

func TestAnEthereumScanIgnoresASiblingBitcoinRail(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-btc": addr, "cipher-usdt": usdtEthereumAddr})
	dests := []Destination{
		encDest("cipher-btc", "zk-btc", BitcoinAddress),
		encDest("cipher-usdt", "zk-usdt", UsdtEthereum),
	}
	result := verifyQR(t, freshClient(dests...), aes, transferURI(t, UsdtEthereum, usdtEthereumAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	if !result.Payments[0].Destinations[0].IsEncrypted {
		t.Fatal("bitcoin should stay encrypted")
	}
	wantTypes(t, matchedTypes(result), UsdtEthereum)
	swapped := verifyQR(t, freshClient(dests...), aes, transferURI(t, UsdtEthereum, swappedEvmAddr, "enc-usdt", "the-secret"))
	wantStatus(t, swapped, VerifyTampered, "swapped")
}

func TestADualTokenPaymentBindsOnlyTheScannedToken(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdt": usdtEthereumAddr, "cipher-usdc": usdcEthereumAddr})
	dual := []Destination{
		encDest("cipher-usdt", "zk-usdt", UsdtEthereum),
		encDest("cipher-usdc", "zk-usdc", UsdcEthereum),
	}

	usdt := verifyQR(t, freshClient(dual...), aes, transferURI(t, UsdtEthereum, usdtEthereumAddr, "enc-usdt", "the-secret"))
	wantStatus(t, usdt, VerifyMatch, "usdt")
	wantTypes(t, matchedTypes(usdt), UsdtEthereum)
	if usdt.Payments[0].Destinations[0].IsEncrypted || !usdt.Payments[0].Destinations[1].IsEncrypted {
		t.Fatalf("%+v", usdt.Payments[0].Destinations)
	}

	usdc := verifyQR(t, freshClient(dual...), aes, transferURI(t, UsdcEthereum, usdcEthereumAddr, "enc-usdt", "the-secret"))
	wantStatus(t, usdc, VerifyMatch, "usdc")
	wantTypes(t, matchedTypes(usdc), UsdcEthereum)
	if !usdc.Payments[0].Destinations[0].IsEncrypted || usdc.Payments[0].Destinations[1].IsEncrypted {
		t.Fatalf("%+v", usdc.Payments[0].Destinations)
	}

	swapped := verifyQR(t, freshClient(dual...), aes, transferURI(t, UsdtEthereum, swappedEvmAddr, "enc-usdt", "the-secret"))
	wantStatus(t, swapped, VerifyTampered, "swapped")
}

func TestAUsdcScanAgainstAUsdtOnlyPaymentIsUnknown(t *testing.T) {
	client := freshClient(encDest("cipher-usdt", "zk-usdt", UsdtEthereum))
	aes := decryptTable(map[string]string{"cipher-usdt": usdtEthereumAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdcEthereum, usdcEthereumAddr, "enc-usdt", "the-secret"))
	wantStatus(t, result, VerifyUnknown, "usdc vs usdt-only")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestAnEthereumScanDoesNotMatchAPolygonOnlyPayment(t *testing.T) {
	client := freshClient(encDest("cipher-pol", "zk-pol", UsdtPolygon))
	aes := decryptTable(map[string]string{"cipher-pol": usdtPolygonAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtEthereum, usdtEthereumAddr, "enc-chain", "the-secret"))
	wantStatus(t, result, VerifyUnknown, "eth vs polygon-only")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestAnEthereumScanLeavesAPolygonRailInTheSamePaymentEncrypted(t *testing.T) {
	client := freshClient(
		encDest("cipher-pol", "zk-pol", UsdtPolygon),
		encDest("cipher-eth", "zk-eth", UsdtEthereum),
	)
	aes := decryptTable(map[string]string{"cipher-pol": usdtPolygonAddr, "cipher-eth": usdtEthereumAddr})
	result := verifyQR(t, client, aes, transferURI(t, UsdtEthereum, usdtEthereumAddr, "enc-eth", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[1].IsEncrypted || len(result.MatchedDestinations) != 1 {
		t.Fatalf("%+v", dests)
	}
}

// ---- Solana Pay

const (
	solanaUsdcRecipient = "H7yyW3Sf7DMRwpovc3DaAsJrkrZ7qxthwdxi45V1EgvA"
	solanaUsdtRecipient = "DcMXDhhFJnoutz8oisA9XKUZRAarDVDqtpGjAcjxcQYL"
	// A base58 address can begin with "bc1". It is not a bech32 address.
	solanaBc1Recipient = "bc1Q7xqzJ8nVdh2YtqkRw3PfLmTs6BaUe9GcXz"
)

func solanaMint(t *testing.T, destType DestinationType) string {
	t.Helper()
	for _, rail := range solanaTokenRails {
		if rail.destType == destType {
			return rail.mint
		}
	}
	t.Fatalf("no rail for %s", destType)
	return ""
}

// solanaURI builds a Solana Pay transfer URI for one rail, as a wallet would show it.
func solanaURI(t *testing.T, destType DestinationType, recipient, encrypted, secret string) string {
	t.Helper()
	return "solana:" + recipient + "?spl-token=" + solanaMint(t, destType) +
		"&amount=1&branta_id=" + encrypted + "&branta_secret=" + secret
}

func TestEverySolanaRailMatchesAndReturnsTheScannedType(t *testing.T) {
	for destType, address := range map[DestinationType]string{UsdcSolana: solanaUsdcRecipient, UsdtSolana: solanaUsdtRecipient} {
		aes := decryptTable(map[string]string{"cipher": address})

		client := freshClient(encDest("cipher", "zk", destType))
		result := verifyQR(t, client, aes, solanaURI(t, destType, address, "enc-"+string(destType), "the-secret"))
		wantStatus(t, result, VerifyMatch, string(destType))
		if len(client.getCalls) != 1 || client.getCalls[0] != "enc-"+string(destType) {
			t.Fatalf("%s: %v", destType, client.getCalls)
		}
		wantTypes(t, matchedTypes(result), destType)
		if result.MatchedDestinations[0].Value != address {
			t.Fatalf("%s: %+v", destType, result.MatchedDestinations)
		}

		swapped := solanaUsdcRecipient
		if address == solanaUsdcRecipient {
			swapped = solanaUsdtRecipient
		}
		tampered := verifyQR(t, freshClient(encDest("cipher", "zk", destType)), aes,
			solanaURI(t, destType, swapped, "enc", "the-secret"))
		wantStatus(t, tampered, VerifyTampered, string(destType)+" swapped")
		if len(tampered.MatchedDestinations) != 0 {
			t.Fatalf("%s: %+v", destType, tampered.MatchedDestinations)
		}
	}
}

func TestSolanaAmountIsNotPartOfTheMatch(t *testing.T) {
	for _, amount := range []string{"1", "0.5", "999999999999"} {
		client := freshClient(encDest("cipher-usdc", "zk-usdc", UsdcSolana))
		aes := decryptTable(map[string]string{"cipher-usdc": solanaUsdcRecipient})
		qr := strings.Replace(solanaURI(t, UsdcSolana, solanaUsdcRecipient, "enc", "the-secret"), "amount=1", "amount="+amount, 1)
		wantStatus(t, verifyQR(t, client, aes, qr), VerifyMatch, amount)
	}
}

func TestSolanaRecipientCaseDifferenceIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdc": solanaUsdcRecipient})
	for _, scanned := range []string{strings.ToLower(solanaUsdcRecipient), "h" + solanaUsdcRecipient[1:]} {
		client := freshClient(encDest("cipher-usdc", "zk-usdc", UsdcSolana))
		result := verifyQR(t, client, aes, solanaURI(t, UsdcSolana, scanned, "enc", "the-secret"))
		wantStatus(t, result, VerifyTampered, scanned)
		if len(result.MatchedDestinations) != 0 {
			t.Fatalf("%+v", result.MatchedDestinations)
		}
	}
}

func TestASolanaRecipientStartingWithBc1IsComparedExactly(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdt": solanaBc1Recipient})
	match := verifyQR(t, freshClient(encDest("cipher-usdt", "zk-usdt", UsdtSolana)), aes,
		solanaURI(t, UsdtSolana, solanaBc1Recipient, "enc", "the-secret"))
	wantStatus(t, match, VerifyMatch, "exact")
	wantTypes(t, matchedTypes(match), UsdtSolana)
	if match.MatchedDestinations[0].Value != solanaBc1Recipient {
		t.Fatalf("%+v", match.MatchedDestinations)
	}

	lowered := strings.Replace(solanaBc1Recipient, "Q", "q", 1)
	tampered := verifyQR(t, freshClient(encDest("cipher-usdt", "zk-usdt", UsdtSolana)), aes,
		solanaURI(t, UsdtSolana, lowered, "enc", "the-secret"))
	wantStatus(t, tampered, VerifyTampered, "Q to q")
}

func TestAUsdcScanAgainstAUsdtOnlySolanaPaymentIsUnknown(t *testing.T) {
	payments := []Payment{{Destinations: []Destination{encDest("cipher-usdt", "zk-usdt", UsdtSolana)}}}
	client := &mockClient{getFn: func(string) ([]Payment, error) { return payments, nil }}
	aes := decryptTable(map[string]string{"cipher-usdt": solanaUsdtRecipient})
	result := verifyQR(t, client, aes, solanaURI(t, UsdcSolana, solanaUsdtRecipient, "enc", "the-secret"))
	wantStatus(t, result, VerifyUnknown, "usdc vs usdt-only")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
	// Verify decrypts in place, so a decrypt would have changed the stored value.
	if d := payments[0].Destinations[0]; !d.IsEncrypted || d.Value != "cipher-usdt" {
		t.Fatalf("%+v", d)
	}
}

func TestADualRailSolanaPaymentBindsOnlyTheScannedRail(t *testing.T) {
	// Both rails share one recipient, so only the rail filter keeps a sibling encrypted.
	aes := decryptTable(map[string]string{"cipher-usdc": solanaUsdcRecipient, "cipher-usdt": solanaUsdcRecipient})
	dual := []Destination{
		encDest("cipher-usdc", "zk-usdc", UsdcSolana),
		encDest("cipher-usdt", "zk-usdt", UsdtSolana),
	}

	usdc := verifyQR(t, freshClient(dual...), aes, solanaURI(t, UsdcSolana, solanaUsdcRecipient, "enc", "the-secret"))
	wantStatus(t, usdc, VerifyMatch, "usdc")
	wantTypes(t, matchedTypes(usdc), UsdcSolana)
	if d := usdc.Payments[0].Destinations; d[0].IsEncrypted || !d[1].IsEncrypted || d[1].Value != "cipher-usdt" {
		t.Fatalf("%+v", d)
	}

	usdt := verifyQR(t, freshClient(dual...), aes, solanaURI(t, UsdtSolana, solanaUsdcRecipient, "enc", "the-secret"))
	wantStatus(t, usdt, VerifyMatch, "usdt")
	wantTypes(t, matchedTypes(usdt), UsdtSolana)
	if d := usdt.Payments[0].Destinations; !d[0].IsEncrypted || d[0].Value != "cipher-usdc" || d[1].IsEncrypted {
		t.Fatalf("%+v", d)
	}
}

func TestASolanaScanIgnoresAnEvmRailInTheSamePayment(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-eth": usdtEthereumAddr, "cipher-sol": solanaUsdtRecipient})
	result := verifyQR(t, freshClient(
		encDest("cipher-eth", "zk-eth", UsdtEthereum),
		encDest("cipher-sol", "zk-sol", UsdtSolana),
	), aes, solanaURI(t, UsdtSolana, solanaUsdtRecipient, "enc", "the-secret"))
	wantStatus(t, result, VerifyMatch, "match")
	if d := result.Payments[0].Destinations; !d[0].IsEncrypted || d[1].IsEncrypted {
		t.Fatalf("%+v", d)
	}
	wantTypes(t, matchedTypes(result), UsdtSolana)
}

func TestSolanaWithoutBrantaParamsIsUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	base := "solana:" + solanaUsdcRecipient + "?spl-token=" + solanaMint(t, UsdcSolana)
	for _, qr := range []string{
		base,
		base + "&amount=1",
		base + "&branta_id=enc",
		base + "&branta_secret=the-secret",
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, qr)
	}
}

func TestSolanaFormsThatDoNotBindAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	usdc := solanaMint(t, UsdcSolana)
	tail := "&amount=1&branta_id=enc&branta_secret=the-secret"
	for _, qr := range []string{
		// Native SOL, an unlisted mint, and a lowercased mint.
		"solana:" + solanaUsdcRecipient + "?amount=1&branta_id=enc&branta_secret=the-secret",
		"solana:" + solanaUsdcRecipient + "?spl-token=So11111111111111111111111111111111111111112" + tail,
		"solana:" + solanaUsdcRecipient + "?spl-token=" + strings.ToLower(usdc) + tail,
		// Transaction-request URL.
		"solana:https://example.com/pay?spl-token=" + usdc + tail,
		// Not the documented path shape.
		"solana:/" + solanaUsdcRecipient + "?spl-token=" + usdc + tail,
		"solana://" + solanaUsdcRecipient + "?spl-token=" + usdc + tail,
		"solana:" + solanaUsdcRecipient[:31] + "?spl-token=" + usdc + tail,
		"solana:0" + solanaUsdcRecipient[1:] + "?spl-token=" + usdc + tail,
		"sol:" + solanaUsdcRecipient + "?spl-token=" + usdc + tail,
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, qr)
	}
}

func TestSolanaSchemeAndKeysAreCaseInsensitive(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdc": solanaUsdcRecipient})
	for _, qr := range []string{
		"SOLANA:" + solanaUsdcRecipient + "?SPL-TOKEN=" + solanaMint(t, UsdcSolana) + "&Branta_Id=enc&BRANTA_SECRET=the-secret",
		"Solana:" + solanaUsdcRecipient + "?Spl-Token=" + solanaMint(t, UsdcSolana) + "&branta_id=enc&Branta_Secret=the-secret",
	} {
		result := verifyQR(t, freshClient(encDest("cipher-usdc", "zk-usdc", UsdcSolana)), aes, qr)
		wantStatus(t, result, VerifyMatch, qr)
		wantTypes(t, matchedTypes(result), UsdcSolana)
	}
}

func TestAddPaymentEncryptsSolanaRailsWithSecret(t *testing.T) {
	for destType, address := range map[DestinationType]string{UsdcSolana: solanaUsdcRecipient, UsdtSolana: solanaUsdtRecipient} {
		client := &mockClient{}
		payment := Payment{Destinations: []Destination{{Value: address, Type: destType, ID: "zk-1"}}}
		added, err := svc(client, nil, &mockSecrets{values: []string{"solana-secret"}}).AddPayment(context.Background(), payment, nil)
		if err != nil {
			t.Fatal(err)
		}
		if payment.Destinations[0].Value != address {
			t.Fatal("caller mutated")
		}
		posted := client.posted[0].Destinations[0]
		if posted.Value == address || posted.Type != destType {
			t.Fatalf("%+v", posted)
		}
		if added.Secret != "solana-secret" {
			t.Fatal(added.Secret)
		}
	}
}

// ---- Forms that do not verify

func TestOtherFunctionsAndTheAuthorityFormAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	rail := railFor(t, UsdtBase)
	prefix := "ethereum:" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10)
	tail := "?address=" + swappedEvmAddr + "&uint256=1&branta_id=abc&branta_secret=the-secret"
	for _, qr := range []string{
		prefix + "/approve" + tail,
		prefix + "/transferFrom" + tail,
		prefix + "/transfer;x=1" + tail,
		"ethereum://" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10) + "/transfer" + tail,
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, qr)
	}
}

func TestUnparseableInputIsUnknownAndDoesNotFail(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	for _, qr := range []string{
		"ethereum://[bad/transfer",
		"solana://[bad/transfer",
		"bitcoin://[bad",
		"ethereum:0xc2132d05d31c914a87c6611c10748aeb04b58e8f@" + strings.Repeat("9", 5000) +
			"/transfer?address=" + swappedEvmAddr,
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, fmt.Sprintf("%.20s", qr))
	}
}

func TestRemovedSchemesAreUnknownWithoutAGetEvenWithValidParams(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	for _, scheme := range []string{"pol", "eth", "bsc", "ton", "sol"} {
		qr := scheme + ":" + usdtPolygonAddr + "?value=50&branta_id=enc-usdt&branta_secret=the-secret"
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, scheme)
	}
}

func TestBareChainAddressesAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	for _, address := range []string{usdtPolygonAddr, usdtEthereumAddr, usdtTronAddr, usdtTonAddr, usdcSolanaAddr, solanaUsdcRecipient, solanaUsdtRecipient, solanaBc1Recipient} {
		wantStatus(t, verifyQR(t, client, nil, address), VerifyUnknown, address)
	}
}

func TestAddPaymentEncryptsUsdtTronWithSecret(t *testing.T) {
	client := &mockClient{}
	payment := Payment{Destinations: []Destination{{Value: usdtTronAddr, Type: UsdtTron, ID: "zk-1"}}}
	added, err := svc(client, nil, &mockSecrets{values: []string{"tron-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != usdtTronAddr {
		t.Fatal("caller mutated")
	}
	posted := client.posted[0].Destinations[0]
	if posted.Value == usdtTronAddr || posted.Type != UsdtTron {
		t.Fatalf("%+v", posted)
	}
	if added.Secret != "tron-secret" {
		t.Fatal(added.Secret)
	}
}

// ---- Tron

// tronRecipient and tronUsdtContract are declared in parser_test.go.
const tronSwappedRecipient = "TBXSw8fM4jpQkGc6zZjsVABFpVN7UvXPdV"

// tronURI builds a tron: transfer URI for USDT on Tron, as a wallet would show it.
func tronURI(recipient, encrypted, secret string) string {
	return "tron:" + recipient + "?token=" + tronUsdtContract + "&branta_id=" + encrypted + "&branta_secret=" + secret
}

func TestTronUriMatchesAndReturnsUsdtTron(t *testing.T) {
	client := freshClient(encDest("cipher", "zk", UsdtTron))
	aes := decryptTable(map[string]string{"cipher": tronRecipient})
	result := verifyQR(t, client, aes, tronURI(tronRecipient, "enc-tron", "the-secret"))
	wantStatus(t, result, VerifyMatch, "tron")
	if len(client.getCalls) != 1 || client.getCalls[0] != "enc-tron" {
		t.Fatal(client.getCalls)
	}
	wantTypes(t, matchedTypes(result), UsdtTron)
	if result.MatchedDestinations[0].Value != tronRecipient || result.MatchedDestinations[0].IsEncrypted {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestTronAmountIsNotPartOfTheMatch(t *testing.T) {
	for _, amount := range []string{"", "&amount=1", "&amount=999999"} {
		client := freshClient(encDest("cipher", "zk", UsdtTron))
		aes := decryptTable(map[string]string{"cipher": tronRecipient})
		result := verifyQR(t, client, aes, tronURI(tronRecipient, "enc", "the-secret")+amount)
		wantStatus(t, result, VerifyMatch, "amount "+amount)
	}
}

func TestTronSwappedRecipientIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": tronRecipient})
	result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTron)), aes, tronURI(tronSwappedRecipient, "enc", "the-secret"))
	wantStatus(t, result, VerifyTampered, "swapped")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestTronRecipientCaseDifferenceIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": tronRecipient})
	for _, scanned := range []string{strings.Replace(tronRecipient, "y", "Y", 1), strings.Replace(tronRecipient, "j", "J", 1)} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTron)), aes, tronURI(scanned, "enc", "the-secret"))
		wantStatus(t, result, VerifyTampered, scanned)
	}
}

func TestTronSchemeAndKeysAreCaseInsensitive(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": tronRecipient})
	for _, qr := range []string{
		"TRON:" + tronRecipient + "?TOKEN=" + tronUsdtContract + "&Branta_Id=enc&BRANTA_SECRET=the-secret",
		"Tron:" + tronRecipient + "?Token=" + tronUsdtContract + "&branta_id=enc&Branta_Secret=the-secret",
	} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTron)), aes, qr)
		wantStatus(t, result, VerifyMatch, qr)
		wantTypes(t, matchedTypes(result), UsdtTron)
	}
}

func TestATronScanDecryptsOnlyTheTronRail(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-eth": usdtEthereumAddr, "cipher-tron": tronRecipient})
	result := verifyQR(t, freshClient(
		encDest("cipher-eth", "zk-eth", UsdtEthereum),
		encDest("cipher-tron", "zk-tron", UsdtTron),
	), aes, tronURI(tronRecipient, "enc", "the-secret"))
	wantStatus(t, result, VerifyMatch, "multi-rail")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[1].IsEncrypted {
		t.Fatalf("%+v", dests)
	}
	wantTypes(t, matchedTypes(result), UsdtTron)
}

func TestTronFormsThatDoNotBindAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		t.Fatal("must not decrypt")
		return "", nil
	}}
	tail := "branta_id=enc&branta_secret=the-secret"
	withToken := "?token=" + tronUsdtContract + "&" + tail
	for _, qr := range []string{
		// Native TRX, an unlisted contract, and a lowercased contract.
		"tron:" + tronRecipient + "?amount=1&" + tail,
		"tron:" + tronRecipient + "?token=" + tronRecipient + "&" + tail,
		"tron:" + tronRecipient + "?token=" + strings.ToLower(tronUsdtContract) + "&" + tail,
		"tron:" + tronRecipient + "?token=&" + tail,
		// Not a Tron recipient.
		"tron:https://example.com/pay" + withToken,
		"tron:short" + withToken,
		"tron:" + withToken,
		"tron:" + tronRecipient[1:] + withToken,
		"tron:B" + tronRecipient[1:] + withToken,
		"tron:t" + tronRecipient[1:] + withToken,
		"tron:0x1111111111111111111111111111111111111111" + withToken,
		// Not the documented path shape.
		"tron:/" + tronRecipient + withToken,
		"tron://" + tronRecipient + withToken,
		"tron:%54" + tronRecipient[1:] + withToken,
		"tron:" + tronRecipient + "/" + withToken,
		// Wrong scheme.
		"trx:" + tronRecipient + withToken,
	} {
		result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, result, VerifyUnknown, qr)
	}
}

func TestTronWithoutBrantaParamsIsUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	base := "tron:" + tronRecipient + "?token=" + tronUsdtContract
	for _, qr := range []string{
		base,
		base + "&amount=1",
		base + "&branta_id=enc",
		base + "&branta_secret=the-secret",
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, qr)
	}
}

// ---- TON

// tonRecipient and tonUsdtMaster are declared in parser_test.go. usdtTonAddr is the
// deposit the payment was created with.
const tonSwappedRecipient = "UQDYzZmfsrGzhObKJUw4gzdeIxEai3jAFbiGKGwxvxHinf4K"

// tonURI builds a ton://transfer URI for USDT on TON, as a wallet would show it.
func tonURI(recipient, encrypted, secret string) string {
	return "ton://transfer/" + recipient + "?jetton=" + tonUsdtMaster + "&branta_id=" + encrypted + "&branta_secret=" + secret
}

func TestAddPaymentEncryptsUsdtTonWithSecret(t *testing.T) {
	client := &mockClient{}
	payment := Payment{Destinations: []Destination{{Value: usdtTonAddr, Type: UsdtTon, ID: "zk-1"}}}
	added, err := svc(client, nil, &mockSecrets{values: []string{"ton-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	posted := client.posted[0].Destinations[0]
	if posted.Value == usdtTonAddr || posted.Type != UsdtTon || added.Secret != "ton-secret" {
		t.Fatalf("%+v %s", posted, added.Secret)
	}
}

func TestTonUriMatchesAndReturnsUsdtTon(t *testing.T) {
	client := freshClient(encDest("cipher", "zk", UsdtTon))
	aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
	result := verifyQR(t, client, aes, tonURI(usdtTonAddr, "enc-ton", "the-secret"))
	wantStatus(t, result, VerifyMatch, "ton")
	if len(client.getCalls) != 1 || client.getCalls[0] != "enc-ton" {
		t.Fatal(client.getCalls)
	}
	wantTypes(t, matchedTypes(result), UsdtTon)
	if result.MatchedDestinations[0].Value != usdtTonAddr || result.MatchedDestinations[0].IsEncrypted {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestTonAmountTextAndExpAreNotPartOfTheMatch(t *testing.T) {
	for _, extra := range []string{"", "&amount=1", "&amount=999999", "&text=hello", "&exp=1900000000"} {
		client := freshClient(encDest("cipher", "zk", UsdtTon))
		aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
		result := verifyQR(t, client, aes, tonURI(usdtTonAddr, "enc", "the-secret")+extra)
		wantStatus(t, result, VerifyMatch, "extra "+extra)
	}
}

func TestTonSwappedRecipientIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
	result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTon)), aes, tonURI(tonSwappedRecipient, "enc", "the-secret"))
	wantStatus(t, result, VerifyTampered, "swapped")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestTonRecipientCaseDifferenceIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
	for _, scanned := range []string{strings.Replace(usdtTonAddr, "Q", "q", 1), strings.ToLower(usdtTonAddr), strings.ToUpper(usdtTonAddr)} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTon)), aes, tonURI(scanned, "enc", "the-secret"))
		wantStatus(t, result, VerifyTampered, scanned)
	}
}

func TestTonOtherFormOfTheSameWalletIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
	// Same trailing characters, non-bounceable prefix. The scan binds the exact string.
	scanned := "UQ" + usdtTonAddr[2:]
	result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTon)), aes, tonURI(scanned, "enc", "the-secret"))
	wantStatus(t, result, VerifyTampered, scanned)
}

func TestTonSchemeAndKeysAreCaseInsensitive(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": usdtTonAddr})
	for _, qr := range []string{
		"TON://transfer/" + usdtTonAddr + "?JETTON=" + tonUsdtMaster + "&Branta_Id=enc&BRANTA_SECRET=the-secret",
		"Ton://transfer/" + usdtTonAddr + "?Jetton=" + tonUsdtMaster + "&branta_id=enc&Branta_Secret=the-secret",
	} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", UsdtTon)), aes, qr)
		wantStatus(t, result, VerifyMatch, qr)
		wantTypes(t, matchedTypes(result), UsdtTon)
	}
}

func TestATonScanDecryptsOnlyTheTonRail(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-eth": usdtEthereumAddr, "cipher-ton": usdtTonAddr})
	result := verifyQR(t, freshClient(
		encDest("cipher-eth", "zk-eth", UsdtEthereum),
		encDest("cipher-ton", "zk-ton", UsdtTon),
	), aes, tonURI(usdtTonAddr, "enc", "the-secret"))
	wantStatus(t, result, VerifyMatch, "multi-rail")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[1].IsEncrypted {
		t.Fatalf("%+v", dests)
	}
	wantTypes(t, matchedTypes(result), UsdtTon)
}

func TestTonFormsThatDoNotBindAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		t.Fatal("must not decrypt")
		return "", nil
	}}
	tail := "branta_id=enc&branta_secret=the-secret"
	withJetton := "?jetton=" + tonUsdtMaster + "&" + tail
	for _, qr := range []string{
		// Native Toncoin, an unlisted master, and a lowercased master.
		"ton://transfer/" + usdtTonAddr + "?amount=1&" + tail,
		"ton://transfer/" + usdtTonAddr + "?jetton=" + usdtTonAddr + "&" + tail,
		"ton://transfer/" + usdtTonAddr + "?jetton=" + strings.ToLower(tonUsdtMaster) + "&" + tail,
		"ton://transfer/" + usdtTonAddr + "?jetton=&" + tail,
		// Not a TON recipient.
		"ton://transfer/" + usdtTonAddr[1:] + withJetton,
		"ton://transfer/" + usdtTonAddr + "A" + withJetton,
		"ton://transfer/" + withJetton,
		"ton://transfer/" + usdtTronAddr + withJetton,
		"ton://transfer/0:83dfd552e63729b472fcbcc8c45ebcc6691702558b68ec7527e1ba403a0f31a8" + withJetton,
		// Not the documented path shape.
		"ton://transfer//" + usdtTonAddr + withJetton,
		"ton://transfer/" + usdtTonAddr + "/" + withJetton,
		"ton://send/" + usdtTonAddr + withJetton,
		// The legacy form and other shapes without //transfer/.
		"ton:" + usdtTonAddr + withJetton,
		"ton:" + usdtTonAddr + "?" + tail,
		"ton:transfer/" + usdtTonAddr + withJetton,
		"ton://" + usdtTonAddr + withJetton,
	} {
		result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, result, VerifyUnknown, qr)
	}
}

func TestTonWithoutBrantaParamsIsUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	base := "ton://transfer/" + usdtTonAddr + "?jetton=" + tonUsdtMaster
	for _, qr := range []string{
		base,
		base + "&amount=1",
		base + "&branta_id=enc",
		base + "&branta_secret=the-secret",
	} {
		wantStatus(t, verifyQR(t, client, nil, qr), VerifyUnknown, qr)
	}
}

// ---- Native ETH

// The native ETH test address is not used by any other fake-encryptor table.
const (
	ethEthereumAddr     = "0x71C7656EC7ab88b098defB751B7401B5f6d8976F"
	ethSwappedRecipient = "0x2546BcD3c84621e976D8185a91A922aE77ECEc30"
)

// ethURI builds a native ETH URI as a wallet would show it. extra is a query
// prefix that already ends in "&", and chain is the text after the recipient.
func ethURI(recipient, encrypted, secret, extra, chain string) string {
	return "ethereum:" + recipient + chain + "?" + extra + "branta_id=" + encrypted + "&branta_secret=" + secret
}

func nativeEthLookup(recipient string) string {
	return ethURI(recipient, "enc-eth", "the-secret", "value=1000000000000000000&", "@1")
}

func TestAddPaymentEncryptsEthEthereumWithSecret(t *testing.T) {
	client := &mockClient{}
	// An opaque ciphertext, so the plaintext check below means something.
	aes := &mockAES{encryptFn: func(value, secret string, _ bool) (string, error) {
		return "cipher(" + strconv.Itoa(len(value)) + "," + secret + ")", nil
	}}
	payment := Payment{Destinations: []Destination{{Value: ethEthereumAddr, Type: EthEthereum, ID: "zk-1"}}}
	added, err := svc(client, aes, &mockSecrets{values: []string{"eth-secret"}}).AddPayment(context.Background(), payment, nil)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Destinations[0].Value != ethEthereumAddr {
		t.Fatal("caller mutated")
	}
	posted := client.posted[0].Destinations[0]
	if posted.Value != "cipher(42,eth-secret)" || posted.Type != EthEthereum || added.Secret != "eth-secret" {
		t.Fatalf("%+v %s", posted, added.Secret)
	}
	// The request body carries the ciphertext and never the address, in any letter case.
	body, err := json.Marshal(client.posted[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(body)), strings.ToLower(ethEthereumAddr)) {
		t.Fatalf("plaintext address in %s", body)
	}
}

func TestNativeEthUriMatchesAndReturnsEthEthereum(t *testing.T) {
	client := freshClient(encDest("cipher", "zk", EthEthereum))
	aes := decryptTable(map[string]string{"cipher": ethEthereumAddr})
	result := verifyQR(t, client, aes, nativeEthLookup(ethEthereumAddr))
	wantStatus(t, result, VerifyMatch, "native eth")
	wantTypes(t, matchedTypes(result), EthEthereum)
	if result.MatchedDestinations[0].Value != ethEthereumAddr || result.MatchedDestinations[0].IsEncrypted {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
	// The lookup sends the ciphertext id only. The address and the secret never reach the client.
	if len(client.getCalls) != 1 || client.getCalls[0] != "enc-eth" {
		t.Fatal(client.getCalls)
	}
	sent := strings.ToLower(strings.Join(client.getCalls, ","))
	if strings.Contains(sent, strings.ToLower(ethEthereumAddr)) || strings.Contains(sent, "the-secret") {
		t.Fatal(sent)
	}
}

func TestNativeEthAmountAndGasAreNotPartOfTheMatch(t *testing.T) {
	for _, extra := range []string{"", "value=999999&", "gas=21000&", "gasLimit=1&", "gasPrice=1&", "uint256=1&"} {
		client := freshClient(encDest("cipher", "zk", EthEthereum))
		aes := decryptTable(map[string]string{"cipher": ethEthereumAddr})
		result := verifyQR(t, client, aes, ethURI(ethEthereumAddr, "enc", "the-secret", extra, "@1"))
		wantStatus(t, result, VerifyMatch, "extra "+extra)
	}
}

func TestNativeEthRecipientDifferingOnlyByCaseIsAMatch(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": ethEthereumAddr})
	for _, scanned := range []string{strings.ToLower(ethEthereumAddr), "0x" + strings.ToUpper(ethEthereumAddr[2:])} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", EthEthereum)), aes, nativeEthLookup(scanned))
		wantStatus(t, result, VerifyMatch, scanned)
		wantTypes(t, matchedTypes(result), EthEthereum)
	}
}

func TestNativeEthSwappedRecipientIsTampered(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": ethEthereumAddr})
	result := verifyQR(t, freshClient(encDest("cipher", "zk", EthEthereum)), aes, nativeEthLookup(ethSwappedRecipient))
	wantStatus(t, result, VerifyTampered, "swapped")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestNativeEthSchemeAndKeysAreCaseInsensitive(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher": ethEthereumAddr})
	for _, qr := range []string{
		"ETHEREUM:" + ethEthereumAddr + "@1?VALUE=1&Branta_Id=enc&BRANTA_SECRET=the-secret",
		"Ethereum:" + ethEthereumAddr + "@1?Value=1&branta_id=enc&Branta_Secret=the-secret",
	} {
		result := verifyQR(t, freshClient(encDest("cipher", "zk", EthEthereum)), aes, qr)
		wantStatus(t, result, VerifyMatch, qr)
		wantTypes(t, matchedTypes(result), EthEthereum)
	}
}

func TestANativeEthScanDecryptsOnlyTheNativeRail(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-eth": ethEthereumAddr, "cipher-usdt": usdtEthereumAddr})
	result := verifyQR(t, freshClient(
		encDest("cipher-usdt", "zk-usdt", UsdtEthereum),
		encDest("cipher-eth", "zk-eth", EthEthereum),
	), aes, nativeEthLookup(ethEthereumAddr))
	wantStatus(t, result, VerifyMatch, "multi-rail")
	dests := result.Payments[0].Destinations
	if !dests[0].IsEncrypted || dests[1].IsEncrypted {
		t.Fatalf("%+v", dests)
	}
	wantTypes(t, matchedTypes(result), EthEthereum)
}

func TestNativeEthWhenOnlyAnotherRailIsPostedIsUnknown(t *testing.T) {
	aes := decryptTable(map[string]string{"cipher-usdt": ethEthereumAddr})
	result := verifyQR(t, freshClient(encDest("cipher-usdt", "zk-usdt", UsdtEthereum)), aes, nativeEthLookup(ethEthereumAddr))
	wantStatus(t, result, VerifyUnknown, "other rail only")
	if len(result.MatchedDestinations) != 0 {
		t.Fatalf("%+v", result.MatchedDestinations)
	}
}

func TestNativeEthFormsThatDoNotBindAreUnknownWithoutAGet(t *testing.T) {
	client := &mockClient{getFn: func(string) ([]Payment, error) {
		t.Fatal("must not GET")
		return nil, nil
	}}
	aes := &mockAES{decryptFn: func(string, string) (string, error) {
		t.Fatal("must not decrypt")
		return "", nil
	}}
	for name, qr := range map[string]string{
		"no chain id":          ethURI(ethEthereumAddr, "enc", "the-secret", "", ""),
		"another chain":        ethURI(ethEthereumAddr, "enc", "the-secret", "", "@137"),
		"zero-padded chain":    ethURI(ethEthereumAddr, "enc", "the-secret", "", "@01"),
		"a function":           ethURI(ethEthereumAddr, "enc", "the-secret", "", "@1/transfer"),
		"an address param":     ethURI(ethEthereumAddr, "enc", "the-secret", "address="+ethSwappedRecipient+"&", "@1"),
		"an ENS name":          ethURI("vitalik.eth", "enc", "the-secret", "", "@1"),
		"a pay- prefix":        ethURI("pay-"+ethEthereumAddr, "enc", "the-secret", "", "@1"),
		"without Branta":       "ethereum:" + ethEthereumAddr + "@1?value=1",
		"only a branta_id":     "ethereum:" + ethEthereumAddr + "@1?branta_id=enc",
		"only a secret":        "ethereum:" + ethEthereumAddr + "@1?branta_secret=the-secret",
		"a bare 0x address":    ethEthereumAddr,
		"a legacy eth: scheme": "eth:" + ethEthereumAddr + "@1?branta_id=enc&branta_secret=the-secret",
	} {
		result, err := svc(client, aes, nil).Verify(context.Background(), qr, nil)
		if err != nil {
			t.Fatal(err)
		}
		wantStatus(t, result, VerifyUnknown, name)
	}
}
