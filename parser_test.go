package branta

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestBitcoinURIWithoutQuery(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa")
	dest, _ := p.Destination()
	if dest != "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa" || p.DestinationType() != BitcoinAddress {
		t.Fatalf("%+v", p)
	}
	if p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" {
		t.Fatal("zk params")
	}
}

func TestBitcoinURIWithBrantaZkParams(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa?branta_id=abc%2Bdef%3D&branta_secret=1234")
	dest, _ := p.Destination()
	if dest != "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa" || p.DestinationType() != BitcoinAddress {
		t.Fatal("dest")
	}
	if p.OnChainEncryptionText != "abc+def=" || p.OnChainEncryptionSecret != "1234" || !p.IsOnChainZk() {
		t.Fatalf("text=%q secret=%q", p.OnChainEncryptionText, p.OnChainEncryptionSecret)
	}
}

func TestBitcoinURIWithLightningQueryParamPercentDecoded(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa?lightning=lnbc100n1ptest%3Dpadded")
	if len(p.Destinations) != 2 {
		t.Fatalf("len %d", len(p.Destinations))
	}
	if p.Destinations[1].Value != "lnbc100n1ptest=padded" || p.Destinations[1].Type != Bolt11 {
		t.Fatalf("%+v", p.Destinations[1])
	}
}

func TestPlainBitcoinAddress(t *testing.T) {
	p := NewQRParser("1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa")
	dest, _ := p.Destination()
	if dest != "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa" || p.DestinationType() != BitcoinAddress {
		t.Fatal("plain btc")
	}
}

func TestLightningURIBolt11(t *testing.T) {
	p := NewQRParser("lightning:lnbc100n1ptest")
	dest, _ := p.Destination()
	if dest != "lnbc100n1ptest" || p.DestinationType() != Bolt11 {
		t.Fatal("ln bolt11")
	}
}

func TestPlainBolt11(t *testing.T) {
	p := NewQRParser("lnbc100n1ptest")
	dest, _ := p.Destination()
	if dest != "lnbc100n1ptest" || p.DestinationType() != Bolt11 {
		t.Fatal("plain bolt11")
	}
}

func TestLightningURIBolt12IsUntyped(t *testing.T) {
	p := NewQRParser("lightning:lno1qcptest")
	dest, _ := p.Destination()
	if dest != "lno1qcptest" || p.DestinationType() != "" || !p.HasUnverifiableInstruction {
		t.Fatalf("%+v", p)
	}
}

func TestPlainBolt12HasNoType(t *testing.T) {
	p := NewQRParser("lno1qcptest")
	if p.DestinationType() != "" || p.HasUnverifiableInstruction {
		t.Fatalf("%+v", p)
	}
}

func TestLightningURILNURLIsUntyped(t *testing.T) {
	p := NewQRParser("lightning:LNURL1DP68GURN8GHJ")
	dest, _ := p.Destination()
	if dest != "LNURL1DP68GURN8GHJ" || p.DestinationType() != "" || !p.HasUnverifiableInstruction {
		t.Fatalf("%+v", p)
	}
}

func TestPlainLNURLHasNoType(t *testing.T) {
	p := NewQRParser("LNURL1DP68GURN8GHJ")
	if p.DestinationType() != "" {
		t.Fatal("plain lnurl")
	}
}

func TestPlainEthereumAddressHasNoType(t *testing.T) {
	p := NewQRParser("0x742d35Cc6634C0532925a3b844Bc454e4438f44e")
	dest, _ := p.Destination()
	if dest != "0x742d35Cc6634C0532925a3b844Bc454e4438f44e" || p.DestinationType() != "" {
		t.Fatal("eth")
	}
}

func TestPlainTronAddressHasNoType(t *testing.T) {
	p := NewQRParser("TJmUNSGV6b1CCVXN1KkABY49nUJGWDH3Hd")
	if p.DestinationType() != "" {
		t.Fatal("tron")
	}
}

func TestPlainArkAddress(t *testing.T) {
	p := NewQRParser("ark1qqjqtest")
	if p.DestinationType() != ArkAddress {
		t.Fatal("ark")
	}
}

func TestPlainSignetArkAddress(t *testing.T) {
	p := NewQRParser("tark1qqjqtest")
	if p.DestinationType() != ArkAddress {
		t.Fatal("tark")
	}
}

func TestPlainSilentPaymentSp1(t *testing.T) {
	p := NewQRParser("sp1qqwl5p9jhz0000h5zkvlf9gfqv9dl9qjp5ggq5x3fw")
	if p.DestinationType() != SilentPayment {
		t.Fatal("sp1")
	}
}

func TestPlainSilentPaymentTsp1(t *testing.T) {
	p := NewQRParser("tsp1qqwl5p9jhz0000h5zkvlf9gfqv9dl9qjp5ggq5x3fw")
	if p.DestinationType() != SilentPayment {
		t.Fatal("tsp1")
	}
}

func TestLnAddressHasNoType(t *testing.T) {
	p := NewQRParser("user@example.com")
	if p.DestinationType() != "" {
		t.Fatal("ln address")
	}
}

func TestTestnetAndRegtestAddressesAreBitcoin(t *testing.T) {
	if NewQRParser("tb1qshra2mlujc9wfscvn4d8aqpyqgxzl55853xg7s").DestinationType() != BitcoinAddress {
		t.Fatal("tb1")
	}
	if NewQRParser("bcrt1qexample").DestinationType() != BitcoinAddress {
		t.Fatal("bcrt1")
	}
}

func TestUnrecognizedPlainTextHasNoType(t *testing.T) {
	p := NewQRParser("not-any-known-format")
	dest, _ := p.Destination()
	if dest != "not-any-known-format" || p.DestinationType() != "" {
		t.Fatal("untyped")
	}
}

func TestWhitespaceIsTrimmed(t *testing.T) {
	p := NewQRParser("  lnbc100n1ptest  ")
	dest, _ := p.Destination()
	if dest != "lnbc100n1ptest" || p.DestinationType() != Bolt11 {
		t.Fatal("trim")
	}
}

func TestCombinedBitcoinAndLightningQRWithEmptyFirstQuerySegment(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa?&lightning=lnbc100n1ptest")
	if len(p.Destinations) != 2 {
		t.Fatalf("len %d", len(p.Destinations))
	}
	dest, _ := p.Destination()
	if dest != "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa" || p.DestinationType() != BitcoinAddress {
		t.Fatal("primary")
	}
	if p.Destinations[1].Value != "lnbc100n1ptest" || p.Destinations[1].Type != Bolt11 {
		t.Fatal("lightning")
	}
	if p.IsOnChainZk() {
		t.Fatal("not zk")
	}
}

func TestCombinedBitcoinLightningAndArkQR(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa?&lightning=lnbc100n1ptest&ark=ark100testaddress")
	if len(p.Destinations) != 3 {
		t.Fatalf("len %d", len(p.Destinations))
	}
	if p.Destinations[1].Value != "lnbc100n1ptest" || p.Destinations[1].Type != Bolt11 {
		t.Fatal("ln")
	}
	if p.Destinations[2].Value != "ark100testaddress" || p.Destinations[2].Type != ArkAddress {
		t.Fatal("ark")
	}
}

func TestCombinedBitcoinAndSilentPaymentQR(t *testing.T) {
	p := NewQRParser("bitcoin:1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa?silent_payment=sp1qqwl5p9jhz0000h5zkvlf9gfqv9dl9qjp5ggq5x3fw")
	if len(p.Destinations) != 2 {
		t.Fatalf("len %d", len(p.Destinations))
	}
	if p.Destinations[1].Type != SilentPayment {
		t.Fatal("sp")
	}
}

func TestOtherURISchemeFallsBackToWholeTextUntyped(t *testing.T) {
	p := NewQRParser("http://example.com/pay?amount=1")
	dest, _ := p.Destination()
	if dest != "http://example.com/pay?amount=1" || p.DestinationType() != "" {
		t.Fatal("http fallback")
	}
}

func TestEmptyInputDoesNotPanic(t *testing.T) {
	p := NewQRParser("")
	if p.DestinationType() != "" || p.IsOnChainZk() {
		t.Fatal("empty")
	}
}

func TestBip321BcAndTbAreOnChainAddresses(t *testing.T) {
	p := NewQRParser("bitcoin:?bc=bc1qmerchant&tb=tb1qtest")
	if len(p.Destinations) != 3 {
		t.Fatalf("len %d", len(p.Destinations))
	}
	if p.Destinations[0].Value != "" || p.Destinations[1].Value != "bc1qmerchant" || p.Destinations[2].Value != "tb1qtest" {
		t.Fatalf("%+v", p.Destinations)
	}
	if p.Destinations[1].Type != BitcoinAddress || p.Destinations[2].Type != BitcoinAddress {
		t.Fatalf("%+v", p.Destinations)
	}
	if p.HasUnverifiableInstruction {
		t.Fatal("bc/tb are verifiable")
	}
}

func TestSpParamAddsSilentPayment(t *testing.T) {
	p := NewQRParser("bitcoin:bc1qmerchant?sp=sp1qqexample")
	if len(p.Destinations) != 2 || p.Destinations[1].Value != "sp1qqexample" || p.Destinations[1].Type != SilentPayment {
		t.Fatalf("%+v", p.Destinations)
	}
	if p.HasUnverifiableInstruction {
		t.Fatal("sp is hash-zk")
	}
}

func TestLnoAndPayAreUnverifiable(t *testing.T) {
	lno := NewQRParser("bitcoin:bc1qmerchant?lno=lno1qqexample")
	if len(lno.Destinations) != 1 || lno.Destinations[0].Value != "bc1qmerchant" {
		t.Fatalf("%+v", lno.Destinations)
	}
	if !lno.HasUnverifiableInstruction {
		t.Fatal("lno")
	}

	pay := NewQRParser("bitcoin:bc1qmerchant?pay=bitcoin:bc1qother")
	if !pay.HasUnverifiableInstruction {
		t.Fatal("pay")
	}
	if len(pay.Destinations) != 1 || pay.Destinations[0].Value != "bc1qmerchant" {
		t.Fatalf("%+v", pay.Destinations)
	}
}

const (
	baseUsdcContract = "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"
	erc681Deposit    = "0x1111111111111111111111111111111111111111"
)

func TestERC681TransferBindsTheDepositAndOneToken(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit +
		"&uint256=1000000&branta_id=abc%2Bdef%3D&branta_secret=1234")
	dest, ok := p.Destination()
	if !ok || dest != erc681Deposit {
		t.Fatal(dest)
	}
	if p.DestinationType() != UsdcBase || len(p.Destinations) != 1 || !p.Destinations[0].SecretKey {
		t.Fatalf("%+v", p.Destinations)
	}
	if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != UsdcBase {
		t.Fatalf("%v", p.ExpectedSecretKeyTypes)
	}
	if p.OnChainEncryptionText != "abc+def=" || p.OnChainEncryptionSecret != "1234" {
		t.Fatal(p.OnChainEncryptionText, p.OnChainEncryptionSecret)
	}
}

func TestEveryRailBindsTheDepositAndOneType(t *testing.T) {
	for _, rail := range evmTokenRails {
		p := NewQRParser("ethereum:" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10) +
			"/transfer?address=" + erc681Deposit + "&branta_id=a&branta_secret=b")
		dest, _ := p.Destination()
		if dest != erc681Deposit || p.DestinationType() != rail.destType ||
			len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != rail.destType {
			t.Fatalf("%s: %+v", rail.destType, p)
		}
	}
}

func TestERC681ContractMatchesCaseInsensitively(t *testing.T) {
	p := NewQRParser("ethereum:" + strings.ToLower(baseUsdcContract) + "@8453/transfer?address=" + erc681Deposit)
	if p.DestinationType() != UsdcBase {
		t.Fatalf("%+v", p)
	}
}

func TestERC681Uint256IsNotPartOfTheBinding(t *testing.T) {
	for _, amount := range []string{"1", "50000000", "999999999999999999999"} {
		p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit + "&uint256=" + amount)
		dest, _ := p.Destination()
		if dest != erc681Deposit || p.DestinationType() != UsdcBase {
			t.Fatalf("%s: %+v", amount, p)
		}
	}
}

func TestERC681ToleratesOneLeadingSlashAndAnUpperCaseScheme(t *testing.T) {
	for _, qr := range []string{
		"ethereum:/" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit,
		"ETHEREUM:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit,
	} {
		if NewQRParser(qr).DestinationType() != UsdcBase {
			t.Fatal(qr)
		}
	}
}

func TestERC681AcceptsAnUpperCase0XDepositPrefix(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=0X" + erc681Deposit[2:])
	if p.DestinationType() != UsdcBase {
		t.Fatalf("%+v", p)
	}
}

func TestERC681FirstAddressParamWins(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit +
		"&address=0x" + strings.Repeat("f", 40))
	if dest, _ := p.Destination(); dest != erc681Deposit {
		t.Fatal(dest)
	}
}

func TestERC681PercentEncodedAmpersandStaysInsideBrantaID(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit +
		"&branta_id=a%26b&branta_secret=s")
	if p.OnChainEncryptionText != "a&b" || p.OnChainEncryptionSecret != "s" {
		t.Fatal(p.OnChainEncryptionText, p.OnChainEncryptionSecret)
	}
}

func TestERC681ParamsInTheFragmentAreNotRead(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit +
		"#&branta_id=abc&branta_secret=1234")
	if p.DestinationType() != UsdcBase || p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
}

func TestERC681QueryAfterAFragmentIsNotRead(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer#x?address=" + erc681Deposit +
		"&branta_id=a&branta_secret=b")
	if p.DestinationType() != "" || p.OnChainEncryptionText != "" || len(p.ExpectedSecretKeyTypes) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestERC681FragmentAfterTheQueryIsDropped(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@8453/transfer?address=" + erc681Deposit +
		"&branta_id=a&branta_secret=b#address=0x2")
	dest, _ := p.Destination()
	if dest != erc681Deposit || p.OnChainEncryptionText != "a" || p.OnChainEncryptionSecret != "b" {
		t.Fatalf("%+v", p)
	}
}

func TestBitcoinFragmentDoesNotBleedIntoTheQuery(t *testing.T) {
	if p := NewQRParser("bitcoin:bc1qtest#x?branta_id=a&branta_secret=b"); p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
	if p := NewQRParser("bitcoin:bc1qtest?branta_id=a&branta_secret=b#frag"); p.OnChainEncryptionSecret != "b" {
		t.Fatalf("%+v", p)
	}
}

func TestERC681ChainIDBeyond15DigitsIsUntyped(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@" + strings.Repeat("9", 5000) +
		"/transfer?address=" + erc681Deposit)
	if p.DestinationType() != "" {
		t.Fatal("expected untyped")
	}
}

func TestERC681LeadingZeroChainIDStillSelectsTheRail(t *testing.T) {
	p := NewQRParser("ethereum:" + baseUsdcContract + "@" + strings.Repeat("0", 4500) +
		"8453/transfer?address=" + erc681Deposit)
	if p.DestinationType() != UsdcBase {
		t.Fatalf("%+v", p)
	}
}

func TestIncompleteERC681FormsDoNotBind(t *testing.T) {
	tail := "?address=" + erc681Deposit + "&branta_id=abc&branta_secret=1234"
	forms := []string{
		// No chain id.
		"ethereum:" + baseUsdcContract + "/transfer" + tail,
		// Payment-request prefix and ENS-style forms.
		"ethereum:pay-" + baseUsdcContract + "@8453/transfer" + tail,
		"ethereum:vitalik.eth@8453/transfer" + tail,
		// // makes the contract an authority, not a path.
		"ethereum://" + baseUsdcContract + "@8453/transfer" + tail,
		// Only transfer is a payment. approve and transferFrom are not.
		"ethereum:" + baseUsdcContract + "@8453/approve" + tail,
		"ethereum:" + baseUsdcContract + "@8453/transferFrom" + tail,
		// Path parameters after the function name.
		"ethereum:" + baseUsdcContract + "@8453/transfer;x=1" + tail,
		// Chain id forms that are not plain digits.
		"ethereum:" + baseUsdcContract + "@0x2105/transfer" + tail,
		"ethereum:" + baseUsdcContract + "@-8453/transfer" + tail,
		"ethereum:" + baseUsdcContract + "@+8453/transfer" + tail,
		"ethereum:" + baseUsdcContract + "@/transfer" + tail,
		// No address, a truncated address, or an ENS recipient.
		"ethereum:" + baseUsdcContract + "@8453/transfer?branta_id=abc&branta_secret=1234",
		"ethereum:" + baseUsdcContract + "@8453/transfer?address=0x1234&branta_id=abc&branta_secret=1234",
		"ethereum:" + baseUsdcContract + "@8453/transfer?address=vitalik.eth&branta_id=abc&branta_secret=1234",
	}
	for _, qr := range forms {
		p := NewQRParser(qr)
		if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 ||
			p.OnChainEncryptionText != "" || p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestUnknownContractAndWrongChainDoNotBind(t *testing.T) {
	for _, qr := range []string{
		"ethereum:0x" + strings.Repeat("2", 40) + "@8453/transfer?address=" + erc681Deposit + "&branta_id=a&branta_secret=b",
		"ethereum:" + baseUsdcContract + "@1/transfer?address=" + erc681Deposit + "&branta_id=a&branta_secret=b",
	} {
		p := NewQRParser(qr)
		if p.DestinationType() != "" || p.OnChainEncryptionText != "" {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestUnparseableAuthorityIsAnUntypedDestination(t *testing.T) {
	p := NewQRParser("ethereum://[bad/transfer")
	if dest, _ := p.Destination(); dest != "ethereum://[bad/transfer" || p.DestinationType() != "" {
		t.Fatalf("%+v", p)
	}
	// Other schemes never fail either. They carry no Branta params.
	if NewQRParser("bitcoin://[bad").OnChainEncryptionText != "" {
		t.Fatal("bitcoin")
	}
}

const (
	solanaUsdcMint  = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	solanaUsdtMint  = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
	solanaRecipient = "DcMXDhhFJnoutz8oisA9XKUZRAarDVDqtpGjAcjxcQYL"
)

func TestSolanaPayTransferBindsTheRecipientAndOneToken(t *testing.T) {
	for _, tc := range []struct {
		mint     string
		destType DestinationType
	}{{solanaUsdcMint, UsdcSolana}, {solanaUsdtMint, UsdtSolana}} {
		p := NewQRParser("solana:" + solanaRecipient + "?spl-token=" + tc.mint +
			"&amount=1.5&branta_id=abc%2Bdef%3D&branta_secret=1234")
		dest, ok := p.Destination()
		if !ok || dest != solanaRecipient {
			t.Fatal(dest)
		}
		if p.DestinationType() != tc.destType || len(p.Destinations) != 1 || !p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", tc.destType, p.Destinations)
		}
		if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != tc.destType {
			t.Fatalf("%v", p.ExpectedSecretKeyTypes)
		}
		if p.OnChainEncryptionText != "abc+def=" || p.OnChainEncryptionSecret != "1234" || p.HasUnverifiableInstruction {
			t.Fatalf("%+v", p)
		}
	}
}

func TestEverySolanaRailBindsTheRecipientAndOneType(t *testing.T) {
	for _, rail := range solanaTokenRails {
		p := NewQRParser("solana:" + solanaRecipient + "?spl-token=" + rail.mint + "&branta_id=a&branta_secret=b")
		dest, _ := p.Destination()
		if dest != solanaRecipient || p.DestinationType() != rail.destType ||
			len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != rail.destType {
			t.Fatalf("%s: %+v", rail.destType, p)
		}
	}
}

func TestSolanaPayAmountIsNotPartOfTheBinding(t *testing.T) {
	for _, amount := range []string{"1", "0.000001", "999999999999999999999"} {
		p := NewQRParser("solana:" + solanaRecipient + "?spl-token=" + solanaUsdcMint + "&amount=" + amount)
		dest, _ := p.Destination()
		if dest != solanaRecipient || p.DestinationType() != UsdcSolana || len(p.Destinations) != 1 {
			t.Fatalf("%s: %+v", amount, p)
		}
	}
}

func TestSolanaPaySchemeAndKeysAreCaseInsensitiveButValuesAreNot(t *testing.T) {
	for _, qr := range []string{
		"SOLANA:" + solanaRecipient + "?spl-token=" + solanaUsdcMint + "&branta_id=Abc&branta_secret=Sec",
		"Solana:" + solanaRecipient + "?SPL-TOKEN=" + solanaUsdcMint + "&Branta_Id=Abc&BRANTA_SECRET=Sec",
	} {
		p := NewQRParser(qr)
		if p.DestinationType() != UsdcSolana || p.OnChainEncryptionText != "Abc" || p.OnChainEncryptionSecret != "Sec" {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestSolanaPayFirstRepeatedKeyWins(t *testing.T) {
	p := NewQRParser("solana:" + solanaRecipient + "?spl-token=" + solanaUsdtMint + "&spl-token=" + solanaUsdcMint +
		"&branta_id=first&branta_id=second&SPL-TOKEN=" + solanaUsdcMint)
	if p.DestinationType() != UsdtSolana || p.OnChainEncryptionText != "first" {
		t.Fatalf("%+v", p)
	}
	// An unlisted first mint is not rescued by a listed second one.
	p = NewQRParser("solana:" + solanaRecipient + "?spl-token=So11111111111111111111111111111111111111112&spl-token=" +
		solanaUsdcMint + "&branta_id=a&branta_secret=b")
	if p.DestinationType() != "" || p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
}

func TestSolanaPayParamsInTheFragmentAreNotRead(t *testing.T) {
	p := NewQRParser("solana:" + solanaRecipient + "?spl-token=" + solanaUsdcMint + "#&branta_id=abc&branta_secret=1234")
	if p.DestinationType() != UsdcSolana || p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
	// A "?" inside the fragment is not a query, and "#" ends the recipient.
	p = NewQRParser("solana:" + solanaRecipient + "#x?spl-token=" + solanaUsdcMint + "&branta_id=a&branta_secret=b")
	if p.DestinationType() != "" || p.OnChainEncryptionText != "" || len(p.ExpectedSecretKeyTypes) != 0 {
		t.Fatalf("%+v", p)
	}
	p = NewQRParser("solana:" + solanaRecipient + "?spl-token=" + solanaUsdcMint + "&branta_id=a&branta_secret=b#spl-token=x")
	if p.DestinationType() != UsdcSolana || p.OnChainEncryptionText != "a" || p.OnChainEncryptionSecret != "b" {
		t.Fatalf("%+v", p)
	}
}

func TestSolanaPayFormsThatBindNothing(t *testing.T) {
	tail := "&amount=1&branta_id=abc&branta_secret=1234"
	forms := []string{
		// Native SOL has no spl-token.
		"solana:" + solanaRecipient + "?amount=1&branta_id=abc&branta_secret=1234",
		"solana:" + solanaRecipient + "?spl-token=" + tail,
		// Unlisted mint (wrapped SOL), and a listed mint in the wrong case.
		"solana:" + solanaRecipient + "?spl-token=So11111111111111111111111111111111111111112" + tail,
		"solana:" + solanaRecipient + "?spl-token=" + strings.ToLower(solanaUsdcMint) + tail,
		"solana:" + solanaRecipient + "?spl-token=" + strings.ToUpper(solanaUsdtMint) + tail,
		// Transaction-request URL.
		"solana:https://example.com/pay?spl-token=" + solanaUsdcMint + tail,
		"solana:https%3A%2F%2Fexample.com%2Fpay?spl-token=" + solanaUsdcMint + tail,
		// No or empty recipient.
		"solana:?spl-token=" + solanaUsdcMint + tail,
		"solana:",
		// A leading slash or // is not the documented shape.
		"solana:/" + solanaRecipient + "?spl-token=" + solanaUsdcMint + tail,
		"solana://" + solanaRecipient + "?spl-token=" + solanaUsdcMint + tail,
		// Length outside 32 to 44.
		"solana:" + solanaRecipient[:31] + "?spl-token=" + solanaUsdcMint + tail,
		"solana:" + solanaRecipient + "DcMXDhhFJnoutz8o?spl-token=" + solanaUsdcMint + tail,
		// Characters outside base58: 0, O, I, l.
		"solana:0" + solanaRecipient[1:] + "?spl-token=" + solanaUsdcMint + tail,
		"solana:O" + solanaRecipient[1:] + "?spl-token=" + solanaUsdcMint + tail,
		"solana:I" + solanaRecipient[1:] + "?spl-token=" + solanaUsdcMint + tail,
		"solana:l" + solanaRecipient[1:] + "?spl-token=" + solanaUsdcMint + tail,
		// The path is not percent-decoded.
		"solana:%44" + solanaRecipient[3:] + "?spl-token=" + solanaUsdcMint + tail,
		// Wrong scheme.
		"sol:" + solanaRecipient + "?spl-token=" + solanaUsdcMint + tail,
	}
	for _, qr := range forms {
		p := NewQRParser(qr)
		if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 ||
			p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" ||
			len(p.Destinations) != 1 || p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestSolanaPayRecipientLengthBounds(t *testing.T) {
	const tail = "?spl-token=" + solanaUsdcMint + "&branta_id=a&branta_secret=b"
	for _, length := range []int{32, 44} {
		recipient := strings.Repeat("A", length)
		p := NewQRParser("solana:" + recipient + tail)
		if dest, _ := p.Destination(); dest != recipient || p.DestinationType() != UsdcSolana {
			t.Fatalf("%d: %+v", length, p)
		}
	}
	for _, length := range []int{31, 45} {
		if p := NewQRParser("solana:" + strings.Repeat("A", length) + tail); p.DestinationType() != "" {
			t.Fatalf("%d: %+v", length, p)
		}
	}
}

func TestUnparseableSolanaAuthorityIsAnUntypedDestination(t *testing.T) {
	p := NewQRParser("solana://[bad/transfer")
	if dest, _ := p.Destination(); dest != "solana://[bad/transfer" || p.DestinationType() != "" {
		t.Fatalf("%+v", p)
	}
}

func TestRemovedChainSchemesDoNotBind(t *testing.T) {
	for _, scheme := range []string{"pol", "eth", "bsc", "ton", "sol"} {
		text := scheme + ":0x278297528c32eCa01295B0d2135984d3442ec963?value=50&branta_id=abc&branta_secret=1234"
		p := NewQRParser(text)
		dest, _ := p.Destination()
		if dest != text || p.DestinationType() != "" || p.Destinations[0].SecretKey ||
			len(p.ExpectedSecretKeyTypes) != 0 || p.IsOnChainZk() {
			t.Fatalf("%s: %+v", scheme, p)
		}
	}
}

func TestBitcoinUriExpectsBitcoinSecretKeyFamily(t *testing.T) {
	p := NewQRParser("bitcoin:" + "bc1qmerchant" + "?branta_id=enc&branta_secret=sec")
	if !p.Destinations[0].SecretKey {
		t.Fatal("secret key")
	}
	if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != BitcoinAddress {
		t.Fatalf("%v", p.ExpectedSecretKeyTypes)
	}
}

func TestBolt12AndLnurlAreUnverifiable(t *testing.T) {
	for _, qr := range []string{
		"lightning:lno1qqexample",
		"lightning:lnurl1qqexample",
		"bitcoin:bc1qmerchant?bolt12=lno1qqexample",
	} {
		if !NewQRParser(qr).HasUnverifiableInstruction {
			t.Fatalf("expected unverifiable: %s", qr)
		}
	}
}

func TestControlCharInSchemeTypesBitcoinAddress(t *testing.T) {
	for _, prefix := range []string{"bitcoi\tn:", "bitcoi\nn:", "bitcoi\rn:", "\x01bitcoin:"} {
		p := NewQRParser(prefix + "1attackeraddr?branta_id=ID1&branta_secret=SEC1")
		dest, _ := p.Destination()
		if !p.IsOnChainZk() || dest != "1attackeraddr" || p.DestinationType() != BitcoinAddress {
			t.Fatalf("prefix %q: %+v", prefix, p)
		}
		if p.OnChainEncryptionText != "ID1" || p.OnChainEncryptionSecret != "SEC1" {
			t.Fatalf("prefix %q: text=%q secret=%q", prefix, p.OnChainEncryptionText, p.OnChainEncryptionSecret)
		}
	}
}

func TestTabInsideAddressUsesTheAddressAUrlParserWouldPay(t *testing.T) {
	p := NewQRParser("bitcoin:1attac\tkeraddr?branta_id=ID1&branta_secret=SEC1")
	dest, _ := p.Destination()
	if dest != "1attackeraddr" || p.DestinationType() != BitcoinAddress {
		t.Fatalf("%+v", p)
	}
}

func TestTabInsideLightningSchemeStillTypesBolt11(t *testing.T) {
	p := NewQRParser("lightnin\tg:lnbc100n1ptest")
	dest, _ := p.Destination()
	if dest != "lnbc100n1ptest" || p.DestinationType() != Bolt11 {
		t.Fatalf("%+v", p)
	}
}

func TestDuplicateQueryKeyKeepsTheFirstValue(t *testing.T) {
	p := NewQRParser("bitcoin:1attackeraddr?branta_id=ID1&branta_secret=SEC1&branta_secret=ATTACKER")
	if p.OnChainEncryptionText != "ID1" || p.OnChainEncryptionSecret != "SEC1" {
		t.Fatalf("text=%q secret=%q", p.OnChainEncryptionText, p.OnChainEncryptionSecret)
	}
}

func TestDerivedKeyAndBitcoinInstructionsAreVerifiable(t *testing.T) {
	for _, qr := range []string{
		"bitcoin:bc1qmerchant",
		"lightning:lnbc100n1ptest",
		"bitcoin:bc1qmerchant?lightning=lnbc100n1ptest&ark=ark1qq",
		"bitcoin:?bc=bc1qmerchant",
		"lnbc100n1ptest",
		"lno1plainTextNotUri",
	} {
		if NewQRParser(qr).HasUnverifiableInstruction {
			t.Fatalf("expected verifiable: %s", qr)
		}
	}
}

const (
	tronUsdtContract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	tronRecipient    = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"
)

func TestTronTransferBindsTheRecipientAndOneType(t *testing.T) {
	for _, rail := range tronTokenRails {
		p := NewQRParser("tron:" + tronRecipient + "?token=" + rail.contract +
			"&amount=50.0&branta_id=abc%2Bdef%3D&branta_secret=sec")
		dest, ok := p.Destination()
		if !ok || dest != tronRecipient {
			t.Fatal(dest)
		}
		if p.DestinationType() != rail.destType || len(p.Destinations) != 1 || !p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", rail.destType, p.Destinations)
		}
		if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != rail.destType {
			t.Fatalf("%v", p.ExpectedSecretKeyTypes)
		}
		if p.OnChainEncryptionText != "abc+def=" || p.OnChainEncryptionSecret != "sec" || p.HasUnverifiableInstruction {
			t.Fatalf("%+v", p)
		}
	}
}

func TestTronKeepsRecipientCaseFirstRepeatedKeyWinsAndFragmentIsNotRead(t *testing.T) {
	p := NewQRParser("TRON:" + tronRecipient + "?TOKEN=" + tronUsdtContract + "&token=" + tronRecipient +
		"&branta_id=id&branta_id=second&branta_secret=sec#token=" + tronRecipient + "&branta_id=frag")
	dest, _ := p.Destination()
	if dest != tronRecipient || p.DestinationType() != UsdtTron || p.OnChainEncryptionText != "id" || p.OnChainEncryptionSecret != "sec" {
		t.Fatalf("%+v", p)
	}
	// Params that only appear in the fragment are not read.
	p = NewQRParser("tron:" + tronRecipient + "?token=" + tronUsdtContract + "#&branta_id=abc&branta_secret=1234")
	if p.DestinationType() != UsdtTron || p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
	// A "?" inside the fragment is not a query, and "#" ends the recipient.
	p = NewQRParser("tron:" + tronRecipient + "#x?token=" + tronUsdtContract + "&branta_id=a&branta_secret=b")
	if p.DestinationType() != "" || p.OnChainEncryptionText != "" || len(p.ExpectedSecretKeyTypes) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestTronFormsThatBindNothing(t *testing.T) {
	tail := "&branta_id=abc&branta_secret=1234"
	withToken := "?token=" + tronUsdtContract + tail
	forms := []string{
		// Native TRX has no token.
		"tron:" + tronRecipient + "?amount=50.0" + tail,
		"tron:" + tronRecipient + "?token=" + tail,
		// Unlisted contract, and a listed contract in the wrong case.
		"tron:" + tronRecipient + "?token=" + tronRecipient + tail,
		"tron:" + tronRecipient + "?token=" + strings.ToLower(tronUsdtContract) + tail,
		"tron:" + tronRecipient + "?token=" + strings.ToUpper(tronUsdtContract) + tail,
		// URL recipient, short recipient, no recipient.
		"tron:https://example.com/pay" + withToken,
		"tron:short" + withToken,
		"tron:" + withToken,
		"tron:",
		// Missing the first character, wrong first character.
		"tron:" + tronRecipient[1:] + withToken,
		"tron:B" + tronRecipient[1:] + withToken,
		// One character too many, and characters outside base58: 0, O, I, l.
		"tron:" + tronRecipient + "A" + withToken,
		"tron:T0" + tronRecipient[2:] + withToken,
		"tron:TO" + tronRecipient[2:] + withToken,
		"tron:TI" + tronRecipient[2:] + withToken,
		"tron:Tl" + tronRecipient[2:] + withToken,
		// Not the documented path shape, and no percent-decoding.
		"tron:/" + tronRecipient + withToken,
		"tron://" + tronRecipient + withToken,
		"tron:%54" + tronRecipient[1:] + withToken,
		"tron:" + tronRecipient + "/" + withToken,
		// Wrong scheme.
		"trx:" + tronRecipient + withToken,
	}
	for _, qr := range forms {
		p := NewQRParser(qr)
		if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 ||
			p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" ||
			len(p.Destinations) != 1 || p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestTronDropsTabLineFeedAndCarriageReturnBeforeTyping(t *testing.T) {
	p := NewQRParser("\x01 tr\ton:" + tronRecipient[:10] + "\r\n" + tronRecipient[10:] + "?token=" + tronUsdtContract + "&branta_id=a&branta_secret=b\x02")
	if dest, _ := p.Destination(); dest != tronRecipient || p.DestinationType() != UsdtTron {
		t.Fatalf("%+v", p)
	}
}

const (
	tonUsdtMaster = "EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs"
	tonRecipient  = "UQDYzZmfsrGzhObKJUw4gzdeIxEai3jAFbiGKGwxvxHinf4K"
)

func TestTonTransferBindsTheRecipientAndOneType(t *testing.T) {
	for _, rail := range tonTokenRails {
		p := NewQRParser("ton://transfer/" + tonRecipient + "?jetton=" + rail.master +
			"&amount=5000&text=hello&branta_id=abc%2Bdef%3D&branta_secret=sec")
		dest, ok := p.Destination()
		if !ok || dest != tonRecipient {
			t.Fatal(dest)
		}
		if p.DestinationType() != rail.destType || len(p.Destinations) != 1 || !p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", rail.destType, p.Destinations)
		}
		if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != rail.destType {
			t.Fatalf("%v", p.ExpectedSecretKeyTypes)
		}
		if p.OnChainEncryptionText != "abc+def=" || p.OnChainEncryptionSecret != "sec" || p.HasUnverifiableInstruction {
			t.Fatalf("%+v", p)
		}
	}
}

func TestTonKeepsRecipientCaseFirstRepeatedKeyWinsAndFragmentIsNotRead(t *testing.T) {
	p := NewQRParser("TON://transfer/" + tonRecipient + "?JETTON=" + tonUsdtMaster + "&jetton=" + tonRecipient +
		"&branta_id=id&branta_id=second&branta_secret=sec#jetton=" + tonRecipient + "&branta_id=frag")
	dest, _ := p.Destination()
	if dest != tonRecipient || p.DestinationType() != UsdtTon || p.OnChainEncryptionText != "id" || p.OnChainEncryptionSecret != "sec" {
		t.Fatalf("%+v", p)
	}
	// Params that only appear in the fragment are not read.
	p = NewQRParser("ton://transfer/" + tonRecipient + "?jetton=" + tonUsdtMaster + "#&branta_id=abc&branta_secret=1234")
	if p.DestinationType() != UsdtTon || p.OnChainEncryptionText != "" {
		t.Fatalf("%+v", p)
	}
	// A "?" inside the fragment is not a query, and "#" ends the recipient.
	p = NewQRParser("ton://transfer/" + tonRecipient + "#x?jetton=" + tonUsdtMaster + "&branta_id=a&branta_secret=b")
	if p.DestinationType() != "" || p.OnChainEncryptionText != "" || len(p.ExpectedSecretKeyTypes) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestTonIgnoresTextBinAndExp(t *testing.T) {
	p := NewQRParser("ton://transfer/" + tonRecipient + "?jetton=" + tonUsdtMaster +
		"&amount=1&text=x&bin=te6cc&exp=1900000000&branta_id=id&branta_secret=sec")
	dest, _ := p.Destination()
	if dest != tonRecipient || p.DestinationType() != UsdtTon || len(p.Destinations) != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestTonFormsThatBindNothing(t *testing.T) {
	tail := "&branta_id=abc&branta_secret=1234"
	withJetton := "?jetton=" + tonUsdtMaster + tail
	forms := []string{
		// Native Toncoin has no jetton.
		"ton://transfer/" + tonRecipient + "?amount=5000" + tail,
		"ton://transfer/" + tonRecipient + "?jetton=" + tail,
		// Unlisted master, and a listed master in the wrong case.
		"ton://transfer/" + tonRecipient + "?jetton=" + tonRecipient + tail,
		"ton://transfer/" + tonRecipient + "?jetton=" + strings.ToLower(tonUsdtMaster) + tail,
		"ton://transfer/" + tonRecipient + "?jetton=" + strings.ToUpper(tonUsdtMaster) + tail,
		// One character short, one too many, and no recipient.
		"ton://transfer/" + tonRecipient[1:] + withJetton,
		"ton://transfer/" + tonRecipient + "A" + withJetton,
		"ton://transfer/" + withJetton,
		// Raw form, percent-encoding, and characters outside base64url.
		"ton://transfer/0:83dfd552e63729b472fcbcc8c45ebcc6691702558b68ec7527e1ba403a0f31a8" + withJetton,
		"ton://transfer/%55" + tonRecipient[1:] + withJetton,
		"ton://transfer/+" + tonRecipient[1:] + withJetton,
		"ton://transfer/=" + tonRecipient[1:] + withJetton,
		// Not the documented path shape.
		"ton://transfer/" + tonRecipient + "/" + withJetton,
		"ton://transfer//" + tonRecipient + withJetton,
		"ton://transfer/" + tonRecipient + "/extra" + withJetton,
		"ton:///transfer/" + tonRecipient + withJetton,
		"ton:/transfer/" + tonRecipient + withJetton,
		// Wrong host, userinfo, port, and host case.
		"ton://send/" + tonRecipient + withJetton,
		"ton://Transfer/" + tonRecipient + withJetton,
		"ton://TRANSFER/" + tonRecipient + withJetton,
		"ton://user@transfer/" + tonRecipient + withJetton,
		"ton://transfer:80/" + tonRecipient + withJetton,
		"ton://transfer.example.com/" + tonRecipient + withJetton,
		// The legacy and other shapes without //transfer/.
		"ton:" + tonRecipient + withJetton,
		"ton:transfer/" + tonRecipient + withJetton,
		"ton://" + tonRecipient + withJetton,
		"ton:",
		"ton://transfer",
		// Wrong scheme.
		"tonkeeper://transfer/" + tonRecipient + withJetton,
	}
	for _, qr := range forms {
		p := NewQRParser(qr)
		if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 ||
			p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" ||
			len(p.Destinations) != 1 || p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestTonDoesNotBindUserinfoPortHostCaseOrDotSegments(t *testing.T) {
	const other = "EQDtFpEwcFAEcRe5mLVh2N6C0y-_tur3BYOM93pEZPw390by"
	tail := "?jetton=" + tonUsdtMaster + "&branta_id=abc&branta_secret=1234"

	// Positive control: the plain form binds usdt_ton to the recipient.
	p := NewQRParser("ton://transfer/" + tonRecipient + tail)
	if dest, ok := p.Destination(); !ok || dest != tonRecipient || p.DestinationType() != UsdtTon ||
		len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != UsdtTon ||
		p.OnChainEncryptionText != "abc" || p.OnChainEncryptionSecret != "1234" {
		t.Fatalf("control: %+v", p)
	}

	forms := []string{
		"ton://x@transfer/" + tonRecipient,
		"ton://" + other + "@transfer/" + tonRecipient,
		"ton://transfer@transfer/" + tonRecipient,
		"ton://transfer:80/" + tonRecipient,
		"ton://transfer:/" + tonRecipient,
		"ton://TRANSFER/" + tonRecipient,
		"ton://transfer/" + other + "/../" + tonRecipient,
		"ton://transfer/./" + tonRecipient,
		"ton://transfer/%45" + tonRecipient[1:],
	}
	for _, form := range forms {
		qr := form + tail
		p := NewQRParser(qr)
		if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 ||
			p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" ||
			len(p.Destinations) != 1 || p.Destinations[0].SecretKey {
			t.Fatalf("%s: %+v", qr, p)
		}
	}
}

func TestTonDropsTabLineFeedAndCarriageReturnBeforeTyping(t *testing.T) {
	p := NewQRParser("\x01 to\tn://transfer/" + tonRecipient[:10] + "\r\n" + tonRecipient[10:] + "?jetton=" + tonUsdtMaster + "&branta_id=a&branta_secret=b\x02")
	if dest, _ := p.Destination(); dest != tonRecipient || p.DestinationType() != UsdtTon {
		t.Fatalf("%+v", p)
	}
}

// ---- Native ETH

const (
	nativeEthTestAddr = "0x278297528c32eCa01295B0d2135984d3442ec963"
	nativeEthFixture  = "testdata/native-eth-uris.json"
)

type nativeEthVector struct {
	Name    string  `json:"name"`
	URI     string  `json:"uri"`
	Bound   bool    `json:"bound"`
	Address string  `json:"address"`
	ID      *string `json:"id"`
	Secret  *string `json:"secret"`
}

// loadNativeEthVectors reads the vector list shared by every Branta SDK. Each SDK
// keeps a copy and must agree on every vector.
func loadNativeEthVectors(t *testing.T) []nativeEthVector {
	t.Helper()
	raw, err := os.ReadFile(nativeEthFixture)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []nativeEthVector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	return file.Vectors
}

func TestNativeEthVectors(t *testing.T) {
	bound, notBound := 0, 0
	for _, vector := range loadNativeEthVectors(t) {
		vector := vector
		if vector.Bound {
			bound++
			t.Run("bound/"+vector.Name, func(t *testing.T) {
				p := NewQRParser(vector.URI)
				if len(p.Destinations) != 1 {
					t.Fatalf("%+v", p.Destinations)
				}
				want := QRDestination{Value: vector.Address, Type: EthEthereum, SecretKey: true}
				if p.Destinations[0] != want {
					t.Fatalf("want %+v got %+v", want, p.Destinations[0])
				}
				if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != EthEthereum {
					t.Fatalf("%v", p.ExpectedSecretKeyTypes)
				}
				wantID, wantSecret := "", ""
				if vector.ID != nil {
					wantID = *vector.ID
				}
				if vector.Secret != nil {
					wantSecret = *vector.Secret
				}
				if p.OnChainEncryptionText != wantID || p.OnChainEncryptionSecret != wantSecret {
					t.Fatalf("id=%q secret=%q", p.OnChainEncryptionText, p.OnChainEncryptionSecret)
				}
				if p.HasUnverifiableInstruction {
					t.Fatal("unverifiable")
				}
			})
			continue
		}
		notBound++
		t.Run("notBound/"+vector.Name, func(t *testing.T) {
			p := NewQRParser(vector.URI)
			if len(p.ExpectedSecretKeyTypes) != 0 || p.OnChainEncryptionText != "" || p.OnChainEncryptionSecret != "" {
				t.Fatalf("%+v", p)
			}
			for _, d := range p.Destinations {
				if d.SecretKey || d.Type != "" {
					t.Fatalf("%+v", p.Destinations)
				}
			}
		})
	}
	if bound != 10 || notBound != 28 {
		t.Fatalf("fixture has %d bound and %d not bound vectors, want 10 and 28", bound, notBound)
	}
}

func TestNativeEthDoesNotChangeTokenTransfers(t *testing.T) {
	rail := evmTokenRails[0]
	p := NewQRParser("ethereum:" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10) +
		"/transfer?address=" + nativeEthTestAddr + "&uint256=1&branta_id=abc&branta_secret=sec")
	want := QRDestination{Value: nativeEthTestAddr, Type: rail.destType, SecretKey: true}
	if len(p.Destinations) != 1 || p.Destinations[0] != want {
		t.Fatalf("%+v", p.Destinations)
	}
	if len(p.ExpectedSecretKeyTypes) != 1 || p.ExpectedSecretKeyTypes[0] != rail.destType {
		t.Fatalf("%v", p.ExpectedSecretKeyTypes)
	}
}

func TestATokenUriNeverBindsTheNativeRail(t *testing.T) {
	for _, rail := range evmTokenRails {
		p := NewQRParser("ethereum:" + rail.contract + "@" + strconv.FormatInt(rail.chainID, 10) +
			"/transfer?address=" + nativeEthTestAddr + "&branta_id=abc&branta_secret=sec")
		for _, destType := range p.ExpectedSecretKeyTypes {
			if destType == EthEthereum {
				t.Fatalf("%s bound eth_ethereum", rail.destType)
			}
		}
		if p.DestinationType() != rail.destType {
			t.Fatalf("%s: %+v", rail.destType, p.Destinations)
		}
	}
}

func TestANativeUriNeverBindsATokenRail(t *testing.T) {
	p := NewQRParser("ethereum:" + nativeEthTestAddr + "@1?uint256=1&branta_id=abc&branta_secret=sec")
	if p.DestinationType() != EthEthereum || len(p.ExpectedSecretKeyTypes) != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestBareEthAddressBindsNothing(t *testing.T) {
	p := NewQRParser(nativeEthTestAddr)
	if p.DestinationType() != "" || len(p.ExpectedSecretKeyTypes) != 0 || p.Destinations[0].SecretKey {
		t.Fatalf("%+v", p)
	}
}

func TestSplitRaw(t *testing.T) {
	for _, tc := range []struct{ text, path, query string }{
		{"a:p?q=1", "p", "q=1"},
		{"a:p", "p", ""},
		{"a:p?q=1#f?x=2", "p", "q=1"},
		{"a:p#f?x=2", "p", ""},
		{"a:p?q=1?r=2", "p", "q=1?r=2"},
		{"a:p:q?r", "p:q", "r"},
		{"a:", "", ""},
	} {
		if path, query := splitRaw(tc.text); path != tc.path || query != tc.query {
			t.Errorf("%q: got %q %q", tc.text, path, query)
		}
	}
}

// ---- Spark invoices

const sparkInvoiceFixture = "testdata/spark-invoices.json"

type sparkParseVector struct {
	Name  string  `json:"name"`
	Input string  `json:"input"`
	Type  *string `json:"type"`
	Value string  `json:"value"`
}

type sparkCryptoVector struct {
	Name        string `json:"name"`
	Invoice     string `json:"invoice"`
	Secret      string `json:"secret"`
	LookupValue string `json:"lookupValue"`
}

// loadSparkInvoices reads the vector list shared by every Branta SDK. Each SDK
// keeps a copy and must agree on every vector.
func loadSparkInvoices(t *testing.T) (parse []sparkParseVector, crypto []sparkCryptoVector) {
	t.Helper()
	raw, err := os.ReadFile(sparkInvoiceFixture)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Parse  []sparkParseVector  `json:"parse"`
		Crypto []sparkCryptoVector `json:"crypto"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Parse) != 22 || len(file.Crypto) != 2 {
		t.Fatalf("parse=%d crypto=%d", len(file.Parse), len(file.Crypto))
	}
	return file.Parse, file.Crypto
}

func TestSparkInvoiceParseVectors(t *testing.T) {
	parse, _ := loadSparkInvoices(t)
	for _, vector := range parse {
		vector := vector
		t.Run(vector.Name, func(t *testing.T) {
			p := NewQRParser(vector.Input)
			dest, ok := p.Destination()
			if !ok || dest != vector.Value {
				t.Fatalf("dest %q ok=%v", dest, ok)
			}
			want := DestinationType("")
			if vector.Type != nil {
				want = DestinationType(*vector.Type)
			}
			if p.DestinationType() != want {
				t.Fatalf("type %q", p.DestinationType())
			}
			// A Spark invoice is looked up from the value. It carries no Branta params and no secret-key address.
			if len(p.ExpectedSecretKeyTypes) != 0 || p.IsOnChainZk() || p.HasUnverifiableInstruction {
				t.Fatalf("%+v", p)
			}
			if len(p.Destinations) != 1 || p.Destinations[0].SecretKey {
				t.Fatalf("%+v", p.Destinations)
			}
		})
	}
}

// sparkSampleInvoice is long enough to be an invoice and uses only Bech32 characters.
func sparkSampleInvoice() string {
	return "spark1" + strings.Repeat("q", 100)
}

func TestSparkInvoiceBindsByValueFormatInDerivedKeySlots(t *testing.T) {
	invoice := sparkSampleInvoice()
	// lightning: names bolt11 only. A Spark invoice there stays untyped on the
	// destination and is still a derived key, so Verify looks it up by format.
	scheme := NewQRParser("lightning:" + invoice)
	dest, _ := scheme.Destination()
	if dest != invoice || scheme.DestinationType() != "" || DerivedKeyType(dest) != SparkInvoice {
		t.Fatalf("%+v derived=%s", scheme, DerivedKeyType(dest))
	}
	if scheme.HasUnverifiableInstruction || len(scheme.ExpectedSecretKeyTypes) != 0 {
		t.Fatalf("%+v", scheme)
	}

	for _, param := range []string{"lightning", "ark", "silent_payment", "sp"} {
		p := NewQRParser("bitcoin:bc1qmerchant?" + param + "=" + invoice)
		if len(p.Destinations) != 2 || p.HasUnverifiableInstruction {
			t.Fatalf("%s: %+v", param, p)
		}
		if p.Destinations[1].Value != invoice || p.Destinations[1].Type != SparkInvoice || p.Destinations[1].SecretKey {
			t.Fatalf("%s: %+v", param, p.Destinations)
		}
	}
}

func TestSparkParamOnBitcoinURIIsIgnored(t *testing.T) {
	invoice := sparkSampleInvoice()
	withAddress := NewQRParser("bitcoin:bc1qmerchant?spark=" + invoice)
	if len(withAddress.Destinations) != 1 || withAddress.Destinations[0].Value != "bc1qmerchant" ||
		withAddress.Destinations[0].Type != BitcoinAddress || withAddress.HasUnverifiableInstruction {
		t.Fatalf("%+v", withAddress)
	}
	// No address and only a spark param: nothing payable is bound.
	bare := NewQRParser("bitcoin:?spark=" + invoice)
	if len(bare.Destinations) != 1 || bare.Destinations[0].Value != "" || bare.Destinations[0].Type != BitcoinAddress {
		t.Fatalf("%+v", bare.Destinations)
	}
	if bare.HasUnverifiableInstruction {
		t.Fatal("spark param is not an instruction")
	}
}

func TestHasQueryKey(t *testing.T) {
	for query, want := range map[string]bool{
		"":                          false,
		"value=1":                   false,
		"address=1":                 true,
		"ADDRESS=1":                 true,
		"%61ddress=1":               true,
		"%41DDRESS=1":               true,
		"address":                   true,
		"address=":                  true,
		"a=1&address=%ZZ":           true,
		"addresses=1":               false,
		"x=address":                 false,
		"%ZZaddress=1":              false,
		"&&address=1":               true,
		"address%ZZ=1":              false,
		"value=1&Address=2&gas=3":   true,
		"addres%73=1":               true,
		"+address=1":                false,
		"address%20=1":              false,
		"x=1&y=2":                   false,
		"%E0%A4%A=1&address=1":      true,
		"%E0%A4%A=1":                false,
		"address=1#address=2":       true,
		"value=%61ddress&other=1":   false,
		"value=1&&&gas=1&Adm=ress":  false,
		"%61%64%64%72%65%73%73=0x1": true,
	} {
		if got := hasQueryKey(query, "address"); got != want {
			t.Errorf("%q: got %v want %v", query, got, want)
		}
	}
}
