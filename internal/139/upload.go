package yun139

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	defaultUploadPartSize = int64(100 << 20)
	largeUploadPartSize   = int64(512 << 20)
	largeUploadThreshold  = int64(30 << 30)
	maxUploadURLBatch     = 100
	maxPartURLRefresh     = 2
)

type uploadPart struct {
	PartNumber      int64 `json:"partNumber"`
	PartSize        int64 `json:"partSize"`
	ParallelHashCtx struct {
		PartOffset int64 `json:"partOffset"`
	} `json:"parallelHashCtx"`
}

type uploadURLPart struct {
	PartNumber int    `json:"partNumber"`
	UploadURL  string `json:"uploadUrl"`
}

type newUploadResponse struct {
	baseResponse
	Data struct {
		FileID      string          `json:"fileId"`
		FileName    string          `json:"fileName"`
		PartInfos   []uploadURLPart `json:"partInfos"`
		Exist       bool            `json:"exist"`
		RapidUpload bool            `json:"rapidUpload"`
		UploadID    string          `json:"uploadId"`
	} `json:"data"`
}

type uploadURLsResponse struct {
	baseResponse
	Data struct {
		PartInfos []uploadURLPart `json:"partInfos"`
	} `json:"data"`
}

type legacyUploadResponse struct {
	baseResponse
	Data struct {
		Result struct {
			Code        string `json:"resultCode"`
			Description string `json:"resultDesc"`
		} `json:"result"`
		UploadResult struct {
			TaskID       string `json:"uploadTaskID"`
			RedirectURL  string `json:"redirectionUrl"`
			NewContentID []struct {
				ID         string `json:"contentID"`
				Name       string `json:"contentName"`
				NeedUpload string `json:"isNeedUpload"`
			} `json:"newContentIDList"`
		} `json:"uploadResult"`
	} `json:"data"`
}

type legacyUploadResult struct {
	Code    int    `xml:"resultCode"`
	Message string `xml:"msg"`
}

func (c *Client) Upload(ctx context.Context, request UploadRequest) (result UploadResult, returnErr error) {
	started := time.Now()
	size := int64(0)
	if request.Source != nil {
		size = request.Source.Size()
	}
	c.info("开始上传", "空间", request.Space, "大小", size)
	defer func() {
		if returnErr != nil {
			c.error("上传失败", append([]any{"空间", request.Space, "耗时", time.Since(started)}, safeErrorFields(returnErr)...)...)
			return
		}
		c.info("上传成功", "空间", request.Space, "写入字节", result.BytesWritten, "耗时", time.Since(started))
	}()
	if err := validateUploadRequest(request); err != nil {
		return UploadResult{}, err
	}
	if request.Space == PersonalNew || ((request.Space == Family || request.Space == Group) && !request.UseOldStream) {
		return c.uploadMultipart(ctx, request)
	}
	if request.Space == Personal || request.Space == Family || request.Space == Group {
		return c.uploadLegacy(ctx, request)
	}
	return UploadResult{}, fmt.Errorf("%w: upload for space %q", ErrUnsupported, request.Space)
}

func validateUploadRequest(request UploadRequest) error {
	if request.Source == nil {
		return fmt.Errorf("yun139: upload: source is required")
	}
	if request.Source.Size() < 0 {
		return fmt.Errorf("yun139: upload: source size cannot be negative")
	}
	if request.PartSize < 0 {
		return fmt.Errorf("yun139: upload: part size cannot be negative")
	}
	if request.URLBatchSize < 0 || request.URLBatchSize > maxUploadURLBatch {
		return fmt.Errorf("yun139: upload: URL batch size must be 0 or between 1 and %d", maxUploadURLBatch)
	}
	if strings.TrimSpace(request.Name) == "" {
		return fmt.Errorf("yun139: upload: name is required")
	}
	if request.Parent.ID == "" {
		return fmt.Errorf("yun139: upload: parent ID is required")
	}
	if (request.Space == Family || request.Space == Group) && request.CloudID == "" {
		return fmt.Errorf("yun139: upload: cloud ID is required for %s", request.Space)
	}
	return nil
}

func (c *Client) uploadMultipart(ctx context.Context, request UploadRequest) (UploadResult, error) {
	size := request.Source.Size()
	partSize := uploadPartSize(size, request.PartSize)
	parts := makeUploadParts(size, partSize)
	URLBatchSize := request.URLBatchSize
	if URLBatchSize == 0 {
		URLBatchSize = 1
	}
	firstBatch := parts[:min(len(parts), URLBatchSize)]
	hash := strings.ToLower(strings.TrimSpace(request.SHA256))
	if hash == "" {
		c.info("开始计算上传文件哈希", "大小", size)
		hashStarted := time.Now()
		var err error
		hash, err = hashUploadSource(ctx, request.Source)
		if err != nil {
			return UploadResult{}, err
		}
		c.info("上传文件哈希计算完成", "大小", size, "耗时", time.Since(hashStarted))
	} else if _, err := hex.DecodeString(hash); err != nil || len(hash) != sha256.Size*2 {
		return UploadResult{}, fmt.Errorf("yun139: upload: invalid SHA-256 digest")
	}

	createPath, uploadURLPath, completePath := "/file/create", "/file/getUploadUrl", "/file/complete"
	if request.Space == Family || request.Space == Group {
		createPath, uploadURLPath, completePath = "/dynamic/file/create", "/dynamic/file/getUploadUrl", "/dynamic/file/complete"
	}
	body := map[string]any{
		"contentHash":          hash,
		"contentHashAlgorithm": "SHA256",
		"contentType":          "application/octet-stream",
		"parallelUpload":       false,
		"partInfos":            firstBatch,
		"size":                 size,
		"parentFileId":         request.Parent.ID,
		"name":                 request.Name,
		"type":                 "file",
		"fileRenameMode":       "auto_rename",
	}
	if request.Space == Family || request.Space == Group {
		sequence, err := c.randomString(32)
		if err != nil {
			return UploadResult{}, err
		}
		body["groupId"] = request.CloudID
		body["groupType"] = 2
		if request.Space == Family {
			body["groupType"] = 1
		}
		body["catalogType"] = 3
		body["seqNo"] = sequence
	}

	var response newUploadResponse
	c.info("开始创建分片上传任务", "空间", request.Space, "分片数", len(parts), "首批数量", len(firstBatch))
	if err := c.newUploadJSON(ctx, request.Space, "create upload", createPath, body, &response); err != nil {
		return UploadResult{}, err
	}
	c.info("分片上传任务创建成功", "文件ID", response.Data.FileID, "上传ID", response.Data.UploadID, "已存在", response.Data.Exist, "秒传", response.Data.RapidUpload)
	result := UploadResult{
		FileID: response.Data.FileID, UploadID: response.Data.UploadID, FileName: response.Data.FileName,
		Exist: response.Data.Exist, RapidUpload: response.Data.RapidUpload,
	}
	if response.Data.Exist {
		c.info("文件已存在，无需上传数据", "文件ID", response.Data.FileID)
		return result, nil
	}
	if len(response.Data.PartInfos) == 0 && response.Data.RapidUpload {
		c.info("秒传成功", "文件ID", response.Data.FileID)
		return result, nil
	}
	if len(response.Data.PartInfos) == 0 {
		return UploadResult{}, &APIError{Operation: "create upload", Message: "response contains no upload URLs and did not confirm rapid upload"}
	}
	if response.Data.FileID == "" || response.Data.UploadID == "" {
		return UploadResult{}, &APIError{Operation: "create upload", Message: "response is missing fileId or uploadId"}
	}

	completed := int64(0)
	uploaded := make(map[int64]struct{}, len(parts))
	c.info("开始上传首批分片", "批量大小", len(firstBatch))
	completed, err := c.uploadParts(ctx, request, response.Data.FileID, response.Data.UploadID, uploadURLPath, firstBatch, response.Data.PartInfos, uploaded, completed)
	if err != nil {
		return UploadResult{}, err
	}
	for start := len(firstBatch); start < len(parts); start += URLBatchSize {
		end := min(start+URLBatchSize, len(parts))
		batch := parts[start:end]
		c.debug("获取下一批上传地址", "起始分片", start+1, "批量大小", len(batch))
		URLs, err := c.getUploadURLs(ctx, request.Space, response.Data.FileID, response.Data.UploadID, uploadURLPath, batch)
		if err != nil {
			return UploadResult{}, err
		}
		completed, err = c.uploadParts(ctx, request, response.Data.FileID, response.Data.UploadID, uploadURLPath, batch, URLs, uploaded, completed)
		if err != nil {
			return UploadResult{}, err
		}
	}
	if len(uploaded) != len(parts) || completed != size {
		return UploadResult{}, &APIError{Operation: "complete upload", Message: fmt.Sprintf("uploaded %d of %d parts and %d of %d bytes", len(uploaded), len(parts), completed, size)}
	}

	completeBody := map[string]any{
		"contentHash": hash, "contentHashAlgorithm": "SHA256",
		"fileId": response.Data.FileID, "uploadId": response.Data.UploadID,
	}
	if request.Space == Family || request.Space == Group {
		completeBody["groupId"] = request.CloudID
	}
	if err := c.newUploadJSON(ctx, request.Space, "complete upload", completePath, completeBody, nil); err != nil {
		return UploadResult{}, err
	}
	c.info("分片上传已完成", "文件ID", response.Data.FileID, "上传ID", response.Data.UploadID, "分片数", len(uploaded), "字节数", completed)
	result.BytesWritten = completed
	return result, nil
}

func (c *Client) uploadLegacy(ctx context.Context, request UploadRequest) (UploadResult, error) {
	size := request.Source.Size()
	reportedSize := int64(0)
	if request.ReportSize {
		reportedSize = size
	}
	body := map[string]any{
		"manualRename": 2, "operation": 0, "fileCount": 1, "totalSize": reportedSize,
		"uploadContentList": []map[string]any{{"contentName": request.Name, "contentSize": reportedSize}},
		"parentCatalogID":   request.Parent.ID, "newCatalogName": "",
		"commonAccountInfo": accountInfo{Account: c.account(), AccountType: 1},
	}
	pathname := "/orchestration/personalCloud/uploadAndDownload/v1.0/pcUploadFileRequest"
	if request.Space == Family || request.Space == Group {
		sequence, err := c.randomString(32)
		if err != nil {
			return UploadResult{}, err
		}
		uploadPath := objectPath(request.Parent, request.Space == Family)
		if request.Space == Group && ((request.RootID != "" && request.Parent.ID == request.RootID) || request.Parent.Path == "") {
			uploadPath = "0"
		}
		body = map[string]any{
			"catalogType": 3, "cloudID": request.CloudID, "cloudType": 1,
			"commonAccountInfo": accountInfo{Account: c.account(), AccountType: 1},
			"fileCount":         1, "manualRename": 2, "operation": 0, "path": uploadPath,
			"seqNo": sequence, "totalSize": reportedSize,
			"uploadContentList": []map[string]any{{"contentName": request.Name, "contentSize": reportedSize}},
		}
		pathname = "/orchestration/familyCloud-rebuild/content/v1.0/getFileUploadURL"
	}
	serviceType := "1"
	if request.Space == Family {
		serviceType = "2"
	}
	var response legacyUploadResponse
	c.info("开始创建旧版上传任务", "空间", request.Space, "大小", size)
	if _, err := c.doSignedJSON(ctx, "create legacy upload", strings.TrimRight(c.endpoints.Legacy, "/")+pathname, serviceType, false, body, &response); err != nil {
		return UploadResult{}, err
	}
	if response.Data.Result.Code != "0" {
		return UploadResult{}, &APIError{Operation: "create legacy upload", Code: response.Data.Result.Code, Message: response.Data.Result.Description}
	}
	result := UploadResult{FileName: request.Name}
	c.info("旧版上传任务创建成功", "任务ID", response.Data.UploadResult.TaskID)
	if len(response.Data.UploadResult.NewContentID) > 0 {
		content := response.Data.UploadResult.NewContentID[0]
		result.FileID, result.FileName = content.ID, content.Name
		if size == 0 && content.NeedUpload != "1" {
			return result, nil
		}
	}
	if size == 0 {
		return UploadResult{}, fmt.Errorf("%w: legacy upload of an empty file requiring transfer", ErrUnsupported)
	}
	if response.Data.UploadResult.RedirectURL == "" || response.Data.UploadResult.TaskID == "" {
		return UploadResult{}, &APIError{Operation: "create legacy upload", Message: "response is missing redirect URL or task ID"}
	}

	partSize := uploadPartSize(size, request.PartSize)
	completed := int64(0)
	for offset := int64(0); offset < max(size, 1); offset += partSize {
		if err := ctx.Err(); err != nil {
			return UploadResult{}, err
		}
		length := min(partSize, size-offset)
		if size == 0 {
			length = 0
		}
		if err := c.uploadLegacyPart(ctx, request, response.Data.UploadResult.RedirectURL, response.Data.UploadResult.TaskID, offset, length, completed); err != nil {
			return UploadResult{}, err
		}
		completed += length
		if request.Progress != nil {
			request.Progress(completed, size)
		}
		if size == 0 {
			break
		}
	}
	result.BytesWritten = completed
	c.info("旧版上传已完成", "任务ID", response.Data.UploadResult.TaskID, "字节数", completed)
	return result, nil
}

func (c *Client) uploadParts(ctx context.Context, request UploadRequest, fileID, uploadID, uploadURLPath string, expected []uploadPart, URLs []uploadURLPart, uploaded map[int64]struct{}, completed int64) (int64, error) {
	if len(URLs) != len(expected) {
		return completed, &APIError{Operation: "upload parts", Message: fmt.Sprintf("provider returned %d URLs for %d requested parts", len(URLs), len(expected))}
	}
	expectedParts := make(map[int64]uploadPart, len(expected))
	for _, part := range expected {
		expectedParts[part.PartNumber] = part
	}
	seen := make(map[int64]struct{}, len(URLs))
	for _, uploadURL := range URLs {
		part, expectedPart := expectedParts[int64(uploadURL.PartNumber)]
		_, duplicate := seen[int64(uploadURL.PartNumber)]
		_, alreadyUploaded := uploaded[int64(uploadURL.PartNumber)]
		if !expectedPart || duplicate || alreadyUploaded || uploadURL.UploadURL == "" {
			return completed, &APIError{Operation: "upload part", Message: fmt.Sprintf("invalid upload information for part %d", uploadURL.PartNumber)}
		}
		seen[int64(uploadURL.PartNumber)] = struct{}{}
		currentURL := uploadURL.UploadURL
		c.debug("开始上传分片", "分片号", part.PartNumber, "分片大小", part.PartSize)
		var err error
		for refresh := 0; ; refresh++ {
			err = c.putUploadPart(ctx, request, part, currentURL)
			if err == nil || !isExpiredUploadURL(err) || refresh >= maxPartURLRefresh {
				break
			}
			c.warn("上传地址已失效，正在刷新", "分片号", part.PartNumber, "刷新次数", refresh+1)
			refreshed, refreshErr := c.getUploadURLs(ctx, request.Space, fileID, uploadID, uploadURLPath, []uploadPart{part})
			if refreshErr != nil {
				return completed, fmt.Errorf("yun139: refresh URL for part %d: %w", part.PartNumber, refreshErr)
			}
			if len(refreshed) != 1 || int64(refreshed[0].PartNumber) != part.PartNumber || refreshed[0].UploadURL == "" {
				return completed, &APIError{Operation: "refresh upload URL", Message: fmt.Sprintf("provider returned invalid URL for part %d", part.PartNumber)}
			}
			currentURL = refreshed[0].UploadURL
		}
		if err != nil {
			return completed, err
		}
		completed += part.PartSize
		uploaded[part.PartNumber] = struct{}{}
		c.debug("分片上传成功", "分片号", part.PartNumber, "已完成字节", completed)
		if request.Progress != nil {
			request.Progress(completed, request.Source.Size())
		}
	}
	return completed, nil
}

func (c *Client) putUploadPart(ctx context.Context, request UploadRequest, part uploadPart, uploadURL string) error {
	return c.retry(ctx, "上传分片", []any{"分片号", part.PartNumber}, func() error {
		reader := countingUploadReader(
			io.NewSectionReader(request.Source, part.ParallelHashCtx.PartOffset, part.PartSize),
			uploadReadReporter(request, part.ParallelHashCtx.PartOffset),
		)
		return c.expectUploadSuccess(ctx, http.MethodPut, uploadURL, reader, part.PartSize, map[string]string{
			"Content-Type": "application/octet-stream",
			"Origin":       "https://yun.139.com",
			"Referer":      "https://yun.139.com/",
		}, "upload part", part.PartNumber)
	})
}

func (c *Client) getUploadURLs(ctx context.Context, space Space, fileID, uploadID, pathname string, parts []uploadPart) ([]uploadURLPart, error) {
	var URLs []uploadURLPart
	fields := []any{"文件ID", fileID, "上传ID", uploadID, "分片数", len(parts)}
	operation := func() error {
		c.debug("请求上传地址批次", "文件ID", fileID, "上传ID", uploadID, "分片数", len(parts))
		body := map[string]any{
			"fileId": fileID, "uploadId": uploadID, "partInfos": parts,
			"commonAccountInfo": accountInfo{Account: c.account(), AccountType: 1},
		}
		var response uploadURLsResponse
		if err := c.newUploadJSON(ctx, space, "get upload URLs", pathname, body, &response); err != nil {
			return err
		}
		URLs = response.Data.PartInfos
		return nil
	}

	for retries := 0; ; retries++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		err := operation()
		if err == nil {
			return URLs, nil
		}
		if retries >= 6 || !isRetryableUploadError(err) {
			return nil, err
		}
		delay, randomErr := c.uploadURLRetryDelay()
		if randomErr != nil {
			return nil, fmt.Errorf("yun139: get upload URLs: generate retry delay: %w", randomErr)
		}
		retryFields := append([]any{"操作", "获取上传地址", "重试次数", retries + 1, "延迟毫秒", delay.Milliseconds()}, fields...)
		c.warn("上传请求将在随机延迟后重试", append(retryFields, safeErrorFields(err)...)...)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *Client) uploadURLRetryDelay() (time.Duration, error) {
	var random [8]byte
	if err := c.readRandom(random[:]); err != nil {
		return 0, err
	}
	return time.Duration(3000+binary.BigEndian.Uint64(random[:])%2001) * time.Millisecond, nil
}

func (c *Client) uploadLegacyPart(ctx context.Context, request UploadRequest, endpoint, taskID string, offset, length, completed int64) error {
	partNumber := completed/uploadPartSize(request.Source.Size(), request.PartSize) + 1
	return c.retry(ctx, "上传旧版分片", []any{"任务ID", taskID, "分片号", partNumber}, func() error {
		reader := countingUploadReader(io.NewSectionReader(request.Source, offset, length), uploadReadReporter(request, offset))
		quotedName := strconv.QuoteToASCII(request.Name)
		started := time.Now()
		c.debug("开始流式上传请求", "操作", "上传旧版分片", "分片号", partNumber, "大小", length)
		res, err := c.executeStreamingRequest(ctx, http.MethodPost, endpoint, reader, length, map[string]string{
			"Content-Type": "text/plain;name=" + quotedName[1:len(quotedName)-1],
			"contentSize":  strconv.FormatInt(request.Source.Size(), 10),
			"range":        fmt.Sprintf("bytes=%d-%d", offset, offset+length-1),
			"uploadtaskID": taskID,
			"rangeType":    "0",
		})
		if err != nil {
			c.debug("流式上传请求失败", append([]any{"操作", "上传旧版分片", "分片号", partNumber, "耗时", time.Since(started)}, safeErrorFields(err)...)...)
			return err
		}
		defer res.RawBody().Close()
		responseBody, err := io.ReadAll(io.LimitReader(res.RawBody(), 1<<20))
		if err != nil {
			c.debug("流式上传请求失败", append([]any{"操作", "上传旧版分片", "分片号", partNumber, "状态码", res.StatusCode(), "耗时", time.Since(started)}, safeErrorFields(err)...)...)
			return err
		}
		if res.StatusCode() != http.StatusOK {
			c.debug("流式上传请求失败", "操作", "上传旧版分片", "分片号", partNumber, "状态码", res.StatusCode(), "耗时", time.Since(started))
			return &APIError{Operation: "upload legacy part", StatusCode: res.StatusCode(), Message: providerHTTPErrorMessage(res.StatusCode(), responseBody)}
		}
		c.debug("流式上传请求成功", "操作", "上传旧版分片", "分片号", partNumber, "状态码", res.StatusCode(), "耗时", time.Since(started))
		var result legacyUploadResult
		if err := xml.Unmarshal(responseBody, &result); err != nil {
			return fmt.Errorf("yun139: upload legacy part: decode response: %w", err)
		}
		if result.Code != 0 {
			return &APIError{Operation: "upload legacy part", Code: strconv.Itoa(result.Code), Message: result.Message}
		}
		return nil
	})
}

type uploadCountingReader struct {
	reader  io.Reader
	onBytes func(int64)
}

func countingUploadReader(reader io.Reader, onBytes func(int64)) io.Reader {
	if onBytes == nil {
		return reader
	}
	return &uploadCountingReader{reader: reader, onBytes: onBytes}
}

func uploadReadReporter(request UploadRequest, offset int64) func(int64) {
	if request.Sending == nil && request.Transferred == nil {
		return nil
	}
	sent := int64(0)
	return func(bytes int64) {
		if request.Transferred != nil {
			request.Transferred(bytes)
		}
		sent += bytes
		if request.Sending != nil {
			request.Sending(min(offset+sent, request.Source.Size()), request.Source.Size())
		}
	}
}

func (r *uploadCountingReader) Read(buffer []byte) (int, error) {
	count, err := r.reader.Read(buffer)
	if count > 0 {
		r.onBytes(int64(count))
	}
	return count, err
}

func (c *Client) newUploadJSON(ctx context.Context, space Space, operation, pathname string, body, result any) error {
	hosts := c.Hosts()
	host := hosts.Personal
	serviceType := "1"
	if space == Family || space == Group {
		host = hosts.Group
	}
	if space == Family {
		serviceType = "2"
	}
	if host == "" {
		host = defaultCloudHost
	}
	_, err := c.doSignedJSON(ctx, operation, escapeEndpoint(host, pathname), serviceType, true, body, result)
	return err
}

func (c *Client) expectUploadSuccess(ctx context.Context, method, endpoint string, body io.Reader, contentLength int64, headers map[string]string, operation string, partNumber int64) error {
	started := time.Now()
	c.debug("开始流式上传请求", "操作", operation, "分片号", partNumber, "大小", contentLength)
	res, err := c.executeStreamingRequest(ctx, method, endpoint, body, contentLength, headers)
	if err != nil {
		c.debug("流式上传请求失败", append([]any{"操作", operation, "分片号", partNumber, "耗时", time.Since(started)}, safeErrorFields(err)...)...)
		return err
	}
	resStatus := res.StatusCode()
	rawBody := res.RawBody()
	defer rawBody.Close()
	if resStatus != http.StatusOK {
		responseBody, _ := io.ReadAll(io.LimitReader(rawBody, 1<<20))
		c.debug("流式上传请求失败", "操作", operation, "分片号", partNumber, "状态码", resStatus, "耗时", time.Since(started))
		return &APIError{Operation: operation, StatusCode: resStatus, Message: providerHTTPErrorMessage(resStatus, responseBody)}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(rawBody, 1<<20))
	c.debug("流式上传请求成功", "操作", operation, "分片号", partNumber, "状态码", resStatus, "耗时", time.Since(started))
	return nil
}

func (c *Client) executeStreamingRequest(ctx context.Context, method, endpoint string, body io.Reader, contentLength int64, headers map[string]string) (*resty.Response, error) {
	httpClient := *c.resty.GetClient()
	httpClient.Jar = nil
	streamClient := resty.NewWithClient(&httpClient)
	streamClient.SetPreRequestHook(func(_ *resty.Client, request *http.Request) error {
		rawRequest, err := http.NewRequestWithContext(ctx, method, endpoint, body)
		if err != nil {
			return err
		}
		rawRequest.ContentLength = contentLength
		for name, value := range headers {
			rawRequest.Header.Set(name, value)
		}
		*request = *rawRequest
		return nil
	})
	return streamClient.R().
		SetContext(ctx).
		SetDoNotParseResponse(true).
		Execute(method, endpoint)
}

func (c *Client) retry(ctx context.Context, operationName string, fields []any, operation func() error) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = operation(); err == nil {
			return nil
		}
		if !isRetryableUploadError(err) {
			return err
		}
		if attempt == 2 {
			break
		}
		delay := time.Duration(1<<attempt) * time.Second
		retryFields := append([]any{"操作", operationName, "重试次数", attempt + 1, "延迟", delay}, fields...)
		c.warn("上传请求将在延迟后重试", append(retryFields, safeErrorFields(err)...)...)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}

func isRetryableUploadError(err error) bool {
	var apiError *APIError
	if !errors.As(err, &apiError) {
		return true
	}
	return apiError.StatusCode == http.StatusRequestTimeout || apiError.StatusCode == http.StatusTooManyRequests || apiError.StatusCode >= 500
}

func isExpiredUploadURL(err error) bool {
	var apiError *APIError
	if !errors.As(err, &apiError) {
		return false
	}
	if apiError.StatusCode == http.StatusUnauthorized || apiError.StatusCode == http.StatusForbidden {
		return true
	}
	message := strings.ToLower(apiError.Message)
	return apiError.StatusCode == http.StatusBadRequest && (strings.Contains(message, "expired") || strings.Contains(message, "signature"))
}

func (c *Client) randomString(length int) (string, error) {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	buffer := make([]byte, length)
	random := make([]byte, length)
	if err := c.readRandom(random); err != nil {
		return "", fmt.Errorf("yun139: generate random string: %w", err)
	}
	for i, value := range random {
		buffer[i] = alphabet[int(value)%len(alphabet)]
	}
	return string(buffer), nil
}

func hashUploadSource(ctx context.Context, source UploadSource) (string, error) {
	hash := sha256.New()
	reader := io.NewSectionReader(source, 0, source.Size())
	buffer := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		read, err := reader.Read(buffer)
		if read > 0 {
			_, _ = hash.Write(buffer[:read])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("yun139: hash upload source: %w", err)
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func uploadPartSize(size, configured int64) int64 {
	if configured > 0 {
		return configured
	}
	if size > largeUploadThreshold {
		return largeUploadPartSize
	}
	return defaultUploadPartSize
}

func makeUploadParts(size, partSize int64) []uploadPart {
	count := int64(1)
	if size > partSize {
		count = (size + partSize - 1) / partSize
	}
	parts := make([]uploadPart, 0, count)
	for index := int64(0); index < count; index++ {
		offset := index * partSize
		length := min(partSize, size-offset)
		part := uploadPart{PartNumber: index + 1, PartSize: length}
		part.ParallelHashCtx.PartOffset = offset
		parts = append(parts, part)
	}
	return parts
}
