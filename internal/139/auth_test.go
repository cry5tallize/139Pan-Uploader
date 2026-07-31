package yun139

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestParseAuthorization(t *testing.T) {
	expiry := time.Unix(1_900_000_000, 0)
	value := base64.StdEncoding.EncodeToString([]byte("pc:account:a|b|c|" + stringInt(expiry.UnixMilli())))
	parts, err := parseAuthorization("Basic " + value)
	if err != nil {
		t.Fatal(err)
	}
	if parts.account != "account" || !parts.expiresAt.Equal(expiry) {
		t.Fatalf("parts = %+v", parts)
	}
	bad := base64.StdEncoding.EncodeToString([]byte("pc:account:a|b|c|invalid"))
	if _, err := parseAuthorization(bad); err == nil {
		t.Fatal("invalid expiry unexpectedly accepted")
	}
}

func TestRefreshUsesInjectedClientAndNow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	oldToken := "a|b|c|" + stringInt(now.Add(time.Hour).UnixMilli())
	authorization := base64.StdEncoding.EncodeToString([]byte("pc:account:" + oldToken))
	called := false
	httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		if req.Context() == context.Background() {
			t.Fatal("request did not retain caller context")
		}
		body, _ := io.ReadAll(req.Body)
		if !strings.Contains(string(body), "<token>"+oldToken+"</token>") {
			t.Fatalf("refresh body = %s", body)
		}
		newToken := "d|e|f|" + stringInt(now.Add(30*24*time.Hour).UnixMilli())
		return response(http.StatusOK, "<root><return>0</return><token>"+newToken+"</token></root>"), nil
	})}
	client, err := New(Options{RestyClient: resty.NewWithClient(httpClient), Now: func() time.Time { return now }, Credentials: Credentials{Authorization: authorization}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), struct{}{}, "value")
	credentials, err := client.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !called || credentials.Account != "account" || credentials.Authorization == authorization {
		t.Fatalf("credentials = %+v, called = %v", credentials, called)
	}
}

func TestPasswordLoginDoesNotMutateRedirectPolicy(t *testing.T) {
	originalPolicy := func(*http.Request, []*http.Request) error { return nil }
	httpClient := &http.Client{
		CheckRedirect: originalPolicy,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header: http.Header{
					"Location":   {"https://mail.10086.cn/?sid=sid-value&cguid=cguid-value"},
					"Set-Cookie": {"RMKEY=new-value; Path=/"},
				},
				Body:    io.NopCloser(strings.NewReader("")),
				Request: req,
			}, nil
		}),
	}
	client, err := New(Options{RestyClient: resty.NewWithClient(httpClient), Now: time.Now, Credentials: Credentials{Username: "user", Password: "password", MailCookies: "RMKEY=old-value"}})
	if err != nil {
		t.Fatal(err)
	}
	_, cookies, err := client.passwordLogin(context.Background(), client.Credentials())
	if err != nil {
		t.Fatal(err)
	}
	if cookieValue(cookies, "RMKEY") != "new-value" {
		t.Fatalf("cookies = %q", cookies)
	}
	if httpClient.CheckRedirect == nil {
		t.Fatal("injected client's redirect policy was mutated")
	}
}

func TestDiscoverRoutesNormalizesAuthorizationAndUsesInjectedDependencies(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	token := "a|b|c|" + stringInt(now.Add(30*24*time.Hour).UnixMilli())
	authorization := base64.StdEncoding.EncodeToString([]byte("pc:account:" + token))
	httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("Authorization"); got != "Basic "+authorization {
			t.Fatalf("Authorization = %q", got)
		}
		if got := req.Header.Get("Mcloud-Sign"); !strings.HasPrefix(got, now.Format("2006-01-02 15:04:05")+",") {
			t.Fatalf("Mcloud-Sign = %q", got)
		}
		return response(http.StatusOK, `{"success":true,"data":{"routePolicyList":[{"modName":"personal","httpsUrl":"https://personal.example/"},{"modName":"family","httpsUrl":"https://family.example"},{"modName":"group","httpsUrl":"https://group.example"}]}}`), nil
	})}
	client, err := New(Options{
		RestyClient: resty.NewWithClient(httpClient),
		Now:         func() time.Time { return now },
		Random:      strings.NewReader(strings.Repeat("x", 16)),
		Credentials: Credentials{Authorization: "Basic " + authorization},
	})
	if err != nil {
		t.Fatal(err)
	}
	hosts, err := client.DiscoverRoutes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hosts.Personal != "https://personal.example" || client.Credentials().Authorization != authorization {
		t.Fatalf("hosts = %+v, credentials = %+v", hosts, client.Credentials())
	}
}

func TestAutoRefreshUpdatesCredentialsAndStops(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	oldToken := "a|b|c|" + stringInt(now.Add(time.Hour).UnixMilli())
	authorization := base64.StdEncoding.EncodeToString([]byte("pc:account:" + oldToken))
	newToken := "d|e|f|" + stringInt(now.Add(30*24*time.Hour).UnixMilli())
	var calls atomic.Int32
	changed := make(chan Credentials, 1)
	httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		return response(http.StatusOK, "<root><return>0</return><token>"+newToken+"</token></root>"), nil
	})}
	client, err := New(Options{
		RestyClient:         resty.NewWithClient(httpClient),
		Now:                 func() time.Time { return now },
		Credentials:         Credentials{Authorization: authorization, Account: "account"},
		AutoRefreshInterval: 5 * time.Millisecond,
		OnCredentialsChanged: func(credentials Credentials) {
			select {
			case changed <- credentials:
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.StartAutoRefresh(); err != nil {
		t.Fatal(err)
	}
	select {
	case credentials := <-changed:
		if credentials.Authorization == authorization {
			t.Fatal("authorization was not refreshed")
		}
	case <-time.After(time.Second):
		t.Fatal("automatic refresh did not update credentials")
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	callsAfterClose := calls.Load()
	time.Sleep(20 * time.Millisecond)
	if calls.Load() != callsAfterClose {
		t.Fatalf("refresh continued after Close: before=%d after=%d", callsAfterClose, calls.Load())
	}
	if err := client.StartAutoRefresh(); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("StartAutoRefresh after Close error = %v", err)
	}
}

func TestInitializeStartsAutoRefresh(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	token := "a|b|c|" + stringInt(now.Add(30*24*time.Hour).UnixMilli())
	authorization := base64.StdEncoding.EncodeToString([]byte("pc:account:" + token))
	httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(http.StatusOK, `{"success":true,"data":{"routePolicyList":[{"modName":"personal","httpsUrl":"https://personal.example"}]}}`), nil
	})}
	client, err := New(Options{
		RestyClient:         resty.NewWithClient(httpClient),
		Now:                 func() time.Time { return now },
		Random:              strings.NewReader(strings.Repeat("x", 64)),
		Credentials:         Credentials{Authorization: authorization},
		AutoRefreshInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	client.lifecycleMu.Lock()
	refreshCancel := client.refreshCancel
	client.lifecycleMu.Unlock()
	if refreshCancel == nil {
		t.Fatal("Initialize did not start automatic refresh")
	}
	if _, err := client.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	client.lifecycleMu.Lock()
	refreshCancel = client.refreshCancel
	client.lifecycleMu.Unlock()
	if refreshCancel == nil {
		t.Fatal("automatic refresh stopped unexpectedly")
	}
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func stringInt(value int64) string {
	return strconv.FormatInt(value, 10)
}
