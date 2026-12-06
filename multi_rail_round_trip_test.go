package branta_test

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BrantaOps/branta-go/v4"
)

// Live staging AddPayment → Verify for every rail. Skipped unless
// BRANTA_RUN_INTEGRATION=1 and BRANTA_API_KEY is set.

func skipLiveWrite(t *testing.T) {
	t.Helper()
	skipIntegration(t)
	if os.Getenv("BRANTA_API_KEY") == "" {
		t.Skip("Live POST skipped unless BRANTA_API_KEY is set")
	}
}

// liveRail is one EVM stablecoin rail, listed independently of the SDK's
// internal table so a wrong contract or chain id in the SDK fails here.
type liveRail struct {
	destType branta.DestinationType
	chainID  int
	contract string
}

var liveRails = []liveRail{
	{branta.UsdcEthereum, 1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"},
	{branta.UsdtEthereum, 1, "0xdAC17F958D2ee523a2206206994597C13D831ec7"},
	{branta.UsdcPolygon, 137, "0x3c499c542cEF5E3811e1192ce70d8cC03d5c3359"},
	{branta.UsdtPolygon, 137, "0xc2132d05d31c914a87c6611c10748aeb04b58e8f"},
	{branta.UsdcBase, 8453, "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"},
	{branta.UsdtBase, 8453, "0xfde4C96c8593536E31F229EA8f37b2ADa2699bb2"},
	{branta.UsdcArbitrum, 42161, "0xaf88d065e77c8cC2239327C5EDb3A432268e5831"},
	{branta.UsdtArbitrum, 42161, "0xFd086bC7CD5C481DCC9C85ebE478A1C0b69FCbb9"},
	{branta.UsdcBsc, 56, "0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d"},
	{branta.UsdtBsc, 56, "0x55d398326f99059fF775485246999027B3197955"},
}

func liveRailFor(t *testing.T, destType branta.DestinationType) liveRail {
	t.Helper()
	for _, rail := range liveRails {
		if rail.destType == destType {
			return rail
		}
	}
	t.Fatalf("no live rail for %s", destType)
	return liveRail{}
}

// transferURI is the ERC-681 transfer URI a wallet would show for one rail.
func transferURI(t *testing.T, destType branta.DestinationType, recipient, encrypted, secret string) string {
	t.Helper()
	rail := liveRailFor(t, destType)
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "ethereum:" + rail.contract + "@" + strconv.Itoa(rail.chainID) +
		"/transfer?address=" + recipient + "&uint256=1000000&" + q.Encode()
}

func bitcoinURI(address, encrypted, secret string) string {
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "bitcoin:" + address + "?" + q.Encode()
}

// depositFor is a mixed-case deposit per rail, so the lowercase-scan check differs from the stored text.
func depositFor(destType branta.DestinationType) string {
	for i, rail := range liveRails {
		if rail.destType == destType {
			hex := strconv.FormatInt(int64(i+1), 16)
			return "0xAb" + strings.Repeat("1", 38-len(hex)) + hex
		}
	}
	return ""
}

const (
	liveBitcoin        = "bc1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh"
	liveBitcoinSwapped = "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"
	liveSwappedEvm     = "0x9999999999999999999999999999999999999999"
)

func TestStagingBitcoinRoundTrip(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(liveBitcoin, branta.BitcoinAddress).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := added.Payment.Destinations[0].Value
	if encrypted == liveBitcoin {
		t.Fatal("not encrypted")
	}
	match, err := svc.Verify(ctx, bitcoinURI(liveBitcoin, encrypted, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.BitcoinAddress ||
		match.MatchedDestinations[0].Value != liveBitcoin {
		t.Fatalf("%+v %v", match, err)
	}
	tampered, err := svc.Verify(ctx, bitcoinURI(liveBitcoinSwapped, encrypted, added.Secret), nil)
	if err != nil || tampered.Status != branta.VerifyTampered {
		t.Fatalf("%+v %v", tampered, err)
	}
	bare, err := svc.Verify(ctx, liveBitcoin, nil)
	if err != nil || bare.Status != branta.VerifyUnknown {
		t.Fatalf("%+v %v", bare, err)
	}
}

func TestStagingEVMRailsRoundTripThroughERC681(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	for _, rail := range liveRails {
		rail := rail
		t.Run(string(rail.destType), func(t *testing.T) {
			address := depositFor(rail.destType)
			added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
				AddDestination(address, rail.destType).SetTTL(180).Build(), nil)
			if err != nil {
				t.Fatal(err)
			}
			encrypted := added.Payment.Destinations[0].Value
			if added.Payment.Destinations[0].Type != rail.destType || encrypted == address {
				t.Fatalf("%+v", added.Payment.Destinations[0])
			}

			match, err := svc.Verify(ctx, transferURI(t, rail.destType, address, encrypted, added.Secret), nil)
			if err != nil || match.Status != branta.VerifyMatch ||
				len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != rail.destType ||
				match.MatchedDestinations[0].Value != address {
				t.Fatalf("%+v %v", match, err)
			}

			folded, err := svc.Verify(ctx, transferURI(t, rail.destType, strings.ToLower(address), encrypted, added.Secret), nil)
			if err != nil || folded.Status != branta.VerifyMatch {
				t.Fatalf("lowercase: %+v %v", folded, err)
			}

			tampered, err := svc.Verify(ctx, transferURI(t, rail.destType, liveSwappedEvm, encrypted, added.Secret), nil)
			if err != nil || tampered.Status != branta.VerifyTampered {
				t.Fatalf("swapped: %+v %v", tampered, err)
			}

			bare, err := svc.Verify(ctx, address, nil)
			if err != nil || bare.Status != branta.VerifyUnknown {
				t.Fatalf("bare: %+v %v", bare, err)
			}

			noBranta, err := svc.Verify(ctx, "ethereum:"+rail.contract+"@"+strconv.Itoa(rail.chainID)+
				"/transfer?address="+address+"&uint256=1000000", nil)
			if err != nil || noBranta.Status != branta.VerifyUnknown {
				t.Fatalf("no params: %+v %v", noBranta, err)
			}
		})
	}
}

// liveSolanaRail is one Solana Pay stablecoin rail, listed independently of the
// SDK's internal table so a wrong mint in the SDK fails here.
type liveSolanaRail struct {
	destType branta.DestinationType
	mint     string
	address  string
}

var liveSolanaRails = []liveSolanaRail{
	{branta.UsdcSolana, "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", "7EqQdEULxWcraVx3mXKFjc84LhCkMGZCkRuDofycyinf"},
	{branta.UsdtSolana, "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB", "DcMXDhhFJnoutz8oisA9XKUZRAarDVDqtpGjAcjxcQYL"},
}

const liveSwappedSolana = "H7yyW3Sf7DMRwpovc3DaAsJrkrZ7qxthwdxi45V1EgvA"

func liveSolanaRailFor(t *testing.T, destType branta.DestinationType) liveSolanaRail {
	t.Helper()
	for _, rail := range liveSolanaRails {
		if rail.destType == destType {
			return rail
		}
	}
	t.Fatalf("no live solana rail for %s", destType)
	return liveSolanaRail{}
}

// solanaURI is the Solana Pay transfer URI a wallet would show for one rail.
func solanaURI(t *testing.T, destType branta.DestinationType, recipient, encrypted, secret string) string {
	t.Helper()
	rail := liveSolanaRailFor(t, destType)
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "solana:" + recipient + "?spl-token=" + rail.mint + "&amount=1&" + q.Encode()
}

func TestStagingSolanaRailsRoundTripThroughSolanaPay(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	for _, rail := range liveSolanaRails {
		rail := rail
		t.Run(string(rail.destType), func(t *testing.T) {
			added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
				AddDestination(rail.address, rail.destType).SetTTL(180).Build(), nil)
			if err != nil {
				t.Fatal(err)
			}
			encrypted := added.Payment.Destinations[0].Value
			if added.Payment.Destinations[0].Type != rail.destType || encrypted == rail.address {
				t.Fatalf("%+v", added.Payment.Destinations[0])
			}

			match, err := svc.Verify(ctx, solanaURI(t, rail.destType, rail.address, encrypted, added.Secret), nil)
			if err != nil || match.Status != branta.VerifyMatch ||
				len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != rail.destType ||
				match.MatchedDestinations[0].Value != rail.address {
				t.Fatalf("%+v %v", match, err)
			}

			tampered, err := svc.Verify(ctx, solanaURI(t, rail.destType, liveSwappedSolana, encrypted, added.Secret), nil)
			if err != nil || tampered.Status != branta.VerifyTampered {
				t.Fatalf("swapped: %+v %v", tampered, err)
			}

			bare, err := svc.Verify(ctx, rail.address, nil)
			if err != nil || bare.Status != branta.VerifyUnknown {
				t.Fatalf("bare: %+v %v", bare, err)
			}

			noBranta, err := svc.Verify(ctx, "solana:"+rail.address+"?spl-token="+rail.mint+"&amount=1", nil)
			if err != nil || noBranta.Status != branta.VerifyUnknown {
				t.Fatalf("no params: %+v %v", noBranta, err)
			}
		})
	}
}

const (
	liveTronContract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	liveTronAddress  = "TBXSw8fM4jpQkGc6zZjsVABFpVN7UvXPdV"
	liveSwappedTron  = "TD5gsCwxykWsLN9aPrq2TAfNjByuZKYp4E"
)

// tronURI is the tron: transfer URI a wallet would show for USDT on Tron.
func tronURI(recipient, encrypted, secret string) string {
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "tron:" + recipient + "?token=" + liveTronContract + "&" + q.Encode()
}

func TestStagingUsdtTronRoundTripsThroughTronURI(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(liveTronAddress, branta.UsdtTron).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := added.Payment.Destinations[0].Value
	if added.Payment.Destinations[0].Type != branta.UsdtTron || encrypted == liveTronAddress {
		t.Fatalf("%+v", added.Payment.Destinations[0])
	}

	match, err := svc.Verify(ctx, tronURI(liveTronAddress, encrypted, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.UsdtTron ||
		match.MatchedDestinations[0].Value != liveTronAddress {
		t.Fatalf("%+v %v", match, err)
	}

	tampered, err := svc.Verify(ctx, tronURI(liveSwappedTron, encrypted, added.Secret), nil)
	if err != nil || tampered.Status != branta.VerifyTampered {
		t.Fatalf("swapped: %+v %v", tampered, err)
	}

	bare, err := svc.Verify(ctx, liveTronAddress, nil)
	if err != nil || bare.Status != branta.VerifyUnknown {
		t.Fatalf("bare: %+v %v", bare, err)
	}

	noBranta, err := svc.Verify(ctx, "tron:"+liveTronAddress+"?token="+liveTronContract, nil)
	if err != nil || noBranta.Status != branta.VerifyUnknown {
		t.Fatalf("no params: %+v %v", noBranta, err)
	}
}

const (
	liveTonMaster  = "EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs"
	liveTonAddress = "EQDtFpEwcFAEcRe5mLVh2N6C0y-_tur3BYOM93pEZPw390by"
	liveSwappedTon = "UQDYzZmfsrGzhObKJUw4gzdeIxEai3jAFbiGKGwxvxHinf4K"
)

// tonURI is the ton://transfer URI a wallet would show for USDT on TON.
func tonURI(recipient, encrypted, secret string) string {
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "ton://transfer/" + recipient + "?jetton=" + liveTonMaster + "&" + q.Encode()
}

func TestStagingUsdtTonRoundTripsThroughTonURI(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(liveTonAddress, branta.UsdtTon).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := added.Payment.Destinations[0].Value
	if added.Payment.Destinations[0].Type != branta.UsdtTon || encrypted == liveTonAddress {
		t.Fatalf("%+v", added.Payment.Destinations[0])
	}

	match, err := svc.Verify(ctx, tonURI(liveTonAddress, encrypted, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.UsdtTon ||
		match.MatchedDestinations[0].Value != liveTonAddress {
		t.Fatalf("%+v %v", match, err)
	}

	tampered, err := svc.Verify(ctx, tonURI(liveSwappedTon, encrypted, added.Secret), nil)
	if err != nil || tampered.Status != branta.VerifyTampered {
		t.Fatalf("swapped: %+v %v", tampered, err)
	}

	otherForm, err := svc.Verify(ctx, tonURI("UQ"+liveTonAddress[2:], encrypted, added.Secret), nil)
	if err != nil || otherForm.Status != branta.VerifyTampered {
		t.Fatalf("other form: %+v %v", otherForm, err)
	}

	bare, err := svc.Verify(ctx, liveTonAddress, nil)
	if err != nil || bare.Status != branta.VerifyUnknown {
		t.Fatalf("bare: %+v %v", bare, err)
	}

	noBranta, err := svc.Verify(ctx, "ton://transfer/"+liveTonAddress+"?jetton="+liveTonMaster, nil)
	if err != nil || noBranta.Status != branta.VerifyUnknown {
		t.Fatalf("no params: %+v %v", noBranta, err)
	}
}

const (
	liveEthAddress = "0x278297528c32eCa01295B0d2135984d3442ec963"
	liveSwappedEth = "0xAb5801a7D398351b8bE11C439e05C5B3259aeC9B"
)

// ethURI is the native ETH URI a wallet would show for a transfer on Ethereum mainnet.
func ethURI(recipient, encrypted, secret string) string {
	q := url.Values{}
	q.Set("branta_id", encrypted)
	q.Set("branta_secret", secret)
	return "ethereum:" + recipient + "@1?value=1000000000000000000&" + q.Encode()
}

func TestStagingEthEthereumRoundTripsThroughNativeURI(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(liveEthAddress, branta.EthEthereum).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := added.Payment.Destinations[0].Value
	if added.Payment.Destinations[0].Type != branta.EthEthereum || encrypted == liveEthAddress {
		t.Fatalf("%+v", added.Payment.Destinations[0])
	}

	match, err := svc.Verify(ctx, ethURI(liveEthAddress, encrypted, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.EthEthereum ||
		match.MatchedDestinations[0].Value != liveEthAddress {
		t.Fatalf("%+v %v", match, err)
	}

	folded, err := svc.Verify(ctx, ethURI(strings.ToLower(liveEthAddress), encrypted, added.Secret), nil)
	if err != nil || folded.Status != branta.VerifyMatch {
		t.Fatalf("lowercase: %+v %v", folded, err)
	}

	tampered, err := svc.Verify(ctx, ethURI(liveSwappedEth, encrypted, added.Secret), nil)
	if err != nil || tampered.Status != branta.VerifyTampered {
		t.Fatalf("swapped: %+v %v", tampered, err)
	}

	bare, err := svc.Verify(ctx, liveEthAddress, nil)
	if err != nil || bare.Status != branta.VerifyUnknown {
		t.Fatalf("bare: %+v %v", bare, err)
	}

	noBranta, err := svc.Verify(ctx, "ethereum:"+liveEthAddress+"@1?value=1000000000000000000", nil)
	if err != nil || noBranta.Status != branta.VerifyUnknown {
		t.Fatalf("no params: %+v %v", noBranta, err)
	}
}

func TestStagingADualSolanaTokenPaymentBindsOnlyTheScannedToken(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()
	usdc := liveSolanaRailFor(t, branta.UsdcSolana).address
	usdt := liveSolanaRailFor(t, branta.UsdtSolana).address

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(usdc, branta.UsdcSolana).
		AddDestination(usdt, branta.UsdtSolana).
		SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var encUsdc string
	for _, d := range added.Payment.Destinations {
		if d.Type == branta.UsdcSolana {
			encUsdc = d.Value
		}
	}

	match, err := svc.Verify(ctx, solanaURI(t, branta.UsdcSolana, usdc, encUsdc, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.UsdcSolana {
		t.Fatalf("%+v %v", match, err)
	}
	for _, d := range match.Payments[0].Destinations {
		if d.Type == branta.UsdtSolana && !d.IsEncrypted {
			t.Fatalf("usdt should stay encrypted: %+v", d)
		}
	}

	swapped, err := svc.Verify(ctx, solanaURI(t, branta.UsdcSolana, liveSwappedSolana, encUsdc, added.Secret), nil)
	if err != nil || swapped.Status != branta.VerifyTampered {
		t.Fatalf("swapped: %+v %v", swapped, err)
	}
}

func TestStagingAnEthereumScanDoesNotBindAPolygonOnlyPayment(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()
	address := depositFor(branta.UsdtPolygon)

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(address, branta.UsdtPolygon).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := added.Payment.Destinations[0].Value

	cross, err := svc.Verify(ctx, transferURI(t, branta.UsdtEthereum, address, encrypted, added.Secret), nil)
	if err != nil || cross.Status != branta.VerifyUnknown {
		t.Fatalf("cross-chain: %+v %v", cross, err)
	}
	correct, err := svc.Verify(ctx, transferURI(t, branta.UsdtPolygon, address, encrypted, added.Secret), nil)
	if err != nil || correct.Status != branta.VerifyMatch {
		t.Fatalf("correct: %+v %v", correct, err)
	}
}

// sparkLiveSeq keeps two invoices generated in the same nanosecond distinct.
var sparkLiveSeq uint64

// sparkLiveInvoice is long enough to be an invoice and uses only Bech32 characters.
// b, i, o, and 1 are not in that set, so the tail is drawn from it directly.
func sparkLiveInvoice() string {
	const charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	sparkLiveSeq++
	n := uint64(time.Now().UnixNano()) ^ (sparkLiveSeq << 17)
	tail := make([]byte, 16)
	for i := range tail {
		tail[i] = charset[n%32]
		n /= 32
	}
	return "spark1" + strings.Repeat("q", 100) + string(tail)
}

func TestStagingSparkInvoiceRoundTrip(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()
	invoice := sparkLiveInvoice()
	other := sparkLiveInvoice()

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(invoice, branta.SparkInvoice).SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	posted := added.Payment.Destinations[0]
	if posted.Type != branta.SparkInvoice || posted.Value == invoice {
		t.Fatalf("%+v", posted)
	}

	match, err := svc.Verify(ctx, invoice, nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.SparkInvoice ||
		match.MatchedDestinations[0].Value != invoice {
		t.Fatalf("%+v %v", match, err)
	}
	// A different invoice is a different derived lookup, so it is unknown.
	miss, err := svc.Verify(ctx, other, nil)
	if err != nil || miss.Status != branta.VerifyUnknown {
		t.Fatalf("%+v %v", miss, err)
	}
}

func TestStagingADualTokenPaymentBindsOnlyTheScannedToken(t *testing.T) {
	skipLiveWrite(t)
	svc := service(branta.Staging)
	ctx := context.Background()
	usdt := depositFor(branta.UsdtEthereum)
	usdc := depositFor(branta.UsdcEthereum)

	added, err := svc.AddPayment(ctx, branta.NewPaymentBuilder().
		AddDestination(usdt, branta.UsdtEthereum).
		AddDestination(usdc, branta.UsdcEthereum).
		SetTTL(180).Build(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var encUsdt string
	for _, d := range added.Payment.Destinations {
		if d.Type == branta.UsdtEthereum {
			encUsdt = d.Value
		}
	}

	match, err := svc.Verify(ctx, transferURI(t, branta.UsdtEthereum, usdt, encUsdt, added.Secret), nil)
	if err != nil || match.Status != branta.VerifyMatch ||
		len(match.MatchedDestinations) != 1 || match.MatchedDestinations[0].Type != branta.UsdtEthereum {
		t.Fatalf("%+v %v", match, err)
	}
	for _, d := range match.Payments[0].Destinations {
		if d.Type == branta.UsdcEthereum && !d.IsEncrypted {
			t.Fatalf("usdc should stay encrypted: %+v", d)
		}
	}

	swapped, err := svc.Verify(ctx, transferURI(t, branta.UsdtEthereum, liveSwappedEvm, encUsdt, added.Secret), nil)
	if err != nil || swapped.Status != branta.VerifyTampered {
		t.Fatalf("swapped: %+v %v", swapped, err)
	}
}
