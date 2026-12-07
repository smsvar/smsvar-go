package smsvar_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/smsvar/smsvar-go"
)

func Example() {
	ctx := context.Background()
	client := smsvar.New(os.Getenv("SMSVAR_API_KEY"))

	order, err := client.BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: 40})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Number:", order.PhoneNumber)

	sms, err := client.WaitForSMS(ctx, order.OrderID, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Code:", sms.Code)
	if err := client.FinishOrder(ctx, order.OrderID); err != nil {
		log.Fatal(err)
	}
}

func ExampleSandbox() {
	client := smsvar.Sandbox()
	order, err := client.BuyNumber(context.Background(), 1146, &smsvar.BuyOptions{Scenario: "no_sms"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Fictional number:", order.PhoneNumber)
}

func ExampleErrorCode() {
	client := smsvar.New(os.Getenv("SMSVAR_API_KEY"))
	_, err := client.BuyNumber(context.Background(), 1146, &smsvar.BuyOptions{MaxPrice: 30})

	var e *smsvar.Error
	switch smsvar.ErrorCode(err) {
	case "":
		// bought, or an argument error
	case smsvar.CodePriceChanged:
		errors.As(err, &e)
		fmt.Println("New price:", e.NewPrice())
	case smsvar.CodeInsufficientBalance:
		errors.As(err, &e)
		fmt.Println("Price", e.Price(), "balance", e.Balance())
	default:
		fmt.Println(err)
	}
}

func ExampleClient_CancelOrder() {
	client := smsvar.New(os.Getenv("SMSVAR_API_KEY"))
	err := client.CancelOrder(context.Background(), 123456)
	var e *smsvar.Error
	if errors.As(err, &e) && e.Code == smsvar.CodeCancelTooEarly {
		time.Sleep(e.RetryAfter())
		err = client.CancelOrder(context.Background(), 123456)
	}
	if err != nil {
		log.Println(err)
	}
}
