package smsvar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version of this SDK.
const Version = "1.0.0"

// DefaultBaseURL is the address of the API.
const DefaultBaseURL = "https://smsvar.com/api/"

// SandboxKey is the API key of test mode.
const SandboxKey = "sandbox"

// Languages of the error messages.
const (
	Turkish    = "tr"
	English    = "en"
	Chinese    = "zh"
	Portuguese = "pt"
	Spanish    = "es"
)

// Client calls the SMSVAR API. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	lang       string
	userAgent  string
	maxRetries int
	timeout    time.Duration
	http       *http.Client
	err        error
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL changes the API address (default DefaultBaseURL).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if !strings.HasSuffix(baseURL, "/") {
			baseURL += "/"
		}
		c.baseURL = baseURL
	}
}

// WithLang sets the language of error messages: Turkish, English (default), Chinese,
// Portuguese or Spanish.
func WithLang(lang string) Option {
	return func(c *Client) { c.lang = lang }
}

// WithTimeout sets the time limit of each request (default 30 seconds).
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) { c.timeout = timeout }
}

// WithHTTPClient uses your own *http.Client, for example with a proxy.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) { c.http = httpClient }
}

// WithUserAgent adds your app name to the User-Agent header, before smsvar-go/x.y.z.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) { c.userAgent = strings.TrimSpace(userAgent) }
}

// WithMaxRetries sets how many times read-only calls are retried on network errors,
// HTTP 429 and 5xx (default 2). Buying, cancelling, finishing and requesting another SMS
// are never retried.
func WithMaxRetries(n int) Option {
	return func(c *Client) { c.maxRetries = n }
}

// New returns a client. apiKey is on the Profile page of the panel; use SandboxKey for
// test mode. Catalog methods (ListPlatforms, ListCountries, GetPrice) work with an empty key.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:     apiKey,
		baseURL:    DefaultBaseURL,
		lang:       English,
		maxRetries: 2,
		timeout:    30 * time.Second,
		http:       &http.Client{},
	}
	for _, opt := range opts {
		opt(c)
	}
	switch c.lang {
	case Turkish, English, Chinese, Portuguese, Spanish:
	default:
		c.err = fmt.Errorf("smsvar: lang must be one of tr, en, zh, pt, es (got %q)", c.lang)
	}
	if c.timeout <= 0 {
		c.err = errors.New("smsvar: timeout must be greater than 0")
	}
	if c.http == nil {
		c.http = &http.Client{}
	}
	if c.maxRetries < 0 {
		c.maxRetries = 0
	}
	if c.userAgent != "" {
		c.userAgent += " "
	}
	c.userAgent += "smsvar-go/" + Version
	return c
}

// Sandbox returns a client in test mode: numbers are fictional, a code arrives after
// about 15 seconds and nothing is charged.
func Sandbox(opts ...Option) *Client {
	return New(SandboxKey, opts...)
}

// ListPlatforms returns the platforms on sale, most used first. ID is the platform id of
// ListCountries.
func (c *Client) ListPlatforms(ctx context.Context) ([]Platform, error) {
	data, err := c.request(ctx, "getCategories", nil, true)
	if err != nil {
		return nil, err
	}
	rows := objects(data)
	out := make([]Platform, 0, len(rows))
	for _, r := range rows {
		out = append(out, Platform{ID: int(integer(r, "id")), Name: str(r, "name")})
	}
	return out, nil
}

// ListCountries returns the countries of a platform with live price and stock.
// Recommended countries have Recommended set (1 is best).
func (c *Client) ListCountries(ctx context.Context, platformID int) ([]CountryOffer, error) {
	data, err := c.request(ctx, "getServicesLive/"+strconv.Itoa(platformID), nil, true)
	if err != nil {
		return nil, err
	}
	rows := objects(data)
	out := make([]CountryOffer, 0, len(rows))
	for _, r := range rows {
		out = append(out, CountryOffer{
			ServiceID:   int(integer(r, "id")),
			Country:     str(r, "name"),
			Price:       number(r, "price"),
			Stock:       int(integer(r, "stock")),
			Recommended: int(integer(r, "recommended")),
			ISO2:        str(r, "iso2"),
		})
	}
	return out, nil
}

// GetPrice returns the live price and stock of one country offer.
func (c *Client) GetPrice(ctx context.Context, serviceID int) (*Price, error) {
	data, err := c.request(ctx, "getServiceDetails/"+strconv.Itoa(serviceID), nil, true)
	if err != nil {
		return nil, err
	}
	r := object(data)
	id := int(integer(r, "id"))
	if id == 0 {
		id = serviceID
	}
	return &Price{ServiceID: id, Price: number(r, "price"), Stock: int(integer(r, "stock"))}, nil
}

// GetBalance returns the balance of the account.
func (c *Client) GetBalance(ctx context.Context) (*Balance, error) {
	data, err := c.keyed(ctx, "getBalance", nil, true)
	if err != nil {
		return nil, err
	}
	r := object(data)
	return &Balance{Balance: number(r, "balance"), TotalSpent: number(r, "total_spent")}, nil
}

// GetPriceOptions returns the optional price tiers of an offer. Pass a tier's Tier to
// BuyNumber to pay that price.
func (c *Client) GetPriceOptions(ctx context.Context, serviceID int) (*PriceOptions, error) {
	data, err := c.keyed(ctx, "getServiceOffers/"+strconv.Itoa(serviceID), nil, true)
	if err != nil {
		return nil, err
	}
	r := object(data)
	options := &PriceOptions{AutoPrice: number(r, "auto_price"), Tiers: []PriceTier{}}
	for _, t := range objects(r["tiers"]) {
		options.Tiers = append(options.Tiers, PriceTier{Tier: number(t, "tier_key"), Price: number(t, "price"), Stock: int(integer(t, "stock"))})
	}
	return options, nil
}

// BuyNumber buys a number; the price is taken from your balance. opts may be nil.
// It is never retried automatically: if it fails with a network error, check ListOrders
// before buying again.
func (c *Client) BuyNumber(ctx context.Context, serviceID int, opts *BuyOptions) (*Order, error) {
	query := url.Values{}
	if opts != nil {
		if opts.MaxPrice < 0 || math.IsNaN(opts.MaxPrice) {
			return nil, errors.New("smsvar: MaxPrice must not be negative (0 means no limit)")
		}
		if opts.MaxPrice > 0 {
			query.Set("max_price", decimal(opts.MaxPrice))
		}
		if opts.Tier > 0 {
			query.Set("tier", decimal(opts.Tier))
		}
		if opts.Scenario != "" {
			query.Set("scenario", opts.Scenario)
		}
	}
	data, err := c.keyed(ctx, "getNumber/"+strconv.Itoa(serviceID), query, false)
	if err != nil {
		return nil, err
	}
	r := object(data)
	return &Order{
		OrderID:     integer(r, "number_id"),
		PhoneNumber: str(r, "number"),
		Price:       number(r, "price"),
		ExpiresAt:   unix(r, "expires_at"),
	}, nil
}

// GetSMS returns the state of an order and the code if it arrived. Poll every 5 to 10 seconds.
func (c *Client) GetSMS(ctx context.Context, orderID int64) (*SMS, error) {
	data, err := c.keyed(ctx, "getMessage/"+strconv.FormatInt(orderID, 10), nil, true)
	if err != nil {
		return nil, err
	}
	r := object(data)
	id := integer(r, "id")
	if id == 0 {
		id = orderID
	}
	sms := &SMS{
		OrderID:           id,
		Status:            status(r),
		Code:              str(r, "code"),
		Messages:          []Message{},
		CanRequestAnother: integer(r, "can_repeat") == 1,
		ExpiresAt:         unix(r, "expires_at"),
	}
	for _, m := range objects(r["messages"]) {
		sms.Messages = append(sms.Messages, Message{Code: str(m, "code"), Text: str(m, "text"), Date: str(m, "date")})
	}
	return sms, nil
}

// WaitForSMS polls GetSMS until the code arrives. opts may be nil.
//
// It fails with CodeOrderCancelled if the order is cancelled or expires (its price is
// refunded to the balance), with CodeTimeout after opts.Timeout and with the context's
// error when ctx is done.
func (c *Client) WaitForSMS(ctx context.Context, orderID int64, opts *WaitOptions) (*SMS, error) {
	timeout, interval := 20*time.Minute, 5*time.Second
	if opts != nil && opts.Timeout > 0 {
		timeout = opts.Timeout
	}
	if opts != nil && opts.Interval > 0 {
		interval = opts.Interval
	}
	deadline := time.Now().Add(timeout)
	for {
		sms, err := c.GetSMS(ctx, orderID)
		if err != nil {
			return nil, err
		}
		switch sms.Status {
		case StatusReceived:
			return sms, nil
		case StatusCancelled:
			return nil, &Error{Code: CodeOrderCancelled, Message: "The order was cancelled or expired; its price was refunded to the balance."}
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, &Error{Code: CodeTimeout, Message: "No SMS arrived within " + timeout.String() + "."}
		}
		if interval < left {
			left = interval
		}
		if err := sleep(ctx, left); err != nil {
			return nil, err
		}
	}
}

// RequestAnotherSMS asks for one more SMS to the same number at no extra cost (when
// CanRequestAnother is true).
func (c *Client) RequestAnotherSMS(ctx context.Context, orderID int64) error {
	_, err := c.keyed(ctx, "requestAnotherSms/"+strconv.FormatInt(orderID, 10), nil, false)
	return err
}

// FinishOrder closes an order after using its code.
func (c *Client) FinishOrder(ctx context.Context, orderID int64) error {
	_, err := c.keyed(ctx, "finishActivation/"+strconv.FormatInt(orderID, 10), nil, false)
	return err
}

// CancelOrder cancels an order that has no code and refunds its price to the balance.
//
// It is allowed from 2 to 10 minutes after purchase. Before that the error code is
// CodeCancelTooEarly with RetryAfter; an order without a code is cancelled automatically
// when it expires.
func (c *Client) CancelOrder(ctx context.Context, orderID int64) error {
	_, err := c.keyed(ctx, "cancelNumber/"+strconv.FormatInt(orderID, 10), nil, false)
	return err
}

// ListOrders returns your orders, newest first. opts may be nil to get all orders.
func (c *Client) ListOrders(ctx context.Context, opts *ListOptions) ([]OrderInfo, error) {
	query := url.Values{}
	if opts != nil && opts.Limit > 0 {
		limit, offset := opts.Limit, opts.Offset
		if limit > 500 {
			limit = 500
		}
		if offset < 0 {
			offset = 0
		}
		query.Set("limit", strconv.Itoa(limit))
		query.Set("offset", strconv.Itoa(offset))
	}
	data, err := c.keyed(ctx, "getActivations", query, true)
	if err != nil {
		return nil, err
	}
	rows := objects(object(data)["data"])
	out := make([]OrderInfo, 0, len(rows))
	for _, x := range rows {
		out = append(out, OrderInfo{
			OrderID:           integer(x, "id"),
			PhoneNumber:       str(x, "number"),
			ServiceID:         int(integer(x, "service_id")),
			Platform:          str(x, "category_name"),
			Country:           str(x, "service_name"),
			Status:            status(x),
			Code:              str(x, "message"),
			Price:             number(x, "buy_price"),
			CreatedAt:         unix(x, "time"),
			ExpiresAt:         unix(x, "expires_at"),
			CanRequestAnother: integer(x, "can_repeat") == 1,
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- HTTP

func (c *Client) keyed(ctx context.Context, path string, query url.Values, retry bool) (interface{}, error) {
	if c.err == nil && c.apiKey == "" {
		return nil, &Error{Code: CodeInvalidAPIKey, Message: "This method needs an API key. Get it on the Profile page of the panel."}
	}
	return c.request(ctx, url.PathEscape(c.apiKey)+"/"+path, query, retry)
}

func (c *Client) request(ctx context.Context, path string, query url.Values, retry bool) (interface{}, error) {
	if c.err != nil {
		return nil, c.err
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("lang", c.lang)
	target := c.baseURL + path + "?" + query.Encode()
	attempts := 1
	if retry {
		attempts += c.maxRetries
	}
	for attempt := 0; ; attempt++ {
		data, err := c.send(ctx, target)
		if err == nil {
			return data, nil
		}
		var e *Error
		temporary := errors.As(err, &e) && (e.Code == CodeNetworkError || e.HTTPStatus == http.StatusTooManyRequests ||
			e.HTTPStatus >= 500)
		if !temporary || attempt >= attempts-1 || ctx.Err() != nil {
			return nil, err
		}
		if sleep(ctx, time.Duration(500<<uint(attempt))*time.Millisecond) != nil {
			return nil, err
		}
	}
}

func (c *Client) send(ctx context.Context, target string) (interface{}, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("smsvar: invalid base URL %q", c.baseURL)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, networkError(ctx, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, networkError(ctx, err)
	}
	return decode(res.StatusCode, body)
}

// networkError drops the request URL (it contains the API key) from the cause.
func networkError(ctx context.Context, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	reason := err.Error()
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		reason = "timed out"
	} else if errors.Is(err, context.Canceled) {
		reason = "cancelled"
	}
	return &Error{Code: CodeNetworkError, Message: "Could not reach the SMSVAR API: " + reason, Err: err}
}

var (
	htmlTags   = regexp.MustCompile(`<[^>]+>`)
	whitespace = regexp.MustCompile(`\s+`)
)

func decode(status int, body []byte) (interface{}, error) {
	text := strings.TrimSpace(string(body))
	var data interface{}
	if text != "" {
		dec := json.NewDecoder(strings.NewReader(text))
		dec.UseNumber()
		if dec.Decode(&data) != nil {
			data = nil
		}
	}
	if data == nil {
		snippet := []rune(strings.TrimSpace(whitespace.ReplaceAllString(htmlTags.ReplaceAllString(text, " "), " ")))
		if len(snippet) > 160 {
			snippet = snippet[:160]
		}
		message := string(snippet)
		if message == "" {
			message = "empty body"
		}
		if strings.Contains(text, "One moment") {
			message += " The request may have been blocked by a firewall; send a descriptive User-Agent."
		}
		return nil, &Error{Code: CodeInvalidResponse, Message: fmt.Sprintf("Unexpected response (HTTP %d): %s", status, message), HTTPStatus: status}
	}
	if obj, ok := data.(map[string]interface{}); ok {
		code, _ := obj["error_code"].(string)
		errText, _ := obj["error"].(string)
		failed := obj["success"] == false || strings.TrimSpace(errText) != ""
		if code != "" || failed || status >= 400 {
			message := fmt.Sprintf("Request failed (HTTP %d).", status)
			for _, key := range []string{"message", "error", "title"} {
				if s, ok := obj[key].(string); ok && strings.TrimSpace(s) != "" {
					message = s
					break
				}
			}
			if code == "" {
				code = CodeRequestFailed
				if status >= 400 {
					code = CodeHTTPError
				}
			}
			return nil, &Error{Code: code, Message: message, HTTPStatus: status, Response: obj}
		}
	} else if status >= 400 {
		return nil, &Error{Code: CodeHTTPError, Message: fmt.Sprintf("Request failed (HTTP %d).", status), HTTPStatus: status}
	}
	return data, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func object(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return map[string]interface{}{}
}

func objects(v interface{}) []map[string]interface{} {
	list, _ := v.([]interface{})
	out := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}

func integer(m map[string]interface{}, key string) int64 {
	v, _ := toInt(m[key])
	return v
}

func number(m map[string]interface{}, key string) float64 {
	v, _ := toFloat(m[key])
	return v
}

func str(m map[string]interface{}, key string) string {
	return toString(m[key])
}

func unix(m map[string]interface{}, key string) time.Time {
	if v := integer(m, key); v > 0 {
		return time.Unix(v, 0)
	}
	return time.Time{}
}

func status(m map[string]interface{}) Status {
	switch integer(m, "status") {
	case 1:
		return StatusReceived
	case -1:
		return StatusCancelled
	}
	return StatusWaiting
}

func decimal(v float64) string {
	return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', -1, 64)
}
