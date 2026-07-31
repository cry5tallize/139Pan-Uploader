package yun139

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	shareAPIBase         = "https://share-kd-njs.yun.139.com/yun-share"
	shareListPath        = "/richlifeApp/devapp/IOutLink/getOutLinkInfoV6"
	shareContentInfoPath = "/richlifeApp/devapp/IOutLink/getContentInfoFromOutLink"
	shareDownloadPath    = "/richlifeApp/devapp/IOutLink/dlFromOutLinkV3"
	shareRootNode        = "root"
	shareMaxResponseSize = 8 << 20
)

var shareAESKey = []byte("PVGDwmcvfs1uV3d1")

type shareResponse struct {
	Success *bool           `json:"success"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type shareListData struct {
	Catalogs []struct {
		ID        string `json:"caId"`
		Name      string `json:"caName"`
		UpdatedAt string `json:"udTime"`
	} `json:"caLst"`
	Contents []struct {
		ID        string `json:"coId"`
		Name      string `json:"coName"`
		Size      int64  `json:"coSize"`
		UpdatedAt string `json:"udTime"`
	} `json:"coLst"`
}

// ParseShareRefs parses comma, semicolon, or line separated link IDs. A password
// may follow a link ID after '#'. Passwords remain in ShareRef and are never
// folded into provider object IDs.
func ParseShareRefs(value string) ([]ShareRef, error) {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	refs := make([]ShareRef, 0, len(parts))
	for _, part := range parts {
		linkID, password, _ := strings.Cut(strings.TrimSpace(part), "#")
		linkID = strings.TrimSpace(linkID)
		if linkID == "" {
			return nil, fmt.Errorf("yun139: parse share references: empty link ID")
		}
		refs = append(refs, ShareRef{
			LinkID:   linkID,
			Password: strings.TrimSpace(password),
			NodeID:   shareRootNode,
		})
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("yun139: parse share references: no link IDs")
	}
	return refs, nil
}

// ListShare lists the direct children of ref.NodeID. An empty NodeID means the
// root of the share.
func (c *Client) ListShare(ctx context.Context, ref ShareRef) ([]ShareItem, error) {
	if err := shareValidateRef(ref); err != nil {
		return nil, err
	}
	if ref.NodeID == "" {
		ref.NodeID = shareRootNode
	}
	c.info("开始列出分享内容", "节点ID", ref.NodeID)
	body := map[string]any{
		"getOutLinkInfoReq": map[string]any{
			"account": c.account(),
			"linkID":  ref.LinkID,
			"passwd":  ref.Password,
			"pCaID":   ref.NodeID,
		},
	}
	var data shareListData
	if err := c.sharePost(ctx, "list share", shareListPath, body, &data); err != nil {
		c.error("列出分享内容失败", append([]any{"节点ID", ref.NodeID}, safeErrorFields(err)...)...)
		return nil, err
	}

	items := make([]ShareItem, 0, len(data.Catalogs)+len(data.Contents))
	for _, catalog := range data.Catalogs {
		if catalog.ID == "" || catalog.Name == "" {
			return nil, fmt.Errorf("yun139: list share: invalid catalog in response")
		}
		childRef := ShareRef{LinkID: ref.LinkID, Password: ref.Password, NodeID: catalog.ID}
		items = append(items, ShareItem{
			Item: Item{ID: catalog.ID, Name: catalog.Name, IsDir: true, UpdatedAt: shareParseTime(catalog.UpdatedAt)},
			Ref:  childRef,
		})
	}
	for _, content := range data.Contents {
		if content.ID == "" || content.Name == "" || content.Size < 0 {
			return nil, fmt.Errorf("yun139: list share: invalid content in response")
		}
		childRef := ShareRef{LinkID: ref.LinkID, Password: ref.Password, NodeID: content.ID}
		items = append(items, ShareItem{
			Item: Item{ID: content.ID, Name: content.Name, Size: content.Size, UpdatedAt: shareParseTime(content.UpdatedAt)},
			Ref:  childRef,
		})
	}
	c.info("列出分享内容成功", "节点ID", ref.NodeID, "项目数", len(items))
	return items, nil
}

func (c *Client) ListShares(ctx context.Context, refs []ShareRef) ([]MergedShareItem, error) {
	items := make([]MergedShareItem, 0)
	indices := make(map[string]int)
	var firstError error
	for _, ref := range refs {
		children, err := c.ListShare(ctx, ref)
		if err != nil {
			if firstError == nil {
				firstError = err
			}
			continue
		}
		for _, child := range children {
			index, exists := indices[child.Name]
			if !exists {
				indices[child.Name] = len(items)
				items = append(items, MergedShareItem{Item: child.Item, Refs: []ShareRef{child.Ref}})
				continue
			}
			if items[index].IsDir && child.IsDir {
				items[index].Refs = append(items[index].Refs, child.Ref)
			}
		}
	}
	if len(items) == 0 && firstError != nil {
		return nil, firstError
	}
	return items, nil
}

func (c *Client) ResolveSharePath(ctx context.Context, refs []ShareRef, requestedPath string) (MergedShareItem, error) {
	cleaned := path.Clean("/" + requestedPath)
	if cleaned == "/" {
		return MergedShareItem{Item: Item{ID: shareRootNode, Name: shareRootNode, IsDir: true}, Refs: refs}, nil
	}
	current := refs
	var resolved MergedShareItem
	parts := strings.Split(strings.Trim(cleaned, "/"), "/")
	for index, name := range parts {
		items, err := c.ListShares(ctx, current)
		if err != nil {
			return MergedShareItem{}, err
		}
		found := false
		for _, item := range items {
			if item.Name != name {
				continue
			}
			resolved = item
			found = true
			if item.IsDir {
				current = item.Refs
			} else if index != len(parts)-1 {
				return MergedShareItem{}, ErrNotFound
			}
			break
		}
		if !found {
			return MergedShareItem{}, ErrNotFound
		}
	}
	return resolved, nil
}

// ShareLink resolves a preview or authenticated download URL for a shared file.
func (c *Client) ShareLink(ctx context.Context, request LinkRequest) (string, error) {
	ref := ShareRef{LinkID: request.LinkID, Password: request.Password, NodeID: request.Object.ID}
	if err := shareValidateRef(ref); err != nil {
		return "", err
	}
	if ref.NodeID == "" {
		return "", fmt.Errorf("yun139: share link: empty object ID")
	}
	c.info("开始解析分享链接", "对象ID", ref.NodeID, "预览", request.Preview)

	contentBody := map[string]any{
		"getContentInfoFromOutLinkReq": map[string]any{
			"contentId": ref.NodeID,
			"linkID":    ref.LinkID,
			"passwd":    ref.Password,
			"account":   c.account(),
		},
	}
	var contentData struct {
		ContentInfo struct {
			PresentURL string `json:"presentURL"`
		} `json:"contentInfo"`
	}
	if err := c.sharePost(ctx, "get share content info", shareContentInfoPath, contentBody, &contentData); err != nil {
		c.error("解析分享链接失败", append([]any{"对象ID", ref.NodeID, "阶段", "获取内容信息"}, safeErrorFields(err)...)...)
		return "", err
	}

	if request.Preview {
		if contentData.ContentInfo.PresentURL == "" {
			err := fmt.Errorf("yun139: get share preview: response contains no preview URL")
			c.error("解析分享链接失败", append([]any{"对象ID", ref.NodeID}, safeErrorFields(err)...)...)
			return "", err
		}
		c.info("分享预览链接解析成功", "对象ID", ref.NodeID)
		return contentData.ContentInfo.PresentURL, nil
	}

	if c.account() == "" || c.authorization() == "" {
		if contentData.ContentInfo.PresentURL != "" {
			c.info("分享链接解析成功", "对象ID", ref.NodeID, "类型", "公开预览")
			return contentData.ContentInfo.PresentURL, nil
		}
		return "", fmt.Errorf("%w: account and authorization are required for share downloads", ErrInvalidCredentials)
	}
	body := map[string]any{
		"dlFromOutLinkReqV3": map[string]any{
			"account": c.account(),
			"linkID":  ref.LinkID,
			"passwd":  ref.Password,
			"coIDLst": map[string]any{"item": []string{ref.NodeID}},
		},
	}
	var data struct {
		DownloadURL string `json:"downloadURL"`
		RedirectURL string `json:"redrUrl"`
		ExtInfo     struct {
			CDNDownloadURL string `json:"cdnDownloadUrl"`
		} `json:"extInfo"`
	}
	if err := c.sharePost(ctx, "download share", shareDownloadPath, body, &data); err != nil {
		c.error("解析分享链接失败", append([]any{"对象ID", ref.NodeID, "阶段", "获取下载地址"}, safeErrorFields(err)...)...)
		return "", err
	}
	for _, candidate := range []string{data.ExtInfo.CDNDownloadURL, data.RedirectURL, data.DownloadURL} {
		if candidate != "" {
			c.info("分享下载链接解析成功", "对象ID", ref.NodeID)
			return candidate, nil
		}
	}
	return "", fmt.Errorf("yun139: download share: response contains no download URL")
}

func shareValidateRef(ref ShareRef) error {
	if strings.TrimSpace(ref.LinkID) == "" {
		return fmt.Errorf("yun139: invalid share reference: empty link ID")
	}
	return nil
}

func shareParseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, _ := time.ParseInLocation("20060102150405", value, time.FixedZone("CST", 8*60*60))
	return parsed
}

func (c *Client) sharePost(ctx context.Context, operation, pathname string, body, result any) (returnErr error) {
	plaintext, err := canonicalJSON(body)
	if err != nil {
		return fmt.Errorf("yun139: %s: encode request: %w", operation, err)
	}
	iv := make([]byte, aes.BlockSize)
	if err := c.readRandom(iv); err != nil {
		return fmt.Errorf("yun139: %s: generate IV: %w", operation, err)
	}
	ciphertext, err := shareEncryptCBC(plaintext, shareAESKey, iv)
	if err != nil {
		return fmt.Errorf("yun139: %s: encrypt request: %w", operation, err)
	}
	payload := base64.StdEncoding.EncodeToString(append(iv, ciphertext...))
	endpoint := strings.TrimRight(c.endpoints.Share, "/") + pathname
	started := time.Now()
	host, logPath := requestLogTarget(endpoint)
	c.debug("开始分享请求", "操作", operation, "方法", http.MethodPost, "主机", host, "路径", logPath)
	statusCode := 0
	defer func() {
		fields := []any{"操作", operation, "方法", http.MethodPost, "主机", host, "路径", logPath, "状态码", statusCode, "耗时", time.Since(started)}
		if returnErr != nil {
			c.debug("分享请求失败", append(fields, safeErrorFields(returnErr)...)...)
			return
		}
		c.debug("分享请求成功", fields...)
	}()
	res, err := c.resty.R().
		SetContext(ctx).
		SetHeaders(c.shareHeaders()).
		SetBody(payload).
		SetContentLength(true).
		SetDoNotParseResponse(true).
		Post(endpoint)
	if err != nil {
		return fmt.Errorf("yun139: %s: %w", operation, err)
	}
	statusCode = res.StatusCode()
	defer res.RawBody().Close()
	responseBody, err := io.ReadAll(io.LimitReader(res.RawBody(), shareMaxResponseSize+1))
	if err != nil {
		return fmt.Errorf("yun139: %s: read response: %w", operation, err)
	}
	if len(responseBody) > shareMaxResponseSize {
		return fmt.Errorf("yun139: %s: response exceeds size limit", operation)
	}
	if statusCode < 200 || statusCode >= 300 {
		return &APIError{Operation: operation, StatusCode: statusCode, Message: http.StatusText(statusCode)}
	}

	decrypted, err := shareDecodeResponse(responseBody)
	if err != nil {
		return fmt.Errorf("yun139: %s: decode encrypted response: %w", operation, err)
	}
	var envelope shareResponse
	if err := json.Unmarshal(decrypted, &envelope); err != nil {
		return fmt.Errorf("yun139: %s: decode response: %w", operation, err)
	}
	if envelope.Success == nil {
		return fmt.Errorf("yun139: %s: response is missing success status", operation)
	}
	if !*envelope.Success {
		message := envelope.Message
		if message == "" {
			message = "provider rejected request"
		}
		return &APIError{Operation: operation, StatusCode: statusCode, Code: envelope.Code, Message: message}
	}
	if result != nil {
		if len(envelope.Data) == 0 || bytes.Equal(envelope.Data, []byte("null")) {
			return fmt.Errorf("yun139: %s: response is missing data", operation)
		}
		if err := json.Unmarshal(envelope.Data, result); err != nil {
			return fmt.Errorf("yun139: %s: decode response data: %w", operation, err)
		}
	}
	return nil
}

func (c *Client) shareHeaders() map[string]string {
	headers := map[string]string{
		"Accept":            "application/json, text/plain, */*",
		"CMS-DEVICE":        "default",
		"Content-Type":      "application/json;charset=UTF-8",
		"Hcy-Cool-Flag":     "1",
		"Origin":            "https://yun.139.com",
		"Referer":           "https://yun.139.com/",
		"User-Agent":        "Mozilla/5.0",
		"X-Deviceinfo":      "||9|12.27.0|firefox|140.0|||linux unknown|1920X526|zh-CN|||",
		"X-M4c-Caller":      "PC",
		"X-Yun-Api-Version": "v1",
	}
	if authorization := strings.TrimSpace(c.authorization()); authorization != "" {
		if !strings.HasPrefix(strings.ToLower(authorization), "basic ") {
			authorization = "Basic " + authorization
		}
		headers["Authorization"] = authorization
	}
	return headers
}

func shareEncryptCBC(plaintext, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != block.BlockSize() {
		return nil, fmt.Errorf("invalid IV length %d", len(iv))
	}
	padding := block.BlockSize() - len(plaintext)%block.BlockSize()
	padded := make([]byte, len(plaintext)+padding)
	copy(padded, plaintext)
	for i := len(plaintext); i < len(padded); i++ {
		padded[i] = byte(padding)
	}
	encrypted := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(encrypted, padded)
	return encrypted, nil
}

func shareDecryptCBC(ciphertext, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != block.BlockSize() {
		return nil, fmt.Errorf("invalid IV length %d", len(iv))
	}
	if len(ciphertext) == 0 || len(ciphertext)%block.BlockSize() != 0 {
		return nil, fmt.Errorf("invalid ciphertext length %d", len(ciphertext))
	}
	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)
	padding := int(plaintext[len(plaintext)-1])
	if padding == 0 || padding > block.BlockSize() || padding > len(plaintext) {
		return nil, fmt.Errorf("invalid PKCS#7 padding")
	}
	for _, value := range plaintext[len(plaintext)-padding:] {
		if int(value) != padding {
			return nil, fmt.Errorf("invalid PKCS#7 padding")
		}
	}
	return plaintext[:len(plaintext)-padding], nil
}

func shareDecodeResponse(body []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty response")
	}
	if trimmed[0] == '{' {
		return trimmed, nil
	}
	encoded := strings.TrimSpace(string(trimmed))
	if len(encoded) >= 2 && encoded[0] == '"' {
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return nil, fmt.Errorf("invalid JSON string envelope")
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid base64 envelope")
	}
	if len(decoded) <= aes.BlockSize {
		return nil, fmt.Errorf("encrypted envelope is too short")
	}
	return shareDecryptCBC(decoded[aes.BlockSize:], shareAESKey, decoded[:aes.BlockSize])
}
