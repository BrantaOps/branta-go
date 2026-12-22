package branta

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// IsBolt11 reports whether value looks like a BOLT-11 invoice.
func IsBolt11(value string) bool {
	lower := strings.ToLower(value)
	return strings.HasPrefix(lower, "lnbc") || strings.HasPrefix(lower, "lntb") || strings.HasPrefix(lower, "lnbcrt")
}

// IsArk reports whether value looks like an Ark address (mainnet ark1, signet/regtest tark1).
func IsArk(value string) bool {
	lower := strings.ToLower(value)
	return strings.HasPrefix(lower, "ark1") || strings.HasPrefix(lower, "tark1")
}

// IsSilentPayment reports whether value looks like a silent payment address.
func IsSilentPayment(value string) bool {
	lower := strings.ToLower(value)
	return strings.HasPrefix(lower, "sp1") || strings.HasPrefix(lower, "tsp1")
}

// sparkInvoiceMinLength is the shortest length of a Spark invoice. A Spark
// address is 68 to 70 characters and has no signature. The shortest signed
// invoice is well over 150.
const sparkInvoiceMinLength = 101

// sparkInvoicePrefixes are the five Spark network prefixes, lowercase: mainnet,
// regtest, testnet, signet, and local.
var sparkInvoicePrefixes = []string{"spark1", "sparkrt1", "sparkt1", "sparks1", "sparkl1"}

// bech32Charset is every character a Bech32 data part may use, lowercase.
const bech32Charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

// IsSparkInvoice reports whether value is a signed Spark invoice (sats or a
// Spark token): one of the five Spark network prefixes, then only Bech32
// characters, in any letter case, and at least 101 characters. A Spark address,
// which is only an identity key, is not one. The checksum and signature are the
// wallet's job and are not checked here.
func IsSparkInvoice(value string) bool {
	if len(value) < sparkInvoiceMinLength {
		return false
	}
	lower := strings.ToLower(value)
	for _, prefix := range sparkInvoicePrefixes {
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		for i := len(prefix); i < len(lower); i++ {
			if strings.IndexByte(bech32Charset, lower[i]) < 0 {
				return false
			}
		}
		return true
	}
	return false
}

// DerivedKeyType returns bolt11, Ark, silent payment, or Spark invoice for
// value, or empty. A bolt11, Ark address, silent payment, or Spark invoice is
// encrypted with a key derived from the value. Other BIP21 extras are empty.
// They are not destination types.
func DerivedKeyType(value string) DestinationType {
	if IsBolt11(value) {
		return Bolt11
	}
	if IsArk(value) {
		return ArkAddress
	}
	if IsSilentPayment(value) {
		return SilentPayment
	}
	if IsSparkInvoice(value) {
		return SparkInvoice
	}
	return ""
}

// ToNormalizedHash returns SHA-256(lowercase(value)) as 64-char uppercase hex.
// This is the AES secret for a derived-key destination (bolt11, Ark, silent
// payment, or Spark invoice). A case mismatch here breaks cross-SDK payment lookups.
func ToNormalizedHash(value string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(value)))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// ToURLFragment builds a `#k-{id}={key}&...` fragment from resolved decryption
// keys, in insertion order. Names and values are percent-encoded with the
// encodeURIComponent reserved set. An empty map returns "".
func ToURLFragment(keys *orderedKeys) string {
	if keys == nil || len(keys.keys) == 0 {
		return ""
	}
	parts := make([]string, 0, len(keys.keys))
	for _, k := range keys.keys {
		parts = append(parts, "k-"+fragmentEscape(k)+"="+fragmentEscape(keys.m[k]))
	}
	return "#" + strings.Join(parts, "&")
}

// fragmentEscape matches JavaScript encodeURIComponent: everything except
// ALPHA / DIGIT / "-" / "_" / "." / "!" / "~" / "*" / "'" / "(" / ")".
func fragmentEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isFragmentSafe(c) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func isFragmentSafe(c byte) bool {
	if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '-', '_', '.', '!', '~', '*', '\'', '(', ')':
		return true
	}
	return false
}

// orderedKeys is an insertion-ordered string map, matching sibling SDKs whose
// native map types preserve insertion order (IndexMap, LinkedHashMap, etc).
type orderedKeys struct {
	keys []string
	m    map[string]string
}

func newOrderedKeys() *orderedKeys {
	return &orderedKeys{m: make(map[string]string)}
}

func (o *orderedKeys) set(k, v string) {
	if _, exists := o.m[k]; !exists {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

func (o *orderedKeys) get(k string) (string, bool) {
	v, ok := o.m[k]
	return v, ok
}

func (o *orderedKeys) empty() bool {
	return o == nil || len(o.keys) == 0
}

// apiKeyPrefixes name the environment that issued a key: <prefix><64 hex>.
var apiKeyPrefixes = []struct {
	prefix      string
	environment BrantaEnvironment
}{
	{"branta_live_", Production},
	{"branta_staging_", Staging},
	{"branta_dev_", Localhost},
}

// apiKeyEnvironment is the environment a key was issued for. It reports false
// for a key with no recognized prefix, which are all keys issued before prefixes existed.
func apiKeyEnvironment(apiKey string) (BrantaEnvironment, bool) {
	for _, p := range apiKeyPrefixes {
		if strings.HasPrefix(apiKey, p.prefix) {
			return p.environment, true
		}
	}
	return envUnset, false
}
