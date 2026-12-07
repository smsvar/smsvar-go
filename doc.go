// Package smsvar is the official Go client for the SMSVAR SMS verification API
// (https://smsvar.com).
//
// Buy a one-time virtual number for WhatsApp, Telegram, Google and many other apps,
// read the SMS code and cancel or close the order:
//
//	client := smsvar.New(os.Getenv("SMSVAR_API_KEY"))
//	order, err := client.BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: 40})
//	if err != nil {
//		log.Fatal(err)
//	}
//	sms, err := client.WaitForSMS(ctx, order.OrderID, nil)
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println(sms.Code)
//
// Use the key "sandbox" (or [Sandbox]) to try every method for free: numbers are
// fictional, a code arrives after about 15 seconds and nothing is charged.
//
// Every API failure is an [*Error]. Branch on its Code with [ErrorCode] and the Code
// constants:
//
//	switch smsvar.ErrorCode(err) {
//	case smsvar.CodePriceChanged:
//		var e *smsvar.Error
//		errors.As(err, &e)
//		fmt.Println("new price:", e.NewPrice())
//	case smsvar.CodeInsufficientBalance:
//		...
//	}
package smsvar
