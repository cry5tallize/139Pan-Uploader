package yun139

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

type memoryUploadSource []byte

func (s memoryUploadSource) ReadAt(buffer []byte, offset int64) (int, error) {
	if offset >= int64(len(s)) {
		return 0, io.EOF
	}
	read := copy(buffer, s[offset:])
	if read < len(buffer) {
		return read, io.EOF
	}
	return read, nil
}

func (s memoryUploadSource) Size() int64 { return int64(len(s)) }

type transportOnlyUploadSource struct {
	data        []byte
	inTransport *atomic.Bool
	earlyRead   atomic.Bool
}

func (s *transportOnlyUploadSource) ReadAt(buffer []byte, offset int64) (int, error) {
	if !s.inTransport.Load() {
		s.earlyRead.Store(true)
		return 0, errors.New("upload source was read before RoundTrip")
	}
	if offset >= int64(len(s.data)) {
		return 0, io.EOF
	}
	read := copy(buffer, s.data[offset:])
	if read < len(buffer) {
		return read, io.EOF
	}
	return read, nil
}

func (s *transportOnlyUploadSource) Size() int64 { return int64(len(s.data)) }

func TestMultipartUploadCreatesUploadsAndCompletes(t *testing.T) {
	var mu sync.Mutex
	uploaded := make(map[string]string)
	completed := false
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/file/create":
			var body struct {
				PartInfos []uploadPart `json:"partInfos"`
				SHA256    string       `json:"contentHash"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if len(body.PartInfos) != 2 || len(body.SHA256) != 64 {
				t.Fatalf("unexpected create body: %+v", body)
			}
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
				"fileId": "file-1", "fileName": "server.bin", "uploadId": "upload-1",
				"partInfos": []map[string]any{
					{"partNumber": 1, "uploadUrl": server.URL + "/parts/1"},
					{"partNumber": 2, "uploadUrl": server.URL + "/parts/2"},
				},
			}})
		case "/parts/1", "/parts/2":
			if request.Method != http.MethodPut {
				t.Fatalf("unexpected upload method: %s", request.Method)
			}
			body, err := io.ReadAll(request.Body)
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			uploaded[request.URL.Path] = string(body)
			mu.Unlock()
			writer.WriteHeader(http.StatusOK)
		case "/file/complete":
			completed = true
			writeJSON(t, writer, map[string]any{"success": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	var progress int64
	var transferred atomic.Int64
	var sending atomic.Int64
	result, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file.bin",
		PartSize: 3, URLBatchSize: 2, Source: memoryUploadSource("abcdef"),
		Progress: func(completed, total int64) {
			if total != 6 {
				t.Errorf("unexpected total: %d", total)
			}
			progress = completed
		},
		Transferred: func(bytes int64) { transferred.Add(bytes) },
		Sending:     func(completed, _ int64) { sending.Store(completed) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FileID != "file-1" || result.UploadID != "upload-1" || result.BytesWritten != 6 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if uploaded["/parts/1"] != "abc" || uploaded["/parts/2"] != "def" || !completed || progress != 6 || sending.Load() != 6 || transferred.Load() != 6 {
		t.Fatalf("unexpected upload state: uploaded=%v completed=%v progress=%d sending=%d transferred=%d", uploaded, completed, progress, sending.Load(), transferred.Load())
	}
}

func TestUploadReportsSendingBeforePartConfirmation(t *testing.T) {
	bodyRead := make(chan struct{})
	releaseResponse := make(chan struct{})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/file/create":
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
				"fileId": "file", "fileName": "file.bin", "uploadId": "upload",
				"partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": server.URL + "/part"}},
			}})
		case "/part":
			if _, err := io.Copy(io.Discard, request.Body); err != nil {
				t.Error(err)
			}
			close(bodyRead)
			<-releaseResponse
			writer.WriteHeader(http.StatusOK)
		case "/file/complete":
			writeJSON(t, writer, map[string]any{"success": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	var sending atomic.Int64
	var confirmed atomic.Int64
	done := make(chan error, 1)
	go func() {
		client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
		_, err := client.Upload(context.Background(), UploadRequest{
			Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file.bin",
			Source:   memoryUploadSource(strings.Repeat("x", 64*1024)),
			Sending:  func(completed, _ int64) { sending.Store(completed) },
			Progress: func(completed, _ int64) { confirmed.Store(completed) },
		})
		done <- err
	}()

	select {
	case <-bodyRead:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not receive upload body")
	}
	if sending.Load() == 0 || confirmed.Load() != 0 {
		t.Fatalf("before response: sending=%d confirmed=%d", sending.Load(), confirmed.Load())
	}
	close(releaseResponse)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if confirmed.Load() != 64*1024 {
		t.Fatalf("confirmed after response = %d", confirmed.Load())
	}
}

func TestMultipartUploadReturnsRapidUploadWithoutPUT(t *testing.T) {
	puts := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPut {
			puts++
		}
		writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
			"fileId": "rapid", "fileName": "rapid.bin", "rapidUpload": true,
		}})
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	result, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "rapid.bin", Source: memoryUploadSource("data"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.RapidUpload || result.FileID != "rapid" || puts != 0 {
		t.Fatalf("unexpected rapid upload result: %+v, puts=%d", result, puts)
	}
}

func TestLegacyUploadUsesXMLResult(t *testing.T) {
	var controlBody []byte
	var uploaded []byte
	transport := uploadRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Host {
		case "yun.139.com":
			controlBody, _ = io.ReadAll(request.Body)
			return uploadResponse(http.StatusOK, `{"success":true,"data":{"result":{"resultCode":"0"},"uploadResult":{"uploadTaskID":"task","redirectionUrl":"https://upload.test/part","newContentIDList":[{"contentID":"id","contentName":"file.txt"}]}}}`), nil
		case "upload.test":
			uploaded, _ = io.ReadAll(request.Body)
			if request.Header.Get("uploadtaskID") != "task" || request.Header.Get("range") != "bytes=0-4" {
				t.Fatalf("unexpected legacy upload headers: %v", request.Header)
			}
			return uploadResponse(http.StatusOK, `<result><resultCode>0</resultCode><msg>ok</msg></result>`), nil
		default:
			return nil, fmt.Errorf("unexpected host %s", request.URL.Host)
		}
	})
	client := newUploadTestClient(t, &http.Client{Transport: transport}, Hosts{})
	result, err := client.Upload(context.Background(), UploadRequest{
		Space: Personal, Parent: ObjectRef{ID: "root"}, Name: "file.txt",
		Source: memoryUploadSource("hello"), ReportSize: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FileID != "id" || string(uploaded) != "hello" || !bytes.Contains(controlBody, []byte(`"totalSize":5`)) {
		t.Fatalf("unexpected legacy result=%+v body=%s uploaded=%s", result, controlBody, uploaded)
	}
}

func TestUploadCancellationStopsRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	transport := uploadRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "/file/create") {
			return uploadResponse(http.StatusOK, `{"success":true,"data":{"fileId":"id","uploadId":"up","partInfos":[{"partNumber":1,"uploadUrl":"https://upload.test/part"}]}}`), nil
		}
		cancel()
		return nil, fmt.Errorf("temporary failure")
	})
	client := newUploadTestClient(t, &http.Client{Transport: transport}, Hosts{Personal: "https://api.test"})
	_, err := client.Upload(ctx, UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file", Source: memoryUploadSource("x"),
	})
	if err == nil || err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestMultipartUploadRejectsMissingPartURL(t *testing.T) {
	completed := false
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/file/complete" {
			completed = true
		}
		writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
			"fileId": "id", "uploadId": "up", "partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": "https://upload.test/1"}},
		}})
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	_, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file", PartSize: 1, URLBatchSize: 2, Source: memoryUploadSource("ab"),
	})
	var apiError *APIError
	if !errors.As(err, &apiError) || completed {
		t.Fatalf("expected missing-part error without completion, got %v, completed=%v", err, completed)
	}
}

func TestMultipartUploadRequestsPartURLsJustInTime(t *testing.T) {
	var server *httptest.Server
	createPartCount := 0
	requestedBatches := make([][]int64, 0)
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/file/create":
			var body struct {
				PartInfos []uploadPart `json:"partInfos"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			createPartCount = len(body.PartInfos)
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
				"fileId": "id", "uploadId": "up",
				"partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": server.URL + "/parts/1"}},
			}})
		case "/file/getUploadUrl":
			var body struct {
				PartInfos []uploadPart `json:"partInfos"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			batch := make([]int64, 0, len(body.PartInfos))
			URLs := make([]map[string]any, 0, len(body.PartInfos))
			for _, part := range body.PartInfos {
				batch = append(batch, part.PartNumber)
				URLs = append(URLs, map[string]any{"partNumber": part.PartNumber, "uploadUrl": fmt.Sprintf("%s/parts/%d", server.URL, part.PartNumber)})
			}
			requestedBatches = append(requestedBatches, batch)
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{"partInfos": URLs}})
		case "/parts/1", "/parts/2", "/parts/3":
			writer.WriteHeader(http.StatusOK)
		case "/file/complete":
			writeJSON(t, writer, map[string]any{"success": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	_, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file", PartSize: 1, Source: memoryUploadSource("abc"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if createPartCount != 1 {
		t.Fatalf("create requested %d part URLs, want 1", createPartCount)
	}
	want := [][]int64{{2}, {3}}
	if !reflect.DeepEqual(requestedBatches, want) {
		t.Fatalf("subsequent URL batches = %v, want %v", requestedBatches, want)
	}
}

func TestMultipartUploadRefreshesExpiredPartURL(t *testing.T) {
	var server *httptest.Server
	refreshes := 0
	freshUploads := 0
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/file/create":
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
				"fileId": "id", "uploadId": "up",
				"partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": server.URL + "/expired"}},
			}})
		case "/expired":
			writer.WriteHeader(http.StatusForbidden)
		case "/file/getUploadUrl":
			refreshes++
			writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
				"partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": server.URL + "/fresh"}},
			}})
		case "/fresh":
			freshUploads++
			writer.WriteHeader(http.StatusOK)
		case "/file/complete":
			writeJSON(t, writer, map[string]any{"success": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	_, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file", PartSize: 1, Source: memoryUploadSource("a"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if refreshes != 1 || freshUploads != 1 {
		t.Fatalf("refreshes=%d fresh uploads=%d, want 1 each", refreshes, freshUploads)
	}
}

func TestGetUploadURLsRetriesTransientFailures(t *testing.T) {
	var attempts atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/file/getUploadUrl" {
			http.NotFound(writer, request)
			return
		}
		if attempts.Add(1) < 2 {
			writer.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeJSON(t, writer, map[string]any{"success": true, "data": map[string]any{
			"partInfos": []map[string]any{{"partNumber": 1, "uploadUrl": server.URL + "/part/1"}},
		}})
	}))
	defer server.Close()

	client := newUploadTestClient(t, server.Client(), Hosts{Personal: server.URL})
	URLs, err := client.getUploadURLs(context.Background(), PersonalNew, "file", "upload", "/file/getUploadUrl", []uploadPart{{PartNumber: 1, PartSize: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("getUploadUrl attempts = %d, want 2", got)
	}
	if len(URLs) != 1 || URLs[0].UploadURL != server.URL+"/part/1" {
		t.Fatalf("unexpected upload URLs: %+v", URLs)
	}
}

func TestMultipartUploadStreamsOnlyInsideRoundTripper(t *testing.T) {
	var inTransport atomic.Bool
	source := &transportOnlyUploadSource{data: []byte("a"), inTransport: &inTransport}
	transport := uploadRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch request.URL.Host {
		case "api.test":
			if strings.HasSuffix(request.URL.Path, "/file/create") {
				return uploadResponse(http.StatusOK, `{"success":true,"data":{"fileId":"id","uploadId":"up","partInfos":[{"partNumber":1,"uploadUrl":"https://upload.test/part"}]}}`), nil
			}
			return uploadResponse(http.StatusOK, `{"success":true}`), nil
		case "upload.test":
			inTransport.Store(true)
			defer inTransport.Store(false)
			body, err := io.ReadAll(request.Body)
			if err != nil {
				return nil, err
			}
			if string(body) != "a" {
				t.Fatalf("uploaded body = %q", body)
			}
			return uploadResponse(http.StatusOK, ""), nil
		default:
			return nil, fmt.Errorf("unexpected host %s", request.URL.Host)
		}
	})
	client := newUploadTestClient(t, &http.Client{Transport: transport}, Hosts{Personal: "https://api.test"})
	_, err := client.Upload(context.Background(), UploadRequest{
		Space: PersonalNew, Parent: ObjectRef{ID: "root"}, Name: "file",
		SHA256: "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb", Source: source,
	})
	if err != nil {
		t.Fatal(err)
	}
	if source.earlyRead.Load() {
		t.Fatal("Resty buffered the upload source before RoundTrip")
	}
}

func newUploadTestClient(t *testing.T, httpClient *http.Client, hosts Hosts) *Client {
	t.Helper()
	token := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("pc:account:token|x|x|%d", time.Now().Add(24*time.Hour).UnixMilli())))
	client, err := New(Options{
		RestyClient: resty.NewWithClient(httpClient), Hosts: hosts,
		Credentials: Credentials{Authorization: token, Account: "account"},
		Random:      bytes.NewReader(bytes.Repeat([]byte{7}, 1024)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func writeJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Fatal(err)
	}
}

type uploadRoundTripFunc func(*http.Request) (*http.Response, error)

func (function uploadRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func uploadResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
