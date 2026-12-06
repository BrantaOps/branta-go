package branta

import (
	"strings"
	"testing"
)

func TestIsBolt11CaseInsensitivePrefixes(t *testing.T) {
	for _, v := range []string{"lnbc1...", "LNBC1...", "lntb1...", "LNTB1...", "lnbcrt1...", "LNBCRT1..."} {
		if !IsBolt11(v) {
			t.Errorf("expected bolt11: %s", v)
		}
	}
	if IsBolt11("bc1qsomething") {
		t.Fatal("bc1 should not be bolt11")
	}
}

func TestIsArkCaseInsensitivePrefix(t *testing.T) {
	for _, v := range []string{"ark1qsomething", "ARK1QSOMETHING", "tark1qsomething", "TARK1QSOMETHING"} {
		if !IsArk(v) {
			t.Errorf("expected ark: %s", v)
		}
	}
	if IsArk("bc1qsomething") {
		t.Fatal("not ark")
	}
}

func TestIsSilentPaymentCaseInsensitivePrefixes(t *testing.T) {
	for _, v := range []string{"sp1qsomething", "SP1QSOMETHING", "tsp1qsomething", "TSP1QSOMETHING"} {
		if !IsSilentPayment(v) {
			t.Errorf("expected silent payment: %s", v)
		}
	}
	if IsSilentPayment("bc1qsomething") {
		t.Fatal("not silent payment")
	}
}

func TestDerivedKeyTypeOnlyBolt11ArkSilentPayment(t *testing.T) {
	if DerivedKeyType("lnbc1...") != Bolt11 {
		t.Fatal("bolt11")
	}
	if DerivedKeyType("ark1...") != ArkAddress {
		t.Fatal("ark")
	}
	if DerivedKeyType("tark1...") != ArkAddress {
		t.Fatal("tark")
	}
	if DerivedKeyType("sp1...") != SilentPayment {
		t.Fatal("sp")
	}
}

func TestDerivedKeyTypeSparkInvoice(t *testing.T) {
	invoice := "spark1p" + strings.Repeat("q", 150)
	if DerivedKeyType(invoice) != SparkInvoice {
		t.Fatal(invoice)
	}
	if DerivedKeyType(strings.ToUpper(invoice)) != SparkInvoice {
		t.Fatal("uppercase")
	}
	// A Spark address is an identity key, 68 to 70 characters, and is not an invoice.
	if got := DerivedKeyType("spark1pgssyuuuhnrrdjswal5c3s3rafw9w3y5dd4cjy3duxlf7hjzkp0rqx6dj6mrhu"); got != "" {
		t.Fatal(got)
	}
}

func TestIsSparkInvoicePrefixesLengthAndCharset(t *testing.T) {
	for _, prefix := range []string{"spark1", "sparkrt1", "sparkt1", "sparks1", "sparkl1"} {
		if !IsSparkInvoice(prefix + strings.Repeat("q", 120)) {
			t.Fatal(prefix)
		}
	}
	// spark1 is 6 characters, so 94 q's is 100 and 95 q's is 101.
	if IsSparkInvoice("spark1" + strings.Repeat("q", 94)) {
		t.Fatal("100 characters is not an invoice")
	}
	if !IsSparkInvoice("spark1" + strings.Repeat("q", 95)) {
		t.Fatal("101 characters is an invoice")
	}
	if IsSparkInvoice("spark1"+strings.Repeat("q", 120)+"b") ||
		IsSparkInvoice("sparkx1"+strings.Repeat("q", 120)) ||
		IsSparkInvoice("spark"+strings.Repeat("q", 120)) ||
		IsSparkInvoice("") {
		t.Fatal("rejected shape was accepted")
	}
}

func TestDerivedKeyTypeExcludesNonDerivedKeyTypes(t *testing.T) {
	for _, v := range []string{"lno1...", "LNURL1...", "user@example.com", "0x00000000000000000000000000000000000000", "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa"} {
		if got := DerivedKeyType(v); got != "" {
			t.Errorf("%s should not be a derived key, got %s", v, got)
		}
	}
}

func TestToNormalizedHashIsUppercaseHexOfLowercasedValue(t *testing.T) {
	hash := ToNormalizedHash("test")
	if hash != "9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08" {
		t.Fatalf("got %s", hash)
	}
	if len(hash) != 64 {
		t.Fatalf("len %d", len(hash))
	}
}

// Fixed vectors, asserted by every Branta SDK.
func TestToNormalizedHashFixedVectorMatchesEverySDK(t *testing.T) {
	const test = "9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08"
	if got := ToNormalizedHash("TEST"); got != test {
		t.Fatalf("got %s", got)
	}
	const mixed = "261D7974DC0541402A222AC17973D3FF412878C1C179FCD4D866094D610B4496"
	if got := ToNormalizedHash("LNBC10U1PTestInvoice"); got != mixed {
		t.Fatalf("got %s", got)
	}
}

func TestToNormalizedHashIsCaseInsensitiveOnInput(t *testing.T) {
	if ToNormalizedHash("TEST") != ToNormalizedHash("test") || ToNormalizedHash("TeSt") != ToNormalizedHash("test") {
		t.Fatal("case")
	}
}

func TestToURLFragmentEmpty(t *testing.T) {
	if ToURLFragment(newOrderedKeys()) != "" {
		t.Fatal("empty fragment")
	}
}

func TestToURLFragmentSingleKey(t *testing.T) {
	keys := newOrderedKeys()
	keys.set("zk-1", "secret-1")
	if ToURLFragment(keys) != "#k-zk-1=secret-1" {
		t.Fatalf("got %s", ToURLFragment(keys))
	}
}

func TestToURLFragmentEncodesReservedCharacters(t *testing.T) {
	keys := newOrderedKeys()
	keys.set("a b", "x&y")
	if ToURLFragment(keys) != "#k-a%20b=x%26y" {
		t.Fatalf("got %s", ToURLFragment(keys))
	}
}

func TestToURLFragmentMultipleKeysPreservesInsertionOrder(t *testing.T) {
	keys := newOrderedKeys()
	keys.set("zk-1", "secret-1")
	keys.set("zk-2", "secret-2")
	if ToURLFragment(keys) != "#k-zk-1=secret-1&k-zk-2=secret-2" {
		t.Fatalf("got %s", ToURLFragment(keys))
	}
}
