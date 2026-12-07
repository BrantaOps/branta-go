package branta

import (
	"strings"
	"testing"
)

func TestBaseURLsMatchReference(t *testing.T) {
	if Staging.URL() != "https://staging.guardrail.branta.pro" {
		t.Fatalf("staging: %s", Staging.URL())
	}
	if Production.URL() != "https://guardrail.branta.pro" {
		t.Fatalf("production: %s", Production.URL())
	}
	if Localhost.URL() != "http://localhost:3000" {
		t.Fatalf("localhost: %s", Localhost.URL())
	}
}

func TestUnsetEnvironmentUsesStaging(t *testing.T) {
	if BrantaEnvironment(0).URL() != "https://staging.guardrail.branta.pro" {
		t.Fatal("zero value")
	}
}

func TestDestinationTypeWireFormatIsExact(t *testing.T) {
	cases := []struct {
		variant  DestinationType
		expected string
	}{
		{BitcoinAddress, "bitcoin_address"},
		{Bolt11, "bolt11"},
		{ArkAddress, "ark_address"},
		{SilentPayment, "silent_payment"},
		{SparkInvoice, "spark_invoice"},
		{UsdtPolygon, "usdt_polygon"},
		{UsdcPolygon, "usdc_polygon"},
		{UsdtEthereum, "usdt_ethereum"},
		{UsdcEthereum, "usdc_ethereum"},
		{UsdtBsc, "usdt_bsc"},
		{UsdcBsc, "usdc_bsc"},
		{UsdtTron, "usdt_tron"},
		{UsdtTon, "usdt_ton"},
		{UsdtSolana, "usdt_solana"},
		{UsdcSolana, "usdc_solana"},
		{UsdtBase, "usdt_base"},
		{UsdcBase, "usdc_base"},
		{UsdtArbitrum, "usdt_arbitrum"},
		{UsdcArbitrum, "usdc_arbitrum"},
		{EthEthereum, "eth_ethereum"},
	}
	if len(cases) != 20 {
		t.Fatalf("expected 20 destination types, got %d", len(cases))
	}
	for _, tc := range cases {
		if string(tc.variant) != tc.expected {
			t.Errorf("wire format mismatch for %q: got %q", tc.expected, tc.variant)
		}
	}
	if DestinationType("usdc_ton") == UsdcSolana || DestinationType("usdc_ton") == UsdtTon {
		t.Fatal("usdc_ton must stay deferred")
	}
}

func TestEVMTokenRailsCoverFiveNetworksWithOneTypeEach(t *testing.T) {
	chains := map[int64]bool{}
	types := map[DestinationType]bool{}
	for _, rail := range evmTokenRails {
		chains[rail.chainID] = true
		types[rail.destType] = true
		if rail.contract != strings.ToLower(rail.contract) {
			t.Errorf("contract must be lowercase: %s", rail.contract)
		}
	}
	for _, id := range []int64{1, 137, 8453, 42161, 56} {
		if !chains[id] {
			t.Errorf("missing chain %d", id)
		}
	}
	if len(chains) != 5 || len(evmTokenRails) != 10 || len(types) != 10 {
		t.Fatalf("chains=%d rails=%d types=%d", len(chains), len(evmTokenRails), len(types))
	}
}

func TestEVMTokenTypeSelectsByChainIDAndContract(t *testing.T) {
	const baseUsdc = "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"
	if got, ok := evmTokenType(8453, baseUsdc); !ok || got != UsdcBase {
		t.Fatal(got, ok)
	}
	if got, ok := evmTokenType(8453, strings.ToLower(baseUsdc)); !ok || got != UsdcBase {
		t.Fatal(got, ok)
	}
	// Same contract on the wrong chain is not a rail.
	if _, ok := evmTokenType(1, baseUsdc); ok {
		t.Fatal("wrong chain")
	}
	// Polygon bridged USDC.e is not the native USDC contract.
	if _, ok := evmTokenType(137, "0x2791bca1f2de4661ed88a30c99a7a9449aa84174"); ok {
		t.Fatal("USDC.e")
	}
	// Arbitrum Nova is not Arbitrum One.
	if _, ok := evmTokenType(42170, "0xaf88d065e77c8cc2239327c5edb3a432268e5831"); ok {
		t.Fatal("Nova")
	}
}

func TestSolanaTokenRailsAreOneMintPerType(t *testing.T) {
	mints := map[string]bool{}
	types := map[DestinationType]bool{}
	for _, rail := range solanaTokenRails {
		mints[rail.mint] = true
		types[rail.destType] = true
	}
	if len(solanaTokenRails) != 2 || len(mints) != 2 || len(types) != 2 {
		t.Fatalf("rails=%d mints=%d types=%d", len(solanaTokenRails), len(mints), len(types))
	}
	if !types[UsdcSolana] || !types[UsdtSolana] {
		t.Fatalf("%v", types)
	}
}

func TestSolanaTokenTypeSelectsByExactMint(t *testing.T) {
	const usdc = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	const usdt = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
	if got, ok := solanaTokenType(usdc); !ok || got != UsdcSolana {
		t.Fatal(got, ok)
	}
	if got, ok := solanaTokenType(usdt); !ok || got != UsdtSolana {
		t.Fatal(got, ok)
	}
	// Base58 is case-sensitive, unlike an EVM contract.
	for _, mint := range []string{strings.ToLower(usdc), strings.ToUpper(usdt), "", "So11111111111111111111111111111111111111112"} {
		if _, ok := solanaTokenType(mint); ok {
			t.Fatal(mint)
		}
	}
}

func TestIsSolanaTypeIsOnlyTheSolanaRails(t *testing.T) {
	if !isSolanaType(UsdcSolana) || !isSolanaType(UsdtSolana) {
		t.Fatal("solana")
	}
	for _, other := range []DestinationType{BitcoinAddress, UsdtTron, UsdtTon, UsdcBase, Bolt11, ""} {
		if isSolanaType(other) {
			t.Fatal(other)
		}
	}
}

func TestTronTokenRailsAreOneContractForUsdt(t *testing.T) {
	if len(tronTokenRails) != 1 || tronTokenRails[0].destType != UsdtTron ||
		tronTokenRails[0].contract != "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t" {
		t.Fatalf("%+v", tronTokenRails)
	}
}

func TestTronTokenTypeSelectsByExactContract(t *testing.T) {
	const usdt = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	if got, ok := tronTokenType(usdt); !ok || got != UsdtTron {
		t.Fatal(got, ok)
	}
	// Base58 is case-sensitive, unlike an EVM contract.
	for _, contract := range []string{strings.ToLower(usdt), strings.ToUpper(usdt), "", "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"} {
		if _, ok := tronTokenType(contract); ok {
			t.Fatal(contract)
		}
	}
}

func TestIsTronTypeIsOnlyTheTronRails(t *testing.T) {
	if !isTronType(UsdtTron) {
		t.Fatal("tron")
	}
	for _, other := range []DestinationType{BitcoinAddress, UsdtSolana, UsdcSolana, UsdtTon, UsdcBase, Bolt11, ""} {
		if isTronType(other) {
			t.Fatal(other)
		}
	}
}

func TestTonTokenRailsAreOneJettonMasterForUsdt(t *testing.T) {
	if len(tonTokenRails) != 1 || tonTokenRails[0].destType != UsdtTon ||
		tonTokenRails[0].master != "EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs" {
		t.Fatalf("%+v", tonTokenRails)
	}
}

func TestTonTokenTypeSelectsByExactJettonMaster(t *testing.T) {
	const usdt = "EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs"
	if got, ok := tonTokenType(usdt); !ok || got != UsdtTon {
		t.Fatal(got, ok)
	}
	// Base64url is case-sensitive.
	for _, master := range []string{strings.ToLower(usdt), strings.ToUpper(usdt), "", "EQDtFpEwcFAEcRe5mLVh2N6C0y-_tur3BYOM93pEZPw390by"} {
		if _, ok := tonTokenType(master); ok {
			t.Fatal(master)
		}
	}
}

func TestIsTonTypeIsOnlyTheTonRails(t *testing.T) {
	if !isTonType(UsdtTon) {
		t.Fatal("ton")
	}
	for _, other := range []DestinationType{BitcoinAddress, UsdtTron, UsdtSolana, UsdcSolana, UsdcBase, Bolt11, ""} {
		if isTonType(other) {
			t.Fatal(other)
		}
	}
}

func TestEthEthereumIsNativeAndNotATokenRail(t *testing.T) {
	if string(EthEthereum) != "eth_ethereum" || !isSecretKeyAddressType(EthEthereum) {
		t.Fatal(EthEthereum)
	}
	for _, rail := range evmTokenRails {
		if rail.destType == EthEthereum {
			t.Fatal("native ETH is not a token rail")
		}
	}
	if isSolanaType(EthEthereum) || isTronType(EthEthereum) || isTonType(EthEthereum) {
		t.Fatal("native ETH is an EVM address, compared with case ignored")
	}
}

func TestIsSecretKeyAddressTypeCoversBitcoinEVMRailsAndPostOnlyTypes(t *testing.T) {
	if !isSecretKeyAddressType(BitcoinAddress) {
		t.Fatal("bitcoin")
	}
	for _, rail := range evmTokenRails {
		if !isSecretKeyAddressType(rail.destType) {
			t.Fatal(rail.destType)
		}
	}
	for _, rail := range solanaTokenRails {
		if !isSecretKeyAddressType(rail.destType) {
			t.Fatal(rail.destType)
		}
	}
	for _, rail := range tronTokenRails {
		if !isSecretKeyAddressType(rail.destType) {
			t.Fatal(rail.destType)
		}
	}
	for _, rail := range tonTokenRails {
		if !isSecretKeyAddressType(rail.destType) {
			t.Fatal(rail.destType)
		}
	}
	for _, nonSecret := range []DestinationType{Bolt11, ArkAddress, SilentPayment, SparkInvoice} {
		if isSecretKeyAddressType(nonSecret) {
			t.Fatal(nonSecret)
		}
	}
}
