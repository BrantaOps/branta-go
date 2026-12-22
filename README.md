# Branta Go SDK

Go SDK for [Branta](https://developer.branta.pro).

Status handling and parent platforms are in the [developer docs](https://developer.branta.pro).

## Install

```bash
go get github.com/BrantaOps/branta-go/v5
```

## Send

```go
service := branta.NewBrantaService(branta.BrantaApiOptions{
    Environment: branta.Production,
})

result, err := service.Verify(ctx, input) // scanned QR or pasted text
if err != nil {
    // Logo domain mismatch or canceled context. Not a status.
    return
}

switch result.Status {
case branta.VerifyMatch:
    // verified: result.Payments, result.MatchedDestinations, result.VerifyURL
case branta.VerifyUnknown:
case branta.VerifyTampered:
case branta.VerifyIncomplete:
}
```

What to show for each status: [Send](https://developer.branta.pro/setup/send). What produces each status: [Status rules](https://developer.branta.pro/setup/send/status-rules). Supported types: [Destination types](https://developer.branta.pro/destination-types).

## Receive

```go
service := branta.NewBrantaService(branta.BrantaApiOptions{
    Environment: branta.Production,
    APIKey:      "<api-key>",
})

payment := branta.NewPaymentBuilder().
    SetDescription("Invoice #12345").
    AddDestination("bc1q…", branta.BitcoinAddress).
    SetTTL(600).
    Build()

added, err := service.AddPayment(ctx, payment, nil)
// Store added.Secret with the invoice. Put branta_id and branta_secret on the QR.
// Link the sender to added.VerifyURL.
```

`AddPayment` accepts the types on [Destination types](https://developer.branta.pro/destination-types).

### Brand

A platform on a shared `APIKey` tags each payment with the brand it is for: a name and optional logo URLs. The SDK sends it as `brand`.

```go
payment := branta.NewPaymentBuilder().
    AddDestination("bc1q…", branta.BitcoinAddress).
    SetBrand("Acme Shop", "https://example.com/logo.png", "https://example.com/logo-light.png").
    Build()
```

### HMAC signing

Create a Secret in Guardrail and set it as `HMACSecret`. The service signs each `AddPayment`. Keep it server-side. See [HMAC signing](https://developer.branta.pro/setup/receive/hmac-signing).

```go
service := branta.NewBrantaService(branta.BrantaApiOptions{
    Environment: branta.Production,
    APIKey:      "<api-key>",
    HMACSecret:  "<secret>",
})
```

### API key and environment

New keys start with `branta_live_` (production) or `branta_staging_` (staging). If the key's prefix does not match the `Environment` you set, `AddPayment` returns an `*APIKeyWrongEnvironmentError` before sending anything, and `IsAPIKeyValid` returns `false` with no request. Match it with `errors.Is(err, branta.ErrAPIKeyWrongEnvironment)`. Its `Reason()` is `"api_key_wrong_environment"`, the same in every Branta SDK. Keys issued before prefixes existed have none and are not checked. An unset `Environment` is staging.

### Timeout

Each HTTP call stops waiting after 30 seconds. Set `Timeout` in the options you pass to `NewBrantaService` to change that. Zero or negative means 30 seconds. A lookup that times out is `VerifyIncomplete`. A post that times out returns an error. To limit one call, pass a context with a deadline.

```go
service := branta.NewBrantaService(branta.BrantaApiOptions{
    Environment: branta.Production,
    APIKey:      "<api-key>",
    Timeout:     10 * time.Second,
})
```

## Upgrading from 4.x

5.0 has four breaking changes. Nothing else in the public API changed, and the wire format is the same.

1. **The module path is `/v5`.** Run `go get github.com/BrantaOps/branta-go/v5` and change your imports from `github.com/BrantaOps/branta-go/v4` to `github.com/BrantaOps/branta-go/v5`.
2. **`ChildPlatform` is gone.** Replace `SetChildPlatform(...)` with `SetBrand(...)`, and read `Payment.Brand` instead of `Payment.ChildPlatform`. The SDK no longer reads `child_platform` from a response.
3. **New API hosts.** `Production` and `Staging` now use `https://api.branta.pro` and `https://api.staging.branta.pro`. If you allow-list outbound hosts, add them. If you sign requests yourself, sign the host you send to. `VerifyURL` and hosted logo URLs carry the new host. The old hosts keep serving the API.
4. **API keys are checked against the environment.** A key that starts with `branta_live_`, `branta_staging_` or `branta_dev_` must match the `Environment` you set. A mismatch returns `*APIKeyWrongEnvironmentError` from `AddPayment`, and `IsAPIKeyValid` returns `false`, with no request sent. Keys without a prefix are not checked. Use a production key with `Production` and a staging key with `Staging`.

New and optional: `Timeout` in `BrantaApiOptions`.

[Changelog](CHANGELOG.md)
