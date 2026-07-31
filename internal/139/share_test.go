package yun139

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-resty/resty/v2"
)

func TestParseShareRefs(t *testing.T) {
	got, err := ParseShareRefs(" first ; second# pass ,third ")
	if err != nil {
		t.Fatal(err)
	}
	want := []ShareRef{
		{LinkID: "first", NodeID: "root"},
		{LinkID: "second", Password: "pass", NodeID: "root"},
		{LinkID: "third", NodeID: "root"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseShareRefs() = %#v, want %#v", got, want)
	}
}

func TestListShareEncryptedFixture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/yun-share"+shareListPath {
			t.Errorf("path = %q", request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Basic token" {
			t.Errorf("Authorization = %q", request.Header.Get("Authorization"))
		}
		var payload string
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Fatal(err)
		}
		payload = string(body)
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		plaintext, err := shareDecryptCBC(decoded[16:], shareAESKey, decoded[:16])
		if err != nil {
			t.Fatal(err)
		}
		var requestBody struct {
			Request struct {
				Account  string `json:"account"`
				LinkID   string `json:"linkID"`
				Password string `json:"passwd"`
				ParentID string `json:"pCaID"`
			} `json:"getOutLinkInfoReq"`
		}
		if err := json.Unmarshal(plaintext, &requestBody); err != nil {
			t.Fatal(err)
		}
		if requestBody.Request.LinkID != "link" || requestBody.Request.Password != "secret" || requestBody.Request.ParentID != "root" {
			t.Errorf("unexpected request: %#v", requestBody.Request)
		}
		shareWriteEncryptedFixture(t, writer, `{"success":true,"data":{"caLst":[{"caId":"folder-id","caName":"docs","udTime":"20260729112233"}],"coLst":[{"coId":"file-id","coName":"note.txt","coSize":12,"udTime":"20260729112234"}]}}`)
	}))
	defer server.Close()

	client := shareFixtureClient(t, server, Credentials{Authorization: "token", Account: "account"})
	items, err := client.ListShare(context.Background(), ShareRef{LinkID: "link", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "folder-id" || !items[0].IsDir || items[1].ID != "file-id" {
		t.Fatalf("unexpected items: %#v", items)
	}
	if items[0].Ref.Password != "secret" || strings.Contains(items[0].ID, "secret") {
		t.Fatalf("password leaked into item ID: %#v", items[0])
	}
}

func TestShareLinkPreviewDoesNotRequireAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Authorization header")
		}
		shareWriteEncryptedFixture(t, writer, `{"success":true,"data":{"contentInfo":{"presentURL":"https://preview.invalid/file"}}}`)
	}))
	defer server.Close()

	client := shareFixtureClient(t, server, Credentials{})
	got, err := client.ShareLink(context.Background(), LinkRequest{
		Object: ObjectRef{ID: "file-id"}, LinkID: "link", Password: "secret", Preview: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://preview.invalid/file" {
		t.Fatalf("ShareLink() = %q", got)
	}
}

func TestShareLinkDownloadRequiresAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		shareWriteEncryptedFixture(t, writer, `{"success":true,"data":{"contentInfo":{}}}`)
	}))
	defer server.Close()
	client := shareFixtureClient(t, server, Credentials{})
	_, err := client.ShareLink(context.Background(), LinkRequest{Object: ObjectRef{ID: "file-id"}, LinkID: "link"})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
}

func TestShareLinkAuthenticatedDownload(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		switch request.URL.Path {
		case "/yun-share" + shareContentInfoPath:
			shareWriteEncryptedFixture(t, writer, `{"success":true,"data":{"contentInfo":{"presentURL":"https://preview.invalid/file"}}}`)
		case "/yun-share" + shareDownloadPath:
			shareWriteEncryptedFixture(t, writer, `{"success":true,"data":{"downloadURL":"https://download.invalid/fallback","redrUrl":"https://download.invalid/redirect","extInfo":{"cdnDownloadUrl":"https://download.invalid/cdn"}}}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client := shareFixtureClient(t, server, Credentials{Authorization: "token", Account: "account"})
	got, err := client.ShareLink(context.Background(), LinkRequest{Object: ObjectRef{ID: "file-id"}, LinkID: "link"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://download.invalid/cdn" || requests != 2 {
		t.Fatalf("ShareLink() = %q after %d requests", got, requests)
	}
}

func TestListShareReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		shareWriteEncryptedFixture(t, writer, `{"success":false,"code":"PASSWORD_ERROR","message":"invalid password"}`)
	}))
	defer server.Close()

	client := shareFixtureClient(t, server, Credentials{Authorization: "token"})
	_, err := client.ListShare(context.Background(), ShareRef{LinkID: "link", Password: "not-in-error"})
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.Code != "PASSWORD_ERROR" {
		t.Fatalf("error = %#v, want PASSWORD_ERROR APIError", err)
	}
	if strings.Contains(err.Error(), "not-in-error") {
		t.Fatalf("error leaks password: %v", err)
	}
}

func shareFixtureClient(t *testing.T, server *httptest.Server, credentials Credentials) *Client {
	t.Helper()
	client, err := New(Options{
		RestyClient: resty.NewWithClient(server.Client()),
		Random:      bytes.NewReader(make([]byte, 16*8)),
		Credentials: credentials,
		Endpoints:   Endpoints{Share: server.URL + "/yun-share"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func shareWriteEncryptedFixture(t *testing.T, writer http.ResponseWriter, plaintext string) {
	t.Helper()
	iv := bytes.Repeat([]byte{7}, 16)
	ciphertext, err := shareEncryptCBC([]byte(plaintext), shareAESKey, iv)
	if err != nil {
		t.Fatal(err)
	}
	_, err = writer.Write([]byte(base64.StdEncoding.EncodeToString(append(iv, ciphertext...))))
	if err != nil {
		t.Fatal(err)
	}
}
