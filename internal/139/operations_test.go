package yun139

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestListAllPersonalUsesCursor(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/file/list" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Mcloud-Sign") == "" {
			t.Error("missing Mcloud-Sign header")
		}
		var request personalListRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		switch calls.Add(1) {
		case 1:
			if request.PageInfo.PageCursor != "" {
				t.Errorf("first cursor = %q", request.PageInfo.PageCursor)
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"fileId":"one","name":"one.txt","size":1,"type":"file","createdAt":"2026-01-02T03:04:05.000+08:00","updatedAt":"2026-01-02T03:04:05.000+08:00"}],"nextPageCursor":"next"}}`))
		case 2:
			if request.PageInfo.PageCursor != "next" {
				t.Errorf("second cursor = %q", request.PageInfo.PageCursor)
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"fileId":"two","name":"folder","type":"folder","createdAt":"2026-01-02T03:04:05.000+08:00","updatedAt":"2026-01-02T03:04:05.000+08:00"}],"nextPageCursor":""}}`))
		default:
			t.Errorf("unexpected request")
		}
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	items, err := client.ListAll(context.Background(), ListRequest{Space: PersonalNew, ParentID: "/", PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "one" || !items[1].IsDir {
		t.Fatalf("items = %#v", items)
	}
}

func TestListGroupPreservesPathAndPagination(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/orchestration/group-rebuild/content/v1.0/queryGroupContentList" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var request groupListRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if request.CatalogID != "child" || request.Path != "root/child" || request.StartNumber != 101 || request.EndNumber != 150 {
			t.Errorf("request = %#v", request)
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"getGroupContentResult":{"parentCatalogID":"root:/parent","nodeCount":150,"catalogList":[],"contentList":[]}}}`))
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	result, err := client.List(context.Background(), ListRequest{Space: Group, CloudID: "cloud", ParentID: "child", ParentPath: "root", StartNumber: 101, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Complete || result.NextStart != 151 || result.Path != "root:/parent" {
		t.Fatalf("result = %#v", result)
	}
}

func TestQuotaAndAPIError(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("denied"))
			return
		}
		var request quotaRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		if request.UserDomainID != "domain" {
			t.Errorf("userDomainId = %q", request.UserDomainID)
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"diskSize":10,"freeDiskSize":4}}`))
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	quota, err := client.Quota(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if quota.TotalBytes != 10*megabyte || quota.UsedBytes != 6*megabyte {
		t.Fatalf("quota = %#v", quota)
	}

	fail.Store(true)
	_, err = client.DownloadURL(context.Background(), LinkRequest{Space: PersonalNew, Object: ObjectRef{ID: "file"}})
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusForbidden {
		t.Fatalf("error = %#v", err)
	}
}

func TestFamilyQuotaMatchesDriverAuthenticationHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Basic token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("X-SvcType"); got != "2" {
			t.Errorf("X-SvcType = %q", got)
		}
		parts := strings.Split(r.Header.Get("Mcloud-Sign"), ",")
		if len(parts) != 3 || !regexp.MustCompile(`^[A-Za-z0-9]{16}$`).MatchString(parts[1]) {
			t.Errorf("Mcloud-Sign nonce = %q", r.Header.Get("Mcloud-Sign"))
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"diskSize":10,"freeDiskSize":4}}`))
	}))
	defer server.Close()

	client, err := New(Options{
		Credentials: Credentials{Authorization: "Basic token", Account: "account", UserDomainID: "domain"},
		Endpoints:   Endpoints{User: server.URL},
		Random:      strings.NewReader(strings.Repeat("\xff", 64)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Quota(context.Background(), Family); err != nil {
		t.Fatal(err)
	}
}

func TestContextCancellationStopsRequest(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer func() {
		close(release)
		server.Close()
	}()

	client := testClient(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.List(ctx, ListRequest{Space: PersonalNew, ParentID: "/"})
		done <- err
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request did not stop after context cancellation")
	}
}

func TestExplicitFalseResponseIsRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false}`))
	}))
	defer server.Close()

	client := testClient(t, server.URL)
	err := client.CreateFolder(context.Background(), MutationRequest{Space: PersonalNew, Target: ObjectRef{ID: "root"}, Name: "folder"})
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.Message != "provider rejected request" {
		t.Fatalf("error = %#v", err)
	}
}

func TestNewAllowsAnonymousShareClient(t *testing.T) {
	client, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if client == nil {
		t.Fatal("client is nil")
	}
}

func testClient(t *testing.T, host string) *Client {
	t.Helper()
	client, err := New(Options{
		Credentials: Credentials{Authorization: "token", Account: "account", UserDomainID: "domain"},
		Hosts:       Hosts{Personal: host, Family: host, Group: host},
		Endpoints:   Endpoints{Legacy: host, User: host, Adapter: host, Share: host},
		Now:         func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) },
		Random:      strings.NewReader(strings.Repeat("x", 1024)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}
