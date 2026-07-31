package yun139

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestDefaultRestyClientUsesPerformanceAndInsecureTLSSettings(t *testing.T) {
	client, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.resty.GetClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T", client.resty.GetClient().Transport)
	}
	if !transport.ForceAttemptHTTP2 || transport.MaxIdleConns != 512 || transport.MaxIdleConnsPerHost != 128 {
		t.Fatalf("unexpected performance settings: %+v", transport)
	}
	if transport.ReadBufferSize != 64<<10 || transport.WriteBufferSize != 64<<10 {
		t.Fatalf("unexpected buffer sizes: read=%d write=%d", transport.ReadBufferSize, transport.WriteBufferSize)
	}
	if transport.TLSClientConfig == nil || !transport.TLSClientConfig.InsecureSkipVerify || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unexpected TLS settings: %+v", transport.TLSClientConfig)
	}
}

func TestSlogCoversRequestAndOperationWithoutCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"success":true,"data":{"items":[],"nextPageCursor":""}}`))
	}))
	defer server.Close()

	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug}))
	const authorization = "sensitive-authorization-value"
	client, err := New(Options{
		Logger:      logger,
		Credentials: Credentials{Authorization: authorization, Account: "account"},
		Hosts:       Hosts{Personal: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.List(context.Background(), ListRequest{Space: PersonalNew, ParentID: "/"}); err != nil {
		t.Fatal(err)
	}
	logs := output.String()
	for _, expected := range []string{"调度列表请求", "开始请求", "请求成功", "列表请求完成"} {
		if !strings.Contains(logs, expected) {
			t.Fatalf("logs do not contain %q: %s", expected, logs)
		}
	}
	if strings.Contains(logs, authorization) {
		t.Fatalf("logs leaked authorization: %s", logs)
	}
}

func TestSlogIncludesSafeErrorDetails(t *testing.T) {
	const secret = "sensitive-response-value"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"success":false,"code":"FOLDER_UNAVAILABLE","message":"folder unavailable","data":{"authorization":"` + secret + `"}}`))
	}))
	defer server.Close()

	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client, err := New(Options{
		Logger:      logger,
		Credentials: Credentials{Authorization: "authorization", Account: "account"},
		Hosts:       Hosts{Personal: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.List(context.Background(), ListRequest{Space: PersonalNew, ParentID: "/"}); err == nil {
		t.Fatal("List() error = nil")
	}

	logs := output.String()
	for _, expected := range []string{"folder unavailable", "FOLDER_UNAVAILABLE"} {
		if !strings.Contains(logs, expected) {
			t.Fatalf("logs do not contain %q: %s", expected, logs)
		}
	}
	if strings.Contains(logs, secret) {
		t.Fatalf("logs leaked response body: %s", logs)
	}
}

func TestSafeErrorFieldsRemoveURLSecrets(t *testing.T) {
	err := &url.Error{
		Op:  "Post",
		URL: "https://mail.example.test/login?sid=sensitive-session-id&cguid=sensitive-guid",
		Err: errors.New("connection refused"),
	}
	var output bytes.Buffer
	slog.New(slog.NewTextHandler(&output, nil)).Error("request failed", safeErrorFields(err)...)
	logs := output.String()
	if !strings.Contains(logs, "connection refused") || !strings.Contains(logs, "mail.example.test/login") {
		t.Fatalf("logs do not contain safe error details: %s", logs)
	}
	for _, secret := range []string{"sensitive-session-id", "sensitive-guid"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("logs leaked URL secret %q: %s", secret, logs)
		}
	}
}

func TestSlogSummarizesHTTPErrorWithoutResponseBody(t *testing.T) {
	const secret = "sensitive-debug-payload"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadGateway)
		_, _ = writer.Write([]byte(`{"message":"upstream temporarily unavailable","debug":"` + secret + `"}`))
	}))
	defer server.Close()

	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client, err := New(Options{
		Logger:      logger,
		Credentials: Credentials{Authorization: "authorization", Account: "account"},
		Hosts:       Hosts{Personal: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.List(context.Background(), ListRequest{Space: PersonalNew, ParentID: "/"}); err == nil {
		t.Fatal("List() error = nil")
	}

	logs := output.String()
	if !strings.Contains(logs, "upstream temporarily unavailable") {
		t.Fatalf("logs do not contain provider error summary: %s", logs)
	}
	if strings.Contains(logs, secret) || strings.Contains(logs, `\"debug\"`) {
		t.Fatalf("logs leaked full response body: %s", logs)
	}
}

func TestDefaultRestyClientAcceptsSelfSignedHTTPSCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"success":true,"data":{"items":[],"nextPageCursor":""}}`))
	}))
	defer server.Close()

	client, err := New(Options{
		Credentials: Credentials{Authorization: "token", Account: "account"},
		Hosts:       Hosts{Personal: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.List(context.Background(), ListRequest{Space: PersonalNew, ParentID: "/"}); err != nil {
		t.Fatalf("default Resty client rejected self-signed certificate: %v", err)
	}
}
