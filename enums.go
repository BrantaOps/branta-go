package branta

import "strings"

// BrantaEnvironment identifies which Branta server to talk to.
// The zero value means unset; URL() then uses staging.
type BrantaEnvironment int

const (
	envUnset BrantaEnvironment = iota
	Staging
	Production
	Localhost
)

// URL returns the base URL for this environment (no trailing slash).
func (e BrantaEnvironment) URL() string {
	switch e {
	case Production:
		return "https://api.branta.pro"
	case Localhost:
		return "http://localhost:3000"
	default:
		return "https://api.staging.branta.pro"
	}
}

// label is the name used in messages: Production, Staging, or Localhost.
func (e BrantaEnvironment) label() string {
	switch e {
	case Production:
		return "Production"
	case Localhost:
		return "Localhost"
	default:
		return "Staging"
	}
}

// DestinationType is a destination AddPayment can encrypt.
// Wire format is snake_case and must match every other Branta SDK.
type DestinationType string

const (
	BitcoinAddress DestinationType = "bitcoin_address"
	Bolt11         DestinationType = "bolt11"
	ArkAddress     DestinationType = "ark_address"
	SilentPayment  DestinationType = "silent_payment"
	SparkInvoice   DestinationType = "spark_invoice"
	UsdtPolygon    DestinationType = "usdt_polygon"
	UsdcPolygon    DestinationType = "usdc_polygon"
	UsdtEthereum   DestinationType = "usdt_ethereum"
	UsdcEthereum   DestinationType = "usdc_ethereum"
	UsdtBsc        DestinationType = "usdt_bsc"
	UsdcBsc        DestinationType = "usdc_bsc"
	UsdtTron       DestinationType = "usdt_tron"
	UsdtTon        DestinationType = "usdt_ton"
	UsdtSolana     DestinationType = "usdt_solana"
	UsdcSolana     DestinationType = "usdc_solana"
	UsdtBase       DestinationType = "usdt_base"
	UsdcBase       DestinationType = "usdc_base"
	UsdtArbitrum   DestinationType = "usdt_arbitrum"
	UsdcArbitrum   DestinationType = "usdc_arbitrum"
	EthEthereum    DestinationType = "eth_ethereum"
)

// evmTokenRail is an ERC-681 `ethereum:<contract>@<chainId>/transfer` rail.
// Unexported — consumers use DestinationType constants and Verify / AddPayment only.
type evmTokenRail struct {
	chainID  int64
	contract string // lowercase, so lookup is case-insensitive
	destType DestinationType
}

// evmTokenRails maps chain id plus token contract to one destination type.
var evmTokenRails = []evmTokenRail{
	{1, "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48", UsdcEthereum},
	{1, "0xdac17f958d2ee523a2206206994597c13d831ec7", UsdtEthereum},
	{137, "0x3c499c542cef5e3811e1192ce70d8cc03d5c3359", UsdcPolygon},
	{137, "0xc2132d05d31c914a87c6611c10748aeb04b58e8f", UsdtPolygon},
	{8453, "0x833589fcd6edb6e08f4c7c32d4f71b54bda02913", UsdcBase},
	{8453, "0xfde4c96c8593536e31f229ea8f37b2ada2699bb2", UsdtBase},
	{42161, "0xaf88d065e77c8cc2239327c5edb3a432268e5831", UsdcArbitrum},
	{42161, "0xfd086bc7cd5c481dcc9c85ebe478a1c0b69fcbb9", UsdtArbitrum},
	{56, "0x8ac76a51cc950d9822d68b83fe1ad97b32cd580d", UsdcBsc},
	{56, "0x55d398326f99059ff775485246999027b3197955", UsdtBsc},
}

// evmTokenType returns the destination type for a chain id and token contract.
func evmTokenType(chainID int64, contract string) (DestinationType, bool) {
	needle := strings.ToLower(contract)
	for _, rail := range evmTokenRails {
		if rail.chainID == chainID && rail.contract == needle {
			return rail.destType, true
		}
	}
	return "", false
}

// solanaTokenRail is a Solana Pay `solana:<recipient>?spl-token=<mint>` rail.
// Unexported, like evmTokenRail.
type solanaTokenRail struct {
	mint     string // base58, so lookup is case-sensitive
	destType DestinationType
}

// solanaTokenRails maps an spl-token mint to one destination type.
var solanaTokenRails = []solanaTokenRail{
	{"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", UsdcSolana},
	{"Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB", UsdtSolana},
}

// solanaTokenType returns the destination type for an spl-token mint. The match is exact.
func solanaTokenType(mint string) (DestinationType, bool) {
	for _, rail := range solanaTokenRails {
		if rail.mint == mint {
			return rail.destType, true
		}
	}
	return "", false
}

// isSolanaType reports whether t is a Solana rail. Solana addresses are
// case-sensitive base58.
func isSolanaType(t DestinationType) bool {
	for _, rail := range solanaTokenRails {
		if rail.destType == t {
			return true
		}
	}
	return false
}

// tronTokenRail is a `tron:<recipient>?token=<contract>` rail.
// Unexported, like evmTokenRail.
type tronTokenRail struct {
	contract string // base58, so lookup is case-sensitive
	destType DestinationType
}

// tronTokenRails maps a TRC-20 token contract to one destination type.
var tronTokenRails = []tronTokenRail{
	{"TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t", UsdtTron},
}

// tronTokenType returns the destination type for a token contract. The match is exact.
func tronTokenType(contract string) (DestinationType, bool) {
	for _, rail := range tronTokenRails {
		if rail.contract == contract {
			return rail.destType, true
		}
	}
	return "", false
}

// isTronType reports whether t is a Tron rail. Tron addresses are
// case-sensitive base58.
func isTronType(t DestinationType) bool {
	for _, rail := range tronTokenRails {
		if rail.destType == t {
			return true
		}
	}
	return false
}

// tonTokenRail is a `ton://transfer/<recipient>?jetton=<master>` rail.
// Unexported, like evmTokenRail.
type tonTokenRail struct {
	master   string // base64url, so lookup is case-sensitive
	destType DestinationType
}

// tonTokenRails maps a jetton master to one destination type.
var tonTokenRails = []tonTokenRail{
	{"EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs", UsdtTon},
}

// tonTokenType returns the destination type for a jetton master. The match is exact.
func tonTokenType(master string) (DestinationType, bool) {
	for _, rail := range tonTokenRails {
		if rail.master == master {
			return rail.destType, true
		}
	}
	return "", false
}

// isTonType reports whether t is a TON rail. TON addresses are case-sensitive
// base64url, and one wallet has several string forms.
func isTonType(t DestinationType) bool {
	for _, rail := range tonTokenRails {
		if rail.destType == t {
			return true
		}
	}
	return false
}

// uuidSecretDestinationTypes are the address rails AddPayment encrypts with one
// UUID secret.
var uuidSecretDestinationTypes = func() map[DestinationType]struct{} {
	set := map[DestinationType]struct{}{
		BitcoinAddress: {},
		UsdtSolana:     {},
		UsdcSolana:     {},
		// Native ETH on mainnet. There is no token contract, so the chain id alone selects the type.
		EthEthereum: {},
	}
	for _, rail := range evmTokenRails {
		set[rail.destType] = struct{}{}
	}
	for _, rail := range tronTokenRails {
		set[rail.destType] = struct{}{}
	}
	for _, rail := range tonTokenRails {
		set[rail.destType] = struct{}{}
	}
	return set
}()

// isSecretKeyAddressType reports whether type is encrypted with a random
// branta_secret (not a derived key).
func isSecretKeyAddressType(t DestinationType) bool {
	_, ok := uuidSecretDestinationTypes[t]
	return ok
}

// VerifyStatus is the result of Verify.
type VerifyStatus string

const (
	VerifyMatch      VerifyStatus = "match"
	VerifyUnknown    VerifyStatus = "unknown"
	VerifyTampered   VerifyStatus = "tampered"
	VerifyIncomplete VerifyStatus = "incomplete"
)
