package smsvar_test

// Tests against the mock API (testdata/mock_server.py, started automatically; needs python3).
// Set SMSVAR_MOCK_URL (for example http://127.0.0.1:8787/api/) to use a running mock instead.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smsvar/smsvar-go"
)

var base string

func TestMain(m *testing.M) {
	base = os.Getenv("SMSVAR_MOCK_URL")
	var cmd *exec.Cmd
	if base == "" {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		listener.Close()
		python := os.Getenv("PYTHON")
		if python == "" {
			python = "python3"
		}
		cmd = exec.Command(python, filepath.Join("testdata", "mock_server.py"), strconv.Itoa(port))
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "start mock server:", err)
			os.Exit(1)
		}
		base = fmt.Sprintf("http://127.0.0.1:%d/api/", port)
		ready := false
		for i := 0; i < 100 && !ready; i++ {
			if res, err := http.Get(base + "getCategories"); err == nil {
				res.Body.Close()
				ready = true
			} else {
				time.Sleep(50 * time.Millisecond)
			}
		}
		if !ready {
			cmd.Process.Kill()
			fmt.Fprintln(os.Stderr, "mock server did not start")
			os.Exit(1)
		}
	}
	code := m.Run()
	if cmd != nil {
		cmd.Process.Kill()
		cmd.Wait()
	}
	os.Exit(code)
}

var ctx = context.Background()

func client(key string, opts ...smsvar.Option) *smsvar.Client {
	return smsvar.New(key, append([]smsvar.Option{smsvar.WithBaseURL(base)}, opts...)...)
}

type request struct {
	Path      string            `json:"path"`
	Query     map[string]string `json:"query"`
	UserAgent string            `json:"user_agent"`
	Count     int               `json:"count"`
}

func lastRequest(t *testing.T) request {
	t.Helper()
	res, err := http.Get(strings.TrimSuffix(base, "api/") + "__last")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var r request
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	return r
}

func wantCode(t *testing.T, err error, code string) *smsvar.Error {
	t.Helper()
	var e *smsvar.Error
	if !errors.As(err, &e) {
		t.Fatalf("want error %s, got %v", code, err)
	}
	if e.Code != code {
		t.Fatalf("want error %s, got %s: %s", code, e.Code, e.Message)
	}
	return e
}

func equal(t *testing.T, got, want interface{}) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPlatforms(t *testing.T) {
	platforms, err := client("").ListPlatforms(ctx)
	must(t, err)
	equal(t, platforms[0], smsvar.Platform{ID: 3, Name: "Whatsapp"})
}

func TestCountries(t *testing.T) {
	offers, err := client("").ListCountries(ctx, 3)
	must(t, err)
	equal(t, len(offers), 4)
	equal(t, offers[2], smsvar.CountryOffer{ServiceID: 1146, Country: "Indonesia", Price: 27.26, Stock: 1520, Recommended: 1, ISO2: "ID"})
	equal(t, offers[3], smsvar.CountryOffer{ServiceID: 5000, Country: "Kenya", Price: 20.1, Stock: 40})
	none, err := client("").ListCountries(ctx, 99)
	must(t, err)
	equal(t, len(none), 0)
}

func TestPriceAndOptions(t *testing.T) {
	price, err := client("").GetPrice(ctx, 1146)
	must(t, err)
	equal(t, *price, smsvar.Price{ServiceID: 1146, Price: 27.26, Stock: 1520})
	_, err = client("").GetPrice(ctx, 424242)
	wantCode(t, err, smsvar.CodeServiceNotFound)
	options, err := client("TESTKEY").GetPriceOptions(ctx, 1146)
	must(t, err)
	equal(t, options.AutoPrice, 27.26)
	equal(t, options.Tiers, []smsvar.PriceTier{{Tier: 0.1, Price: 27.26, Stock: 100}, {Tier: 0.25, Price: 43.62, Stock: 20}})
}

func TestBalance(t *testing.T) {
	balance, err := client("TESTKEY").GetBalance(ctx)
	must(t, err)
	equal(t, *balance, smsvar.Balance{Balance: 250, TotalSpent: 1240.5})
}

func TestInvalidKey(t *testing.T) {
	_, err := client("WRONG").GetBalance(ctx)
	wantCode(t, err, smsvar.CodeInvalidAPIKey)
	_, err = client("WRONG").ListOrders(ctx, nil)
	wantCode(t, err, smsvar.CodeInvalidAPIKey)
	_, err = client("").GetBalance(ctx)
	wantCode(t, err, smsvar.CodeInvalidAPIKey)
	equal(t, smsvar.ErrorCode(err), smsvar.CodeInvalidAPIKey)
	equal(t, smsvar.ErrorCode(errors.New("other")), "")
}

func TestRestricted(t *testing.T) {
	_, err := client("RESTRICTED").GetBalance(ctx)
	e := wantCode(t, err, smsvar.CodeAccountRestricted)
	equal(t, e.HTTPStatus, 403)
	equal(t, e.Response["error"], "account_restricted")
}

func TestHTMLResponse(t *testing.T) {
	_, err := client("HTMLKEY", smsvar.WithMaxRetries(0)).GetBalance(ctx)
	e := wantCode(t, err, smsvar.CodeInvalidResponse)
	equal(t, e.HTTPStatus, 503)
	if !strings.Contains(e.Message, "firewall") {
		t.Fatal(e.Message)
	}
}

func TestBusyAnswer(t *testing.T) {
	before := lastRequest(t).Count
	_, err := client("BUSYKEY", smsvar.WithMaxRetries(1)).GetBalance(ctx)
	e := wantCode(t, err, smsvar.CodeTemporarilyUnavailable)
	equal(t, e.HTTPStatus, 503)
	equal(t, lastRequest(t).Count-before, 2)
	_, err = client("BUSYKEY", smsvar.WithMaxRetries(2)).BuyNumber(ctx, 1146, nil)
	wantCode(t, err, smsvar.CodeTemporarilyUnavailable)
	equal(t, lastRequest(t).Count-before, 3)
}

func TestPriceChanged(t *testing.T) {
	_, err := client("TESTKEY").BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: 10})
	e := wantCode(t, err, smsvar.CodePriceChanged)
	equal(t, e.NewPrice(), 27.26)
}

func TestBuyErrors(t *testing.T) {
	c := client("TESTKEY")
	_, err := c.BuyNumber(ctx, 7001, nil)
	wantCode(t, err, smsvar.CodeNoNumbers)
	_, err = c.BuyNumber(ctx, 9000, nil)
	e := wantCode(t, err, smsvar.CodeInsufficientBalance)
	equal(t, []float64{e.Price(), e.Balance()}, []float64{300, 250})
	_, err = c.BuyNumber(ctx, 1146, &smsvar.BuyOptions{Tier: 0.3})
	wantCode(t, err, smsvar.CodeTierUnavailable)
	_, err = c.BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: -1})
	if err == nil || smsvar.ErrorCode(err) != "" {
		t.Fatalf("want argument error, got %v", err)
	}
}

func TestBuyAndWait(t *testing.T) {
	c := client("TESTKEY")
	order, err := c.BuyNumber(ctx, 1146, &smsvar.BuyOptions{MaxPrice: 40})
	must(t, err)
	if order.OrderID <= 0 {
		t.Fatal(order.OrderID)
	}
	equal(t, []interface{}{order.PhoneNumber, order.Price, order.ExpiresAt.Unix()}, []interface{}{"6281234567890", 27.26, int64(1796413472)})
	equal(t, lastRequest(t).Query["max_price"], "40")
	sms, err := c.WaitForSMS(ctx, order.OrderID, &smsvar.WaitOptions{Timeout: 10 * time.Second, Interval: 50 * time.Millisecond})
	must(t, err)
	equal(t, sms.Status, smsvar.StatusReceived)
	equal(t, []interface{}{sms.Code, len(sms.Messages), sms.CanRequestAnother}, []interface{}{"482913", 1, true})
	equal(t, sms.Messages[0], smsvar.Message{Code: "482913", Text: "Your WhatsApp code: 482-913", Date: "2026-12-05 21:31:05"})
	must(t, c.FinishOrder(ctx, order.OrderID))
}

func TestTierBuy(t *testing.T) {
	order, err := client("TESTKEY").BuyNumber(ctx, 1146, &smsvar.BuyOptions{Tier: 0.25})
	must(t, err)
	equal(t, order.Price, 43.62)
	equal(t, lastRequest(t).Query["tier"], "0.25")
}

func TestCancel(t *testing.T) {
	c := client("TESTKEY")
	e := wantCode(t, c.CancelOrder(ctx, 601), smsvar.CodeCancelTooEarly)
	equal(t, e.RetryAfter(), 42*time.Second)
	wantCode(t, c.CancelOrder(ctx, 603), smsvar.CodeAlreadyCompleted)
	must(t, c.CancelOrder(ctx, 602))
}

func TestCancelledAndTimeout(t *testing.T) {
	c := client("TESTKEY")
	sms, err := c.GetSMS(ctx, 777)
	must(t, err)
	equal(t, sms.Status, smsvar.StatusCancelled)
	_, err = c.WaitForSMS(ctx, 777, &smsvar.WaitOptions{Interval: 50 * time.Millisecond})
	wantCode(t, err, smsvar.CodeOrderCancelled)
	_, err = c.WaitForSMS(ctx, 888, &smsvar.WaitOptions{Timeout: 300 * time.Millisecond, Interval: 50 * time.Millisecond})
	wantCode(t, err, smsvar.CodeTimeout)
	_, err = c.GetSMS(ctx, 404)
	wantCode(t, err, smsvar.CodeOrderNotFound)
}

func TestContextCancel(t *testing.T) {
	cancelled, cancel := context.WithCancel(ctx)
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	_, err := client("TESTKEY").WaitForSMS(cancelled, 888, &smsvar.WaitOptions{Interval: 50 * time.Millisecond})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	_, err = client("TESTKEY").GetBalance(cancelled)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestMinimalSMS(t *testing.T) {
	sms, err := client("TESTKEY").GetSMS(ctx, 555)
	must(t, err)
	equal(t, *sms, smsvar.SMS{OrderID: 555, Status: smsvar.StatusReceived, Code: "1234", Messages: []smsvar.Message{}})
}

func TestFinishAndRepeat(t *testing.T) {
	c := client("TESTKEY")
	wantCode(t, c.FinishOrder(ctx, 605), smsvar.CodeFinishNotAllowed)
	wantCode(t, c.RequestAnotherSMS(ctx, 606), smsvar.CodeRepeatNotAvailable)
	must(t, c.RequestAnotherSMS(ctx, 607))
}

func TestOrders(t *testing.T) {
	c := client("TESTKEY")
	orders, err := c.ListOrders(ctx, &smsvar.ListOptions{Limit: 2})
	must(t, err)
	equal(t, len(orders), 2)
	equal(t, []interface{}{orders[1].OrderID, orders[1].Status, orders[1].Code, orders[1].Price}, []interface{}{int64(123457), smsvar.StatusReceived, "482913", 27.26})
	equal(t, []interface{}{orders[0].Status, orders[0].Code}, []interface{}{smsvar.StatusWaiting, ""})
	equal(t, lastRequest(t).Query, map[string]string{"limit": "2", "offset": "0", "lang": "en"})
	rows, err := c.ListOrders(ctx, nil)
	must(t, err)
	equal(t, []interface{}{rows[2].Status, rows[2].Price, rows[2].ExpiresAt.IsZero(), rows[2].Platform}, []interface{}{smsvar.StatusCancelled, 0.0, true, "Telegram"})
}

func TestUserAgentAndLang(t *testing.T) {
	_, err := client("TESTKEY", smsvar.WithUserAgent("my-app/2.0"), smsvar.WithLang(smsvar.Turkish)).GetBalance(ctx)
	must(t, err)
	r := lastRequest(t)
	equal(t, r.UserAgent, "my-app/2.0 smsvar-go/"+smsvar.Version)
	equal(t, r.Query["lang"], "tr")
	_, err = client("TESTKEY", smsvar.WithLang("de")).GetBalance(ctx)
	if err == nil || !strings.Contains(err.Error(), "lang") {
		t.Fatalf("want lang error, got %v", err)
	}
}

func TestNetworkError(t *testing.T) {
	c := smsvar.New("SECRETKEY", smsvar.WithBaseURL("http://127.0.0.1:9/api/"), smsvar.WithMaxRetries(0), smsvar.WithTimeout(2*time.Second))
	_, err := c.GetBalance(ctx)
	wantCode(t, err, smsvar.CodeNetworkError)
	for e := err; e != nil; e = errors.Unwrap(e) {
		if strings.Contains(e.Error(), "SECRETKEY") {
			t.Fatalf("API key in error: %v", e)
		}
	}
}

func TestTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	c := smsvar.New("TESTKEY", smsvar.WithBaseURL("http://"+listener.Addr().String()+"/api/"), smsvar.WithMaxRetries(0), smsvar.WithTimeout(200*time.Millisecond))
	_, err = c.GetBalance(ctx)
	e := wantCode(t, err, smsvar.CodeNetworkError)
	if !strings.Contains(e.Message, "timed out") || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want timeout, got %v", err)
	}
}

func TestJSON(t *testing.T) {
	b, err := json.Marshal(smsvar.Platform{ID: 3, Name: "Whatsapp"})
	must(t, err)
	equal(t, string(b), `{"id":3,"name":"Whatsapp"}`)
}
