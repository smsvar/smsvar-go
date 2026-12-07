# SMSVAR Go SDK

Official Go client for the [SMSVAR](https://smsvar.com) SMS verification API. Buy a one-time virtual number for WhatsApp, Telegram, Google and many other apps, read the SMS code and cancel or close the order from your code.

- Standard library only; Go 1.18+
- `context.Context` on every call; `Client` is safe for concurrent use
- One error type with stable error codes
- Test mode: try every call for free with the key `sandbox`

## Install

```bash
go get github.com/smsvar/smsvar-go
```

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/smsvar/smsvar-go"
)

func main() {
	ctx := context.Background()
	client := smsvar.New(os.Getenv("SMSVAR_API_KEY")) // Profile page of the panel

	// 1. Find the platform and a country
	platforms, err := client.ListPlatforms(ctx)
	if err != nil {
		log.Fatal(err)
	}
	var whatsapp smsvar.Platform
	for _, p := range platforms {
		if p.Name == "Whatsapp" {
			whatsapp = p
		}
	}
	offers, err := client.ListCountries(ctx, whatsapp.ID)
	if err != nil {
		log.Fatal(err)
	}
	var offer smsvar.CountryOffer
	for _, o := range offers {
		if o.Recommended == 1 {
			offer = o
		}
	}

	// 2. Buy the number; nothing is charged if the live price is above MaxPrice
	order, err := client.BuyNumber(ctx, offer.ServiceID, &smsvar.BuyOptions{MaxPrice: offer.Price})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Number:", order.PhoneNumber)

	// 3. Wait for the code, then close the order
	sms, err := client.WaitForSMS(ctx, order.OrderID, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Code:", sms.Code)
	if err := client.FinishOrder(ctx, order.OrderID); err != nil {
		log.Fatal(err)
	}
}
```

Create one `Client` and reuse it; it keeps connections open between calls.

## Test mode

```go
client := smsvar.Sandbox()                             // same as smsvar.New("sandbox")
order, err := client.BuyNumber(ctx, 1146, nil)         // fictional number, no charge
sms, err := client.WaitForSMS(ctx, order.OrderID, nil) // code arrives after about 15 seconds
```

Test mode uses the real catalog and the same rules and response shapes as live orders, but no account, balance or real number. `ListOrders` returns sample orders; orders bought in test mode are not listed. Use `BuyOptions.Scenario` for the other outcomes:

| `Scenario` | Result |
| --- | --- |
| `no_sms` | No code arrives; the order can be cancelled 2 to 10 minutes after purchase and expires at 20 minutes. |
| `no_numbers` | `CodeNoNumbers` error |
| `no_balance` | `CodeInsufficientBalance` error |
| `price_changed` | `CodePriceChanged` error with `NewPrice()` |

## Methods

| Method | API endpoint | Returns |
| --- | --- | --- |
| `ListPlatforms(ctx)` | `getCategories` | `[]Platform` |
| `ListCountries(ctx, platformID)` | `getServicesLive/{id}` | `[]CountryOffer` with live price and stock |
| `GetPrice(ctx, serviceID)` | `getServiceDetails/{id}` | `*Price` |
| `GetPriceOptions(ctx, serviceID)` | `getServiceOffers/{id}` | `*PriceOptions` |
| `GetBalance(ctx)` | `getBalance` | `*Balance` |
| `BuyNumber(ctx, serviceID, *BuyOptions)` | `getNumber/{id}` | `*Order` |
| `GetSMS(ctx, orderID)` | `getMessage/{id}` | `*SMS` |
| `WaitForSMS(ctx, orderID, *WaitOptions)` | polls `getMessage` | `*SMS` |
| `RequestAnotherSMS(ctx, orderID)` | `requestAnotherSms/{id}` | `error` |
| `FinishOrder(ctx, orderID)` | `finishActivation/{id}` | `error` |
| `CancelOrder(ctx, orderID)` | `cancelNumber/{id}` | `error` |
| `ListOrders(ctx, *ListOptions)` | `getActivations` | `[]OrderInfo` |

Option arguments may be `nil`. Catalog methods work without an API key. Prices are `float64` Turkish lira (TRY). Phone numbers include the country code without `+`. Order ids are `int64`. Times are `time.Time`, zero when unknown.

## Errors

Every API failure is an `*smsvar.Error`. Branch on its `Code`; `Message` follows the client language.

```go
order, err := client.BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: 30})
var e *smsvar.Error
switch {
case err == nil:
	fmt.Println("Number:", order.PhoneNumber)
case errors.As(err, &e) && e.Code == smsvar.CodePriceChanged:
	fmt.Println("New price:", e.NewPrice()) // buy again with it as MaxPrice to accept it
case errors.As(err, &e) && e.Code == smsvar.CodeInsufficientBalance:
	fmt.Println("Price", e.Price(), "balance", e.Balance())
default:
	fmt.Println(err)
}
```

`smsvar.ErrorCode(err)` returns the code of any error (`""` when it is not an `*smsvar.Error`). `HTTPStatus` and `Response` give the HTTP status and the raw JSON body. `errors.Is(err, context.DeadlineExceeded)` works for timeouts.

| Code | Meaning |
| --- | --- |
| `CodeInvalidAPIKey` | Wrong or reset API key |
| `CodeAccountRestricted` | The account is restricted (HTTP 403); contact support |
| `CodeServiceNotFound` | Unknown service id |
| `CodeNoNumbers` | No numbers in stock for this offer right now |
| `CodePriceChanged` | Live price is above `MaxPrice`; nothing was charged (`NewPrice()`) |
| `CodeTierUnavailable` | The price tier is no longer available |
| `CodeInsufficientBalance` | Balance is lower than the price (`Price()`, `Balance()`) |
| `CodeOrderNotFound` | No such order in this account |
| `CodeCancelTooEarly` | Cancelling opens 2 minutes after purchase (`RetryAfter()`) |
| `CodeCancelWindowClosed` | 10 minutes have passed; an order without a code is refunded when it expires |
| `CodeAlreadyCompleted` | The code has arrived; the order cannot be cancelled |
| `CodeAlreadyCancelled` | The order is already cancelled |
| `CodeFinishNotAllowed` | Only orders with a code can be finished |
| `CodeRepeatNotAvailable` | Another SMS cannot be requested for this order |
| `CodeOrderExpired` | The order has expired |
| `CodeTemporarilyUnavailable`, `CodeInternalError` | Try again in a few minutes |
| `CodeTimeout`, `CodeOrderCancelled` | Returned by `WaitForSMS` |
| `CodeNetworkError`, `CodeInvalidResponse` | The API could not be reached or did not answer with JSON |

Invalid arguments (a negative `MaxPrice`) and invalid options (an unknown language) return a plain error before any request is sent.

## Order rules

- An order lasts 20 minutes. If no code arrives, it is cancelled automatically and the price is refunded to your SMSVAR balance.
- An order without a code can be cancelled from 2 to 10 minutes after purchase.
- An order that has received a code cannot be cancelled. While it is active you can request one more SMS for free.
- Refunds go to the SMSVAR balance only.
- `GetSMS` asks the provider at most every 5 seconds; poll every 5 to 10 seconds.
- `BuyNumber`, `CancelOrder`, `FinishOrder` and `RequestAnotherSMS` are never retried automatically. If `BuyNumber` times out, check `ListOrders` before buying again.

## Options

```go
client := smsvar.New("YOUR_API_KEY",
	smsvar.WithLang(smsvar.English),    // message language: Turkish, English, Chinese, Portuguese, Spanish
	smsvar.WithTimeout(30*time.Second), // per request
	smsvar.WithMaxRetries(2),           // for read-only calls on network errors, HTTP 429 and 5xx
	smsvar.WithUserAgent("my-app/1.0"), // sent before smsvar-go/x.y.z
)
```

`WithHTTPClient(*http.Client)` uses your own client, for example with a proxy. Keep the API key on the server; anyone who sees it can spend your balance.

## Development

```bash
go test -race ./...                                  # starts testdata/mock_server.py (needs python3)
SMSVAR_API_KEY=sandbox go run ./examples/quickstart
```

## Links

- API documentation: https://smsvar.com/en/sms-verification-api
- Package reference: https://pkg.go.dev/github.com/smsvar/smsvar-go
- MCP server for AI assistants: https://smsvar.com/mcp
- OpenAPI: https://smsvar.com/openapi.json
- Support: https://smsvar.com/en/contact

## Türkçe

SMSVAR SMS onay API'sinin resmi Go kütüphanesi. Kurulum `go get github.com/smsvar/smsvar-go`, belge: https://smsvar.com/sms-onay-api. Ücretsiz denemek için anahtar yerine `sandbox` yazın.

## License

MIT © IRODEV LTD
