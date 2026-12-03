# Branta Go SDK

Go SDK for [Branta](https://developer.branta.pro).

Status handling and parent platforms are in the [developer docs](https://developer.branta.pro).

## Install

```bash
go get github.com/BrantaOps/branta-go/v4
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