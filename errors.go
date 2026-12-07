package smsvar

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Error codes returned by the API.
const (
	CodeInvalidAPIKey          = "invalid_api_key"
	CodeAccountRestricted      = "account_restricted"
	CodeServiceNotFound        = "service_not_found"
	CodeServiceUnavailable     = "service_unavailable"
	CodeNoNumbers              = "no_numbers"
	CodeTierUnavailable        = "tier_unavailable"
	CodePriceChanged           = "price_changed"
	CodeInsufficientBalance    = "insufficient_balance"
	CodeTemporarilyUnavailable = "temporarily_unavailable"
	CodeInternalError          = "internal_error"
	CodeOrderNotFound          = "order_not_found"
	CodeOrderExpired           = "order_expired"
	CodeAlreadyCompleted       = "already_completed"
	CodeAlreadyCancelled       = "already_cancelled"
	CodeCancelTooEarly         = "cancel_too_early"
	CodeCancelWindowClosed     = "cancel_window_closed"
	CodeCancelNotAllowed       = "cancel_not_allowed"
	CodeCancelFailed           = "cancel_failed"
	CodeRepeatNotAvailable     = "repeat_not_available"
	CodeRepeatFailed           = "repeat_failed"
	CodeFinishNotAllowed       = "finish_not_allowed"
	CodeNotSupported           = "not_supported"
	CodeInvalidParameter       = "invalid_parameter"
)

// Error codes set by the SDK.
const (
	CodeTimeout         = "timeout"          // WaitForSMS: no SMS within the timeout
	CodeOrderCancelled  = "order_cancelled"  // WaitForSMS: the order was cancelled or expired
	CodeNetworkError    = "network_error"    // the API could not be reached
	CodeInvalidResponse = "invalid_response" // the API did not answer with JSON
	CodeHTTPError       = "http_error"       // HTTP 4xx/5xx without an error code
	CodeRequestFailed   = "request_failed"   // a failed response without an error code
)

// Error is returned for every failed request. Branch on Code; Message is human-readable
// and follows the client language.
type Error struct {
	Code       string
	Message    string
	HTTPStatus int                    // 0 when no response was received
	Response   map[string]interface{} // raw JSON body of the error response
	Err        error                  // underlying cause of network errors
}

func (e *Error) Error() string {
	return "smsvar: " + e.Message + " (" + e.Code + ")"
}

// Unwrap returns the underlying cause, so errors.Is(err, context.DeadlineExceeded) works.
func (e *Error) Unwrap() error { return e.Err }

// NewPrice is the current price for CodePriceChanged; buy again with it as MaxPrice to accept it.
func (e *Error) NewPrice() float64 {
	if v, ok := e.number("new_price"); ok {
		return v
	}
	v, _ := e.number("yeni_fiyat")
	return v
}

// RetryAfter is the time until the order can be cancelled, for CodeCancelTooEarly.
func (e *Error) RetryAfter() time.Duration {
	v, _ := e.number("retry_after")
	return time.Duration(v * float64(time.Second))
}

// Price is the price of the number, for CodeInsufficientBalance.
func (e *Error) Price() float64 {
	v, _ := e.number("price")
	return v
}

// Balance is the balance at the time of the request, for CodeInsufficientBalance.
func (e *Error) Balance() float64 {
	v, _ := e.number("balance")
	return v
}

func (e *Error) number(key string) (float64, bool) {
	if e.Response == nil {
		return 0, false
	}
	return toFloat(e.Response[key])
}

// ErrorCode returns the code of an *Error in err's chain, or "" for other errors.
func ErrorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func toFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func toInt(v interface{}) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i, true
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return i, true
		}
	}
	f, ok := toFloat(v)
	return int64(f), ok
}

func toString(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}
