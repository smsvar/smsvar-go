// Buy a WhatsApp number, wait for the code and close the order.
//
//	SMSVAR_API_KEY=sandbox go run ./examples/quickstart
//
// With the key "sandbox" nothing is charged: the number is fictional and a code arrives
// after about 15 seconds.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/smsvar/smsvar-go"
)

func main() {
	ctx := context.Background()
	key := os.Getenv("SMSVAR_API_KEY")
	if key == "" {
		key = smsvar.SandboxKey
	}
	client := smsvar.New(key, smsvar.WithUserAgent("quickstart/1.0"))

	platforms, err := client.ListPlatforms(ctx)
	if err != nil {
		log.Fatal(err)
	}
	var whatsapp smsvar.Platform
	for _, p := range platforms {
		if strings.EqualFold(p.Name, "whatsapp") {
			whatsapp = p
		}
	}
	countries, err := client.ListCountries(ctx, whatsapp.ID)
	if err != nil {
		log.Fatal(err)
	}
	var offers []smsvar.CountryOffer
	for _, o := range countries {
		if o.Stock > 0 {
			offers = append(offers, o)
		}
	}
	if len(offers) == 0 {
		log.Fatal("no WhatsApp numbers in stock right now")
	}
	rank := func(o smsvar.CountryOffer) int {
		if o.Recommended > 0 {
			return o.Recommended
		}
		return 99
	}
	sort.Slice(offers, func(i, j int) bool {
		if rank(offers[i]) != rank(offers[j]) {
			return rank(offers[i]) < rank(offers[j])
		}
		return offers[i].Price < offers[j].Price
	})
	offer := offers[0]
	fmt.Printf("Buying %s for at most %.2f TRY\n", offer.Country, offer.Price)

	order, err := client.BuyNumber(ctx, offer.ServiceID, &smsvar.BuyOptions{MaxPrice: offer.Price})
	var e *smsvar.Error
	if errors.As(err, &e) && e.Code == smsvar.CodePriceChanged {
		log.Fatalf("The price is now %.2f TRY; run again to accept it.", e.NewPrice())
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Number: +%s (order %d)\n", order.PhoneNumber, order.OrderID)

	sms, err := client.WaitForSMS(ctx, order.OrderID, &smsvar.WaitOptions{Timeout: 5 * time.Minute})
	switch smsvar.ErrorCode(err) {
	case "":
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Code:", sms.Code)
		if err := client.FinishOrder(ctx, order.OrderID); err != nil {
			log.Fatal(err)
		}
	case smsvar.CodeTimeout:
		// allowed 2-10 minutes after purchase; the price goes back to the balance
		if err := client.CancelOrder(ctx, order.OrderID); err != nil {
			log.Fatal(err)
		}
		fmt.Println("No SMS in 5 minutes, the order was cancelled.")
	default:
		log.Fatal(err)
	}
}
