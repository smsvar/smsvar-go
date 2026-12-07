package smsvar

import "time"

// Status of an order.
type Status string

// Order states.
const (
	StatusWaiting   Status = "waiting"   // no code yet
	StatusReceived  Status = "received"  // the code arrived
	StatusCancelled Status = "cancelled" // cancelled or expired; the price was refunded to the balance
)

// Platform is an app or website you can receive codes for (WhatsApp, Telegram, ...).
type Platform struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// CountryOffer is one country of a platform. Buy it with ServiceID.
type CountryOffer struct {
	ServiceID   int     `json:"service_id"`
	Country     string  `json:"country"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	Recommended int     `json:"recommended,omitempty"` // 1 is best; 0 when not recommended
	ISO2        string  `json:"iso2,omitempty"`
}

// Price is the live price and stock of one country offer.
type Price struct {
	ServiceID int     `json:"service_id"`
	Price     float64 `json:"price"`
	Stock     int     `json:"stock"`
}

// PriceTier is an optional price level. Pass Tier to BuyNumber to pay that price.
type PriceTier struct {
	Tier  float64 `json:"tier"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

// PriceOptions are the price tiers of an offer.
type PriceOptions struct {
	AutoPrice float64     `json:"auto_price"` // price without a tier; 0 when unknown
	Tiers     []PriceTier `json:"tiers"`
}

// Balance of the account in Turkish lira (TRY).
type Balance struct {
	Balance    float64 `json:"balance"`
	TotalSpent float64 `json:"total_spent"`
}

// Order is a number you bought. PhoneNumber has the country code and no "+".
type Order struct {
	OrderID     int64     `json:"order_id"`
	PhoneNumber string    `json:"phone_number"`
	Price       float64   `json:"price"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// Message is one SMS received for an order.
type Message struct {
	Code string `json:"code"`
	Text string `json:"text"`
	Date string `json:"date"`
}

// SMS is the state of an order and the code if it arrived.
type SMS struct {
	OrderID           int64     `json:"order_id"`
	Status            Status    `json:"status"`
	Code              string    `json:"code"`
	Messages          []Message `json:"messages"`
	CanRequestAnother bool      `json:"can_request_another"`
	ExpiresAt         time.Time `json:"expires_at"` // zero when unknown
}

// OrderInfo is one row of ListOrders.
type OrderInfo struct {
	OrderID           int64     `json:"order_id"`
	PhoneNumber       string    `json:"phone_number"`
	ServiceID         int       `json:"service_id"`
	Platform          string    `json:"platform"`
	Country           string    `json:"country"`
	Status            Status    `json:"status"`
	Code              string    `json:"code"`
	Price             float64   `json:"price"` // 0 when unknown
	CreatedAt         time.Time `json:"created_at"`
	ExpiresAt         time.Time `json:"expires_at"` // zero when unknown
	CanRequestAnother bool      `json:"can_request_another"`
}

// BuyOptions are the optional parameters of BuyNumber.
type BuyOptions struct {
	// MaxPrice is the highest price you accept (TRY). If the live price is higher, nothing is
	// charged and the error code is CodePriceChanged with NewPrice. 0 means no limit.
	MaxPrice float64
	// Tier buys at a price tier from GetPriceOptions.
	Tier float64
	// Scenario only works in test mode: no_sms, no_numbers, no_balance or price_changed.
	Scenario string
}

// WaitOptions are the optional parameters of WaitForSMS.
type WaitOptions struct {
	Timeout  time.Duration // default 20 minutes
	Interval time.Duration // default 5 seconds
}

// ListOptions are the optional parameters of ListOrders.
type ListOptions struct {
	Limit  int // at most 500; 0 returns all orders
	Offset int
}
