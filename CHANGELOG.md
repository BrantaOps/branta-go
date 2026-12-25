# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [5.0.1] - 2026-12-25

### Fixed
- `VerifyURL` no longer carries a readable destination. Opening the link sends its path to Branta. A bolt11, Ark, silent payment, or Spark invoice now links its encrypted value instead of the readable one, including on `incomplete`. An `ethereum:`, `solana:`, `tron:`, or `ton:` URI that the SDK cannot bind used to put the whole URI in the link, including any `branta_secret` in it. A result with nothing safe to link, such as a raw on-chain address, now has an empty `VerifyURL`, so show no link for it.

## [5.0.0] - 2026-12-22

Upgrading from 4.x: see [Upgrading from 4.x](README.md#upgrading-from-4x).

### Changed
- **Breaking:** the module path is now `github.com/BrantaOps/branta-go/v5`, as Go requires for a major version. Change your imports from `/v4` to `/v5`.
- `Production` and `Staging` now point at the API hostnames, `https://api.branta.pro` and `https://api.staging.branta.pro`, instead of `guardrail.branta.pro` and `staging.guardrail.branta.pro`. The API is the same, so nothing changes for callers except the host that `VerifyURL` and hosted logo URLs carry. If you sign requests yourself, sign the host you send to. The old hosts keep serving the API, so an older SDK version keeps working.

### Added
- The SDK checks the API key's environment prefix (`branta_live_`, `branta_staging_`, `branta_dev_`) against the configured `Environment`. A mismatch makes `AddPayment` return `*APIKeyWrongEnvironmentError` (`errors.Is(err, ErrAPIKeyWrongEnvironment)`, `Reason()` of `api_key_wrong_environment`) before any request, and `IsAPIKeyValid` return `false` without a request. The message names both environments and never contains the key. Keys with no recognized prefix, which are all keys issued before prefixes existed, are not checked. `Verify` does not use a key and is unchanged. An unset `Environment` counts as staging, as it does for the URL.
- `Timeout` in `BrantaApiOptions` sets the wall-clock limit for each HTTP call. The default is still 30 seconds, and zero or negative means the default. A lookup that times out is `VerifyIncomplete`. A post that times out returns an error.

### Removed
- **Breaking:** `PaymentBuilder.SetChildPlatform` and `Payment.ChildPlatform`, deprecated since `brand` was added in 4.5.0. Use `SetBrand` and `Payment.Brand`.
- The SDK no longer reads `child_platform` from a response. Only `brand` is read. A response that still carries `child_platform` has it ignored, so it is not exposed on `Payment` and its logo URLs are not checked. The SDK has not sent `child_platform` since 4.5.0.

## [4.8.0] - 2026-12-07

### Added
- `SparkInvoice` (`spark_invoice`) for Spark invoices, for sats or a Spark token such as USDB. It is a derived-key type like bolt11: `AddPayment` encrypts it with the SHA-256 of the lowercased invoice, and `Verify` looks it up from the invoice alone. The invoice is not decoded, so the asset and amount are not read.
- `Verify` accepts a bare Spark invoice: one of `spark1`, `sparkrt1`, `sparkt1`, `sparks1`, or `sparkl1`, then only Bech32 characters, in any letter case, and more than 100 characters.
  - `unknown`, with no lookup: a Spark address (68 to 70 characters, an identity key with no signature), a `spark:` URI, or any string that is not a bare invoice.
  - `AddPayment` returns an error for a `spark_invoice` destination that is not an invoice.

## [4.7.0] - 2026-12-05

### Added
- `EthEthereum` (`eth_ethereum`) destination type for native ETH on Ethereum mainnet. `AddPayment` encrypts it with a random secret like every other secret-key type.
- `Verify` accepts native ETH transfer URIs: `ethereum:<0x address>@1?value=<wei>&branta_id=<id>&branta_secret=<secret>`.
  - The URI selects only `eth_ethereum`. The recipient is the path, matched with case ignored, like a token recipient. `value`, `gas`, `gasLimit`, and `gasPrice` are not bound.
  - `unknown`, with no lookup: no chain id, any chain id other than exactly `@1` (including `@01`), a function or any other path segment (`/transfer`, `;key=value`), an ENS name or `pay-` form, a recipient that is not a lowercase `0x` plus 40 hex characters (`0X…` and percent-encoded forms are `unknown`), or an `address` query key in any letter case. A bare `0x…` address is still `unknown`.
- `Verify` accepts `ton://transfer` jetton transfer URIs for USDT on TON (`usdt_ton`): `ton://transfer/<recipient>?jetton=<master>&branta_id=<id>&branta_secret=<secret>`.
  - The `jetton` master selects the type. The recipient is the bound value, matched as the exact string. Both are case-sensitive, so another form of the same wallet (`UQ…` for `EQ…`) is `tampered`. `amount`, `text`, `bin`, and `exp` are not bound.
  - `unknown`, with no lookup: no `jetton` (native Toncoin), an unlisted master, a host other than lowercase `transfer`, userinfo or a port before the path (`ton://x@transfer/…`, `ton://transfer:80/…`), a `..` or `.` segment, or a recipient that is not a 48-character base64url address.

## [4.6.0] - 2026-12-02

### Added
- `Verify` accepts `tron:` transfer URIs for USDT on Tron (`usdt_tron`): `tron:<recipient>?token=<contract>&branta_id=<id>&branta_secret=<secret>`.
  - The `token` contract selects the type. The recipient is the bound value. Both are case-sensitive. `amount` is not bound.
  - `unknown`, with no lookup: no `token` (native TRX), an unlisted contract, or a recipient that is not a 34-character Tron address.

## [4.5.0] - 2026-12-01

### Added
- `Verify` accepts Solana Pay transfer URIs for USDT and USDC on Solana (`usdt_solana`, `usdc_solana`): `solana:<recipient>?spl-token=<mint>&amount=<decimal>&branta_id=<id>&branta_secret=<secret>`.
  - The `spl-token` mint selects the type. The recipient is the bound value. Both are case-sensitive. `amount` is not bound.
  - `unknown`, with no lookup: no `spl-token` (native SOL), an unlisted mint, or a transaction-request URL.
- `PaymentBuilder.SetBrand(name, logoURL, logoLightURL)` and `Payment.Brand`. A brand is the payee a shared-key platform tags a payment with.

### Deprecated
- `PaymentBuilder.SetChildPlatform` and `Payment.ChildPlatform`. Use `SetBrand` and `Brand`. `SetChildPlatform` delegates to `SetBrand`. A payment with only `ChildPlatform` set is still sent, as `brand`.

### Changed
- `POST /v2/payments` now sends `brand` and never `child_platform`. Parsing accepts `brand` or `child_platform` (`brand` wins) and sets both `Brand` and `ChildPlatform`. A logo-domain mismatch on a brand now reports `brand.logo_url` / `brand.logo_light_url` in `LogoURLDomainMismatchError.Field` instead of `child_platform.*`.
- `POST /v2/payments` now sends an `X-Branta-SDK` header (language and SDK version). GETs are unchanged.
- `HMACSecret` on `BrantaApiOptions` is no longer marked `Deprecated`. Platforms with Require HMAC on need it to sign `AddPayment`. Only the per-client parent-platform flow is deprecated; a shared `APIKey` with `SetBrand` replaces it.

### Documentation
- README documents HMAC signing and links the developer docs.

## [4.4.0] - 2026-11-17

### Added
- Destination types `UsdtBase`, `UsdcBase`, `UsdtArbitrum`, and `UsdcArbitrum`. `AddPayment` encrypts them with the same UUID secret as the other stablecoin address rails.

### Changed
- `Verify` takes EVM USDT and USDC as ERC-681 `ethereum:<token-contract>@<chain-id>/transfer?address=<deposit>&uint256=<amount>`, plus `branta_id` and `branta_secret`. The chain id and token contract select one destination type. `uint256` is not part of the match.

### Fixed
- A `#fragment` after the query is no longer read into the last query parameter or the last destination value. `bitcoin:…?branta_id=…&branta_secret=…#frag` used to read the secret as `…#frag`, fail to decrypt, and return `unknown`. An Ark or silent-payment value followed by `#frag` was read with the fragment attached, so its derived key did not match. Both now read the clean value.
- A `?` after a `#` is no longer read as a query, for `bitcoin:` and ERC-681 URIs alike.

### Removed
- **Breaking:** `Verify` no longer accepts `pol:`, `eth:`, `bsc:`, `tron:`, `ton:`, or `sol:`. These return `unknown` without a lookup. Switch EVM stablecoin QR codes to the ERC-681 form above.

### Notes
- `AddPayment` still encrypts `UsdtTron`, `UsdtTon`, `UsdtSolana`, and `UsdcSolana`. They have no verify URI.

## [4.3.0] - 2026-11-12

### Added
- Multi-rail stablecoin destination types `UsdtEthereum`, `UsdcEthereum`, `UsdtBsc`, `UsdcBsc`, `UsdtTron`, `UsdtTon`, `UsdtSolana`, `UsdcSolana`. `AddPayment` encrypts them with a random secret. `Verify` parses `eth:`, `bsc:`, `tron:`, `ton:`, and `sol:` URIs with `branta_id` / `branta_secret`, match-if-any within the scheme's family. A bare address is `unknown`. Token is on `MatchedDestinations[].Type`, not the URI scheme.
- Gated `TestStagingSecretKeyRoundTrip` live coverage for every secret-key rail.
- `public_api_test.go` locks family helpers as unexported.

### Changed
- **Breaking for 4.2.0 callers:** rail-family lists / `SecretKeyURIFamilies` / `IsSecretKeyAddressType` are unexported.
- Malformed GET JSON / bad payment rows map to `incomplete` (not a thrown decode error). Non-array 200 bodies decode as an empty list.
- Default `http.Client` uses a 30s timeout so hung networks become `incomplete` on verify. Caller `context` deadlines also map to `incomplete`; explicit cancel still returns `context.Canceled`.

- `HMACSecret` on `BrantaApiOptions` is deprecated; prefer a shared `APIKey` with `PaymentBuilder.SetChildPlatform`.
- CI gates line coverage at ≥80%.

### Removed
- **Breaking for 4.2.0 callers:** `PolygonEvmDestinationTypes` / `IsPolygonEvmDestinationType` (superseded by unexported `secretKeyURIFamilies` / `isSecretKeyAddressType`).

### Notes
- `usdc_ton` is deferred until a platform names a concrete TON USDC jetton.

## [4.2.0] - 2026-11-10

### Added
- `DestinationType.UsdtPolygon` for Polygon USDT. `AddPayment` encrypts the recipient with a random secret (same pattern as bitcoin). `Verify` parses `pol:` URIs with `branta_id` / `branta_secret`; other query params (`value`, `currency`, `user`) are ignored for binding. A bare `0x` address is `unknown`. EVM address compare is case-insensitive.
- `DestinationType.UsdcPolygon` for Polygon USDC. Same secret-key encrypt / `pol:` verify path as `usdt_polygon`. Token is the destination type on the payment; `pol:` remains the Polygon EVM scheme for both.
- `PolygonEvmDestinationTypes`, `IsPolygonEvmDestinationType`, and `IsSecretKeyAddressType`.
- `VerifyResult.MatchedDestinations` on `match` — decrypted rails that bound the scan (token for `pol:` is on `Type`).

### Changed
- `Verify` of a `pol:` URI binds any Polygon EVM family member whose decrypted address matches (match-if-any).
- `pol:` parsing no longer stamps a token `DestinationType` on the QR address. The scheme maps to the Polygon EVM family for verify; the token still comes from the matched payment destination.
- `Verify` swap-checks only the secret-key rail family that matches the QR scheme, so a payment with both bitcoin and `usdt_polygon` no longer returns `tampered` for a valid single-rail QR.

## [4.0.0] - 2026-11-02

### Removed
- **BREAKING:** `PrivacyMode`, `PrivacyStrict`, and `PrivacyLoose`. Every destination is encrypted. On-chain lookups need `branta_id` and `branta_secret`. bolt11, Ark, and silent payments still resolve from the value.
- **BREAKING:** `PaymentBuilder.SetZk` and `Destination.IsZk`. `AddPayment` assigns `Destination.ID`. Guardrail still receives `zk: true` and `zk_id`.
- **BREAKING:** `GetPayments` and `GetPaymentsByQRCode` on `BrantaService`. Call `Verify` for a QR scan or a paste.
- **BREAKING:** `Verify` returns `VerifyResult` with `Status` of `match`, `unknown`, `tampered`, or `incomplete`. A swapped address is `tampered`. `Payments` is present only on `match`. `PaymentsResult` is gone.
- **BREAKING:** `DestinationType` values for bolt12, LNURL, a Lightning address, and tether. `DestinationType` is what `AddPayment` accepts: `bitcoin_address`, `bolt11`, `ark_address`, `silent_payment`.
- **BREAKING:** `BrantaClientOptions` is `BrantaApiOptions`. `BaseURL` is `Environment`. `BrantaServerBaseURL` is `BrantaEnvironment`. `DefaultAPIKey` is `APIKey`.
- **BREAKING:** `Payment.BtcPayServerPluginVersion` and `Payment.DefaultValue`.
- **BREAKING:** `Destination.ZkID` is `Destination.ID`. Guardrail still receives `zk_id`.

### Added
- `Verify` status `incomplete` when the lookup does not finish (5xx, 429, or no network). A 404 is `unknown`.

### Fixed
- An unset `TTL` is left off the POST. Guardrail then applies its 7-day default. A posted `0` is stored for 30 seconds.
- `Verify` of a bolt11, Ark, or silent payment is `unknown` unless a destination of that type decrypts. A different plaintext is `tampered`. Case differences still match.
- `Verify` of `branta_id` / `branta_secret` with no payable destination is `unknown` and does not look the record up.
- A raw on-chain address, including `tb1` and `bcrt1`, is `unknown` and is not fetched.
- `AddPayment` encrypts a copy of the caller `Payment`. A failed post leaves that object plaintext, so a retry encrypts the original destination again.
- `VerifyURL` fragment names and values are percent-encoded, so a crafted id or secret cannot add parameters.
- A tab, line feed, or carriage return in a QR is stripped before the destination is typed, and a repeated query key keeps the first value.

### Changed
- `SetDescription` writes `metadata.description`. The SDK does not POST or GET Guardrail plaintext `description`. After metadata decrypt, `Payment.Description` is lifted from `metadata.description`.

## [1.0.3] - 2026-10-29

### Fixed
- `GetPaymentsByQRCode` returns a payment only when every payable instruction in the QR matches a decrypted destination on that record. A swapped address with a rewritten `branta_secret`, an added `lightning=`, `ark=`, or `sp=` leg, or a conflicting `bc=` / `tb=` no longer comes back as verified. `bolt12`, `lno=`, `pay=`, and LNURL return no payments ([branta-js#78](https://github.com/BrantaOps/branta-js/pull/78)).

## [1.0.2] - 2026-10-28

### Added
- Recognize signet and regtest Ark addresses (`tark1`) as `ark_address`, alongside mainnet `ark1`. Strict-mode hash-ZK lookup and registration treat them the same way as `ark1`.

## [1.0.0] - 2026-09-28

### Added
- Initial release of the Branta Go SDK.
- Feature-parity port of the 3.2.2 language SDKs (`branta-rust`, `branta-dotnet`, `branta-js`, `branta-dart`, `branta-python`, `branta-kotlin`).
- `BrantaService` with `GetPayments`, `GetPaymentsByQRCode`, `AddPayment`, and `IsAPIKeyValid`.
- `PaymentBuilder` fluent builder with ZK support, metadata encryption, and child platform tagging.
- `QRParser` handles `bitcoin:`/`lightning:` URIs and plain-text values, with full query-string decoding.
- AES-256-GCM encryption with deterministic and random nonce modes (cross-SDK fixed vector covered by tests).
- Zero-knowledge (ZK) destination support for Bitcoin addresses, BOLT-11, Ark, and silent payments.
- Metadata DEK-envelope encryption.
- `PrivacyStrict` (default) and `PrivacyLoose` enforcement.
- HMAC-SHA256 request signing support for parent platform flows.
- `GetPaymentsByQRCode` verifies that the plaintext Bitcoin address parsed from a scanned QR code matches the address decrypted via `branta_id`/`branta_secret`, returning `ErrTampered` on mismatch.
- Logo-URL origin checks for `platform_logo_url`, `platform_logo_light_url`, and parent/child platform logos.
- Unit test coverage via mocked client/AES/secret-generator dependencies (`httptest`).
- Integration tests against staging and production, reusing the same example QR-code fixtures as `branta-python` and `branta-rust`.
