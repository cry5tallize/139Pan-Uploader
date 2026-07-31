package yun139

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type baseResponse struct {
	Success *bool  `json:"success"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (c *Client) doJSON(ctx context.Context, operation, endpoint string, body any, headers map[string]string, result any) (responseBody []byte, returnErr error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: encode request: %w", operation, err)
	}
	started := time.Now()
	host, pathname := requestLogTarget(endpoint)
	c.debug("开始请求", "操作", operation, "方法", http.MethodPost, "主机", host, "路径", pathname)
	statusCode := 0
	defer func() {
		fields := []any{"操作", operation, "方法", http.MethodPost, "主机", host, "路径", pathname, "状态码", statusCode, "耗时", time.Since(started)}
		if returnErr != nil {
			c.debug("请求失败", append(fields, safeErrorFields(returnErr)...)...)
			return
		}
		c.debug("请求成功", fields...)
	}()

	request := c.resty.R().
		SetContext(ctx).
		SetHeaders(headers).
		SetHeader("Content-Type", "application/json;charset=UTF-8").
		SetBody(payload).
		SetContentLength(true).
		SetDoNotParseResponse(true)
	res, err := request.Post(endpoint)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: %w", operation, err)
	}
	statusCode = res.StatusCode()
	defer res.RawBody().Close()
	responseBody, err = io.ReadAll(io.LimitReader(res.RawBody(), (16<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: read response: %w", operation, err)
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, &APIError{Operation: operation, StatusCode: statusCode, Message: providerHTTPErrorMessage(statusCode, responseBody)}
	}
	if len(responseBody) > 16<<20 {
		return nil, fmt.Errorf("yun139: %s: response exceeds size limit", operation)
	}
	var base baseResponse
	if err := json.Unmarshal(responseBody, &base); err == nil && base.Success != nil && !*base.Success {
		message := base.Message
		if message == "" {
			message = "provider rejected request"
		}
		return nil, &APIError{Operation: operation, StatusCode: statusCode, Code: base.Code, Message: message}
	}
	if result != nil {
		if err := json.Unmarshal(responseBody, result); err != nil {
			return nil, fmt.Errorf("yun139: %s: decode response: %w", operation, err)
		}
	}
	return responseBody, nil
}

func safeErrorFields(err error) []any {
	fields := []any{"错误类型", fmt.Sprintf("%T", err), "错误", safeErrorMessage(err)}
	var apiError *APIError
	if errors.As(err, &apiError) {
		fields = append(fields, "状态码", apiError.StatusCode, "业务码", apiError.Code)
	}
	return fields
}

func safeErrorMessage(err error) string {
	if err == nil {
		return ""
	}

	var apiError *APIError
	if errors.As(err, &apiError) {
		message := compactErrorText(apiError.Message)
		// API errors built by external callers may still contain an unstructured
		// response body. Do not copy structured bodies into logs.
		if apiError.StatusCode != 0 && apiError.Code == "" && looksLikeResponseBody(message) {
			if statusText := http.StatusText(apiError.StatusCode); statusText != "" {
				message = statusText
			} else {
				message = "provider request failed"
			}
		}
		if message == "" {
			message = "provider request failed"
		}
		copy := *apiError
		copy.Message = message
		return compactErrorText(copy.Error())
	}

	var urlError *url.Error
	if errors.As(err, &urlError) {
		host, pathname := requestLogTarget(urlError.URL)
		target := host + pathname
		if target == "" {
			target = "remote endpoint"
		}
		return compactErrorText(fmt.Sprintf("%s %s: %s", urlError.Op, target, safeErrorMessage(urlError.Err)))
	}

	return compactErrorText(err.Error())
}

func providerHTTPErrorMessage(statusCode int, body []byte) string {
	var response baseResponse
	if err := json.Unmarshal(body, &response); err == nil {
		if message := compactErrorText(response.Message); message != "" {
			return message
		}
	}
	if message := http.StatusText(statusCode); message != "" {
		return message
	}
	return "provider request failed"
}

func looksLikeResponseBody(message string) bool {
	message = strings.TrimSpace(message)
	return strings.HasPrefix(message, "{") ||
		strings.HasPrefix(message, "[") ||
		strings.HasPrefix(message, "<")
}

func compactErrorText(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	const maxRunes = 512
	runes := []rune(message)
	if len(runes) > maxRunes {
		message = string(runes[:maxRunes]) + "..."
	}
	return message
}

func requestLogTarget(endpoint string) (string, string) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", ""
	}
	return parsed.Host, parsed.EscapedPath()
}

func (c *Client) signedHeaders(payload []byte, serviceType string, newAPI bool) (map[string]string, error) {
	nonce, err := c.randomString(16)
	if err != nil {
		return nil, err
	}
	timestamp := c.now().Format("2006-01-02 15:04:05")
	signature := calculateSignature(string(payload), timestamp, nonce)
	headers := map[string]string{
		"Accept":              "application/json, text/plain, */*",
		"Authorization":       "Basic " + stripBasicScheme(c.authorization()),
		"Cms-Device":          "default",
		"Mcloud-Channel":      "1000101",
		"Mcloud-Client":       "10701",
		"Mcloud-Sign":         fmt.Sprintf("%s,%s,%s", timestamp, nonce, signature),
		"Mcloud-Version":      "7.14.0",
		"X-DeviceInfo":        "||9|7.14.0|chrome|120.0.0.0|||windows 10||zh-CN|||",
		"X-Huawei-ChannelSrc": "10000034",
		"X-Inner-Ntwk":        "2",
		"X-M4c-Caller":        "PC",
		"X-M4c-Src":           "10002",
		"X-SvcType":           serviceType,
	}
	if newAPI {
		headers["Caller"] = "web"
		headers["Mcloud-Route"] = "001"
		headers["X-Yun-Api-Version"] = "v1"
		headers["X-Yun-App-Channel"] = "10000034"
		headers["X-Yun-Channel-Source"] = "10000034"
		headers["X-Yun-Client-Info"] = "||9|7.14.0|chrome|120.0.0.0|||windows 10||zh-CN|||dW5kZWZpbmVk||"
		headers["X-Yun-Module-Type"] = "100"
		headers["X-Yun-Svc-Type"] = "1"
	} else {
		headers["Origin"] = "https://yun.139.com"
		headers["Referer"] = "https://yun.139.com/w/"
		headers["Inner-Hcy-Router-Https"] = "1"
	}
	return headers, nil
}

func (c *Client) doSignedJSON(ctx context.Context, operation, endpoint string, serviceType string, newAPI bool, body any, result any) ([]byte, error) {
	if strings.TrimSpace(c.authorization()) == "" {
		return nil, fmt.Errorf("%w: authorization is required for %s", ErrInvalidCredentials, operation)
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: encode request: %w", operation, err)
	}
	headers, err := c.signedHeaders(payload, serviceType, newAPI)
	if err != nil {
		return nil, err
	}
	return c.doJSON(ctx, operation, endpoint, body, headers, result)
	//res, err := c.doJSON(ctx, operation, endpoint, body, headers, result)
	//params := map[string]any{
	//	"headers":   headers,
	//	"operation": operation,
	//	"endpoint":  endpoint,
	//	"service":   serviceType,
	//	"new_api":   newAPI,
	//	"body":      string(payload),
	//	"result":    string(res),
	//}
	//v, _ := json.Marshal(&params)
	//fmt.Println(string(v))
	//return res, err
}

func calculateSignature(body, timestamp, nonce string) string {
	escaped := url.QueryEscape(body)
	escaped = strings.ReplaceAll(escaped, "+", "%20")
	escaped = strings.ReplaceAll(escaped, "%21", "!")
	escaped = strings.ReplaceAll(escaped, "%27", "'")
	escaped = strings.ReplaceAll(escaped, "%28", "(")
	escaped = strings.ReplaceAll(escaped, "%29", ")")
	escaped = strings.ReplaceAll(escaped, "%2A", "*")
	characters := strings.Split(escaped, "")
	sort.Strings(characters)
	sortedBody := base64.StdEncoding.EncodeToString([]byte(strings.Join(characters, "")))
	first := md5Hex(sortedBody) + md5Hex(timestamp+":"+nonce)
	return strings.ToUpper(md5Hex(first))
}

func md5Hex(value string) string {
	digest := md5.Sum([]byte(value))
	return hex.EncodeToString(digest[:])
}
