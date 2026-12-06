package branta

import (
	"net/url"
	"strings"
)

// QRDestination is a single destination parsed from QR text.
type QRDestination struct {
	Value string
	// Type is set when the scheme or payload names a rail: bitcoin, native ETH
	// (ethereum:<address>@1), an ERC-681 transfer whose chain id and token
	// contract name one, a Solana Pay transfer whose spl-token mint names one,
	// a tron: transfer whose token contract names one, or a ton://transfer URI
	// whose jetton master names one.
	Type DestinationType
	// SecretKey is true for a visible address that participates in the
	// secret-key swap check (bitcoin path / bc / tb, a native ETH recipient, an
	// ERC-681 deposit, a Solana Pay recipient, a tron: recipient, or a
	// ton://transfer recipient).
	SecretKey bool
}

// QRParser parses raw QR text into one or more payment destinations.
//
// Infallible by design — no sibling SDK ever raises a parse error; unrecognized
// input just yields a destination with an empty Type.
type QRParser struct {
	Destinations            []QRDestination
	OnChainEncryptionText   string
	OnChainEncryptionSecret string
	// ExpectedSecretKeyTypes are the destination types this scan may decrypt.
	// Native ETH, ethereum:<address>@1, sets EthEthereum. ERC-681 sets one type
	// from the chain id and token contract. Solana Pay sets one type from the
	// spl-token mint. tron: sets one type from the token
	// contract. ton://transfer sets one type from the jetton master. Bitcoin
	// sets BitcoinAddress.
	ExpectedSecretKeyTypes []DestinationType
	// HasUnverifiableInstruction is true when the QR carries a payable
	// instruction this SDK cannot bind to a decrypted destination. That is any
	// value other than a bitcoin address, a native ETH, ERC-681, Solana Pay, tron:, or ton://transfer token transfer, or a derived key
	// (bolt11, Ark, silent payment, or Spark invoice), including bolt12, lno, and pay.
	HasUnverifiableInstruction bool
}

// NewQRParser parses qrText.
func NewQRParser(qrText string) QRParser {
	text := normalizeQRText(qrText)
	parser := QRParser{}

	scheme, ok := uriScheme(text)
	if !ok {
		parser.Destinations = append(parser.Destinations, QRDestination{
			Value: text,
			Type:  detectPlainTextType(text),
		})
		return parser
	}

	schemeLower := strings.ToLower(scheme)
	if schemeLower == "ethereum" || schemeLower == "solana" || schemeLower == "tron" || schemeLower == "ton" {
		parse := parseEthereum
		switch schemeLower {
		case "solana":
			parse = parseSolanaPay
		case "tron":
			parse = parseTron
		case "ton":
			parse = parseTon
		}
		destType, address, ok := parse(text)
		if !ok {
			parser.Destinations = append(parser.Destinations, QRDestination{Value: text})
			return parser
		}
		parser.Destinations = append(parser.Destinations, QRDestination{
			Value:     address,
			Type:      destType,
			SecretKey: true,
		})
		parser.ExpectedSecretKeyTypes = []DestinationType{destType}
		query := parseQuery(extractQuery(text))
		parser.OnChainEncryptionText = query["branta_id"]
		parser.OnChainEncryptionSecret = query["branta_secret"]
		return parser
	}

	if schemeLower != "bitcoin" && schemeLower != "lightning" {
		parser.Destinations = append(parser.Destinations, QRDestination{
			Value: text,
			Type:  "",
		})
		return parser
	}

	destValue := extractDestination(text)
	var destType DestinationType
	if schemeLower == "bitcoin" {
		destType = BitcoinAddress
	} else {
		destType = lightningSchemeType(destValue)
	}
	parser.Destinations = append(parser.Destinations, QRDestination{
		Value:     destValue,
		Type:      destType,
		SecretKey: destType == BitcoinAddress,
	})
	if destValue != "" && destType != BitcoinAddress && DerivedKeyType(destValue) == "" {
		parser.HasUnverifiableInstruction = true
	}

	query := parseQuery(extractQuery(text))
	parser.OnChainEncryptionText = query["branta_id"]
	parser.OnChainEncryptionSecret = query["branta_secret"]

	addBindable := func(key string, onChain bool) {
		value, ok := query[key]
		if !ok {
			return
		}
		destType := detectPlainTextType(value)
		if onChain {
			destType = BitcoinAddress
		}
		if value != "" && !onChain && DerivedKeyType(value) == "" {
			parser.HasUnverifiableInstruction = true
			return
		}
		parser.Destinations = append(parser.Destinations, QRDestination{
			Value:     value,
			Type:      destType,
			SecretKey: onChain,
		})
	}

	addBindable("lightning", false)
	addBindable("ark", false)
	addBindable("silent_payment", false)
	addBindable("bc", true)
	addBindable("tb", true)
	addBindable("sp", false)
	if query["bolt12"] != "" {
		parser.HasUnverifiableInstruction = true
	}
	if query["lno"] != "" {
		parser.HasUnverifiableInstruction = true
	}
	if query["pay"] != "" {
		parser.HasUnverifiableInstruction = true
	}

	for _, d := range parser.Destinations {
		if d.SecretKey {
			parser.ExpectedSecretKeyTypes = []DestinationType{BitcoinAddress}
			break
		}
	}

	return parser
}

// Destination returns the first destination value, if any.
func (p QRParser) Destination() (string, bool) {
	if len(p.Destinations) == 0 {
		return "", false
	}
	return p.Destinations[0].Value, true
}

// DestinationType returns the first destination type, if any.
func (p QRParser) DestinationType() DestinationType {
	if len(p.Destinations) == 0 {
		return ""
	}
	return p.Destinations[0].Type
}

// IsOnChainZk is true iff both branta_id and branta_secret query params were present.
func (p QRParser) IsOnChainZk() bool {
	return p.OnChainEncryptionText != "" && p.OnChainEncryptionSecret != ""
}

// uriScheme returns the URI scheme if text starts with a syntactically valid
// `scheme:` prefix (RFC 3986 ALPHA *( ALPHA / DIGIT / "+" / "-" / "." ) ":").
func uriScheme(text string) (string, bool) {
	if text == "" || !isASCIIAlpha(text[0]) {
		return "", false
	}
	end := 1
	for end < len(text) {
		c := text[end]
		if isASCIIAlphanumeric(c) || c == '+' || c == '-' || c == '.' {
			end++
			continue
		}
		break
	}
	if end < len(text) && text[end] == ':' {
		return text[:end], true
	}
	return "", false
}

func extractDestination(text string) string {
	_, after, found := strings.Cut(text, ":")
	if !found {
		after = ""
	}
	if pos := strings.IndexByte(after, '?'); pos >= 0 {
		return after[:pos]
	}
	return after
}

func extractQuery(text string) string {
	// A "?" after the "#" belongs to the fragment, not the query.
	if hash := strings.IndexByte(text, '#'); hash >= 0 {
		text = text[:hash]
	}
	_, after, found := strings.Cut(text, ":")
	if !found {
		return ""
	}
	if pos := strings.IndexByte(after, '?'); pos >= 0 {
		return after[pos+1:]
	}
	return ""
}

func parseQuery(query string) map[string]string {
	m := make(map[string]string)
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		if key == "" {
			continue
		}
		decodedKey, err := url.PathUnescape(key)
		if err != nil {
			decodedKey = key
		}
		decodedValue, err := url.PathUnescape(value)
		if err != nil {
			decodedValue = value
		}
		lowered := strings.ToLower(decodedKey)
		if _, exists := m[lowered]; exists {
			continue
		}
		m[lowered] = decodedValue
	}
	return m
}

// normalizeQRText matches URL parsers: drop leading and trailing C0 controls
// and spaces, then drop tab, line feed, and carriage return anywhere. A control
// byte inside "bitcoin:" has to leave a typed address, or the swap check never runs.
func normalizeQRText(qrText string) string {
	value := strings.TrimSpace(qrText)
	start := 0
	end := len(value)
	for start < end && value[start] <= 0x20 {
		start++
	}
	for end > start && value[end-1] <= 0x20 {
		end--
	}
	value = value[start:end]
	value = strings.ReplaceAll(value, "\t", "")
	value = strings.ReplaceAll(value, "\n", "")
	return strings.ReplaceAll(value, "\r", "")
}

func lightningSchemeType(dest string) DestinationType {
	if IsBolt11(dest) {
		return Bolt11
	}
	return ""
}

func detectPlainTextType(value string) DestinationType {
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
	lower := strings.ToLower(value)
	if strings.HasPrefix(value, "1") || strings.HasPrefix(value, "3") ||
		strings.HasPrefix(lower, "bc1") || strings.HasPrefix(lower, "tb1") || strings.HasPrefix(lower, "bcrt1") {
		return BitcoinAddress
	}
	return ""
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isASCIIAlphanumeric(c byte) bool {
	return isASCIIAlpha(c) || (c >= '0' && c <= '9')
}

// erc681Path returns the path of an ethereum: URI, without scheme, query, or
// fragment. One leading slash is dropped.
func erc681Path(text string) string {
	_, path, _ := strings.Cut(text, ":")
	if cut := strings.IndexAny(path, "?#"); cut >= 0 {
		path = path[:cut]
	}
	return strings.TrimPrefix(path, "/")
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

func isASCIIHex(c byte) bool {
	return isASCIIDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func allASCIIHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIHex(s[i]) {
			return false
		}
	}
	return true
}

// isEVMAddress is "0x" or "0X" followed by 40 hex digits.
func isEVMAddress(value string) bool {
	return len(value) == 42 && value[0] == '0' && (value[1] == 'x' || value[1] == 'X') && allASCIIHex(value[2:])
}

// isBase58 is every character from the base58 alphabet (no 0, O, I, l).
func isBase58(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= '1' && c <= '9':
		case c >= 'A' && c <= 'Z' && c != 'I' && c != 'O':
		case c >= 'a' && c <= 'z' && c != 'l':
		default:
			return false
		}
	}
	return true
}

// isSolanaAddress is base58, 32 to 44 characters.
func isSolanaAddress(value string) bool {
	return len(value) >= 32 && len(value) <= 44 && isBase58(value)
}

// parseSolanaPay reads a Solana Pay transfer. The spl-token mint selects one
// destination type. The recipient is the raw text between "solana:" and the
// first "?" or "#", and nothing else: "solana:/<addr>" is not the documented
// shape.
func parseSolanaPay(text string) (DestinationType, string, bool) {
	_, recipient, _ := strings.Cut(text, ":")
	if cut := strings.IndexAny(recipient, "?#"); cut >= 0 {
		recipient = recipient[:cut]
	}
	if !isSolanaAddress(recipient) {
		return "", "", false
	}
	mint, ok := parseQuery(extractQuery(text))["spl-token"]
	if !ok {
		return "", "", false
	}
	destType, ok := solanaTokenType(mint)
	if !ok {
		return "", "", false
	}
	return destType, recipient, true
}

// isTronAddress is 34 characters of base58 that starts with "T".
func isTronAddress(value string) bool {
	return len(value) == 34 && value[0] == 'T' && isBase58(value)
}

// parseTron reads a tron: transfer. The token contract selects one destination
// type. The recipient is the raw text between "tron:" and the first "?" or "#",
// and nothing else: "tron:/<addr>" is not the documented shape. A missing token
// is a native TRX request, which is not bound.
func parseTron(text string) (DestinationType, string, bool) {
	_, recipient, _ := strings.Cut(text, ":")
	if cut := strings.IndexAny(recipient, "?#"); cut >= 0 {
		recipient = recipient[:cut]
	}
	if !isTronAddress(recipient) {
		return "", "", false
	}
	contract, ok := parseQuery(extractQuery(text))["token"]
	if !ok {
		return "", "", false
	}
	destType, ok := tronTokenType(contract)
	if !ok {
		return "", "", false
	}
	return destType, recipient, true
}

// isTonAddress is 48 characters of base64url, case-sensitive and matched as the
// exact string.
func isTonAddress(value string) bool {
	if len(value) != 48 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !isASCIIAlphanumeric(c) && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// tonTransferPrefix is what follows the scheme in a ton://transfer URI. The
// host is exactly lowercase "transfer", checked on the raw text so it does not
// depend on how a URL library handles a non-special scheme.
const tonTransferPrefix = "//transfer/"

// parseTon reads a ton://transfer jetton transfer. The jetton master selects one
// destination type. The recipient is the raw text between "ton://transfer/" and
// the first "?" or "#", and nothing else: no trailing slash, extra path segment,
// or other host. A missing jetton is a native Toncoin request, which is not bound.
func parseTon(text string) (DestinationType, string, bool) {
	path, _ := splitRaw(text)
	if !strings.HasPrefix(path, tonTransferPrefix) {
		return "", "", false
	}
	recipient := path[len(tonTransferPrefix):]
	if !isTonAddress(recipient) {
		return "", "", false
	}
	master, ok := parseQuery(extractQuery(text))["jetton"]
	if !ok {
		return "", "", false
	}
	destType, ok := tonTokenType(master)
	if !ok {
		return "", "", false
	}
	return destType, recipient, true
}

// splitRaw splits the raw text once, the same way in every Branta SDK: after the
// first ":", cut at the first "#", then split at the first "?". Nothing is
// decoded or normalized, so the shape checks do not depend on a URL library.
func splitRaw(text string) (path, query string) {
	_, afterScheme, _ := strings.Cut(text, ":")
	beforeFragment, _, _ := strings.Cut(afterScheme, "#")
	path, query, _ = strings.Cut(beforeFragment, "?")
	return path, query
}

// hasQueryKey is true when a raw query has key, in any letter case, with any
// value, even an empty or malformed one. A key that does not percent-decode is
// compared as written.
func hasQueryKey(query, key string) bool {
	for _, part := range strings.Split(query, "&") {
		rawKey, _, _ := strings.Cut(part, "=")
		decoded, err := url.PathUnescape(rawKey)
		if err != nil {
			decoded = rawKey
		}
		if strings.ToLower(decoded) == key {
			return true
		}
	}
	return false
}

// nativeEthRecipient returns the recipient when path is exactly
// "<0x address>@1": a lowercase "0x", 40 hex digits in any case, and "@1". "0X"
// is not bound.
func nativeEthRecipient(path string) (string, bool) {
	const recipientLen = 42
	if len(path) != recipientLen+len("@1") || path[:2] != "0x" || !allASCIIHex(path[2:recipientLen]) || path[recipientLen:] != "@1" {
		return "", false
	}
	return path[:recipientLen], true
}

// parseNativeEth reads native ETH, "ethereum:<recipient>@1". The chain id is part
// of the type, and there is no contract or function. The shape is checked on the
// raw path, so a function ("/transfer"), a leading slash, ";" parameters, an ENS
// name, a percent-encoded character, and any other chain are not bound. An
// "address" query key is not bound either: the recipient is the path, and a
// wallet might read that key as the recipient.
func parseNativeEth(path, query string) (DestinationType, string, bool) {
	recipient, ok := nativeEthRecipient(path)
	if !ok || hasQueryKey(query, "address") {
		return "", "", false
	}
	return EthEthereum, recipient, true
}

// parseEthereum reads an ethereum: URI, either a native transfer or an ERC-681
// token transfer. The raw path tells them apart: a path of exactly
// "<0x address>@1" is native and is decided there, bound or not, and never
// reaches the token parser.
func parseEthereum(text string) (DestinationType, string, bool) {
	path, query := splitRaw(text)
	if _, native := nativeEthRecipient(path); native {
		return parseNativeEth(path, query)
	}
	return parseERC681(text)
}

// parseERC681 reads an ERC-681 token transfer. The chain id and contract select
// one destination type. The deposit address is the "address" query param.
func parseERC681(text string) (DestinationType, string, bool) {
	path := erc681Path(text)
	at := strings.IndexByte(path, '@')
	if at < 0 {
		return "", "", false
	}
	contract := path[:at]
	// The contract prefix is a lowercase "0x", then 40 hex digits.
	if len(contract) != 42 || contract[:2] != "0x" || !allASCIIHex(contract[2:]) {
		return "", "", false
	}
	const suffix = "/transfer"
	rest := path[at+1:]
	if len(rest) <= len(suffix) || !strings.HasSuffix(rest, suffix) {
		return "", "", false
	}
	chain := rest[:len(rest)-len(suffix)]
	if chain == "" {
		return "", "", false
	}
	for i := 0; i < len(chain); i++ {
		if !isASCIIDigit(chain[i]) {
			return "", "", false
		}
	}
	digits := strings.TrimLeft(chain, "0")
	// No supported chain id has more than 15 digits.
	if len(digits) > 15 {
		return "", "", false
	}
	var chainID int64
	for i := 0; i < len(digits); i++ {
		chainID = chainID*10 + int64(digits[i]-'0')
	}
	destType, ok := evmTokenType(chainID, contract)
	if !ok {
		return "", "", false
	}
	address, ok := parseQuery(extractQuery(text))["address"]
	if !ok || !isEVMAddress(address) {
		return "", "", false
	}
	return destType, address, true
}
