package yun139

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	loginKeyHex      = "73634235495062495331515373756c734e7253306c673d3d"
	loginInnerKeyHex = "7150714477323633586746674c337538"
)

func pkcs7Pad(data []byte, blockSize int) ([]byte, error) {
	if blockSize < 1 || blockSize > 255 {
		return nil, fmt.Errorf("pkcs7: invalid block size %d", blockSize)
	}
	padding := blockSize - len(data)%blockSize
	result := make([]byte, len(data)+padding)
	copy(result, data)
	for i := len(data); i < len(result); i++ {
		result[i] = byte(padding)
	}
	return result, nil
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if blockSize < 1 || blockSize > 255 {
		return nil, fmt.Errorf("pkcs7: invalid block size %d", blockSize)
	}
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("pkcs7: invalid padded length")
	}
	padding := int(data[len(data)-1])
	if padding == 0 || padding > blockSize || padding > len(data) {
		return nil, errors.New("pkcs7: invalid padding")
	}
	for _, value := range data[len(data)-padding:] {
		if int(value) != padding {
			return nil, errors.New("pkcs7: invalid padding")
		}
	}
	return data[:len(data)-padding], nil
}

func aesCBCEncrypt(plaintext, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cbc: create cipher: %w", err)
	}
	if len(iv) != block.BlockSize() {
		return nil, fmt.Errorf("aes cbc: invalid IV length %d", len(iv))
	}
	padded, err := pkcs7Pad(plaintext, block.BlockSize())
	if err != nil {
		return nil, err
	}
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)
	return ciphertext, nil
}

func aesCBCDecrypt(ciphertext, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cbc: create cipher: %w", err)
	}
	if len(iv) != block.BlockSize() {
		return nil, fmt.Errorf("aes cbc: invalid IV length %d", len(iv))
	}
	if len(ciphertext) == 0 || len(ciphertext)%block.BlockSize() != 0 {
		return nil, errors.New("aes cbc: invalid ciphertext length")
	}
	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)
	return pkcs7Unpad(plaintext, block.BlockSize())
}

func aesECBDecrypt(ciphertext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes ecb: create cipher: %w", err)
	}
	if len(ciphertext) == 0 || len(ciphertext)%block.BlockSize() != 0 {
		return nil, errors.New("aes ecb: invalid ciphertext length")
	}
	plaintext := make([]byte, len(ciphertext))
	for offset := 0; offset < len(ciphertext); offset += block.BlockSize() {
		block.Decrypt(plaintext[offset:offset+block.BlockSize()], ciphertext[offset:offset+block.BlockSize()])
	}
	return pkcs7Unpad(plaintext, block.BlockSize())
}

func canonicalJSON(value any) ([]byte, error) {
	if text, ok := value.(string); ok {
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.UseNumber()
		var decoded any
		if err := decoder.Decode(&decoded); err == nil {
			var extra any
			if decoder.Decode(&extra) == io.EOF {
				value = decoded
			}
		}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var result strings.Builder
	if err := writeCanonicalJSON(&result, value); err != nil {
		return nil, err
	}
	return []byte(result.String()), nil
}

func writeCanonicalJSON(result *strings.Builder, value any) error {
	switch typed := value.(type) {
	case nil:
		result.WriteString("null")
	case bool:
		if typed {
			result.WriteString("true")
		} else {
			result.WriteString("false")
		}
	case string:
		decoder := json.NewDecoder(strings.NewReader(typed))
		decoder.UseNumber()
		var decoded any
		if err := decoder.Decode(&decoded); err == nil {
			var extra any
			if decoder.Decode(&extra) == io.EOF {
				return writeCanonicalJSON(result, decoded)
			}
		}
		writeJSONString(result, typed)
	case json.Number:
		result.WriteString(typed.String())
	case float64:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Errorf("canonical json: encode number: %w", err)
		}
		result.Write(encoded)
	case []any:
		result.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				result.WriteByte(',')
			}
			if err := writeCanonicalJSON(result, item); err != nil {
				return err
			}
		}
		result.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		result.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				result.WriteByte(',')
			}
			writeJSONString(result, key)
			result.WriteByte(':')
			if err := writeCanonicalJSON(result, typed[key]); err != nil {
				return err
			}
		}
		result.WriteByte('}')
	default:
		return fmt.Errorf("canonical json: unsupported value %T", value)
	}
	return nil
}

func writeJSONString(result *strings.Builder, value string) {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value) // Encoding a string to bytes.Buffer cannot fail.
	result.Write(bytes.TrimSuffix(encoded.Bytes(), []byte{'\n'}))
}

func (c *Client) doEncryptedJSON(ctx context.Context, operation, endpoint string, body any, headers map[string]string, keyHex string, result any) (decrypted []byte, returnErr error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: decode encryption key: %w", operation, err)
	}
	plaintext, err := canonicalJSON(body)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: encode request: %w", operation, err)
	}
	iv := make([]byte, aes.BlockSize)
	if err := c.readRandom(iv); err != nil {
		return nil, fmt.Errorf("yun139: %s: generate IV: %w", operation, err)
	}
	ciphertext, err := aesCBCEncrypt(plaintext, key, iv)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: encrypt request: %w", operation, err)
	}
	payload := base64.StdEncoding.EncodeToString(append(iv, ciphertext...))
	started := time.Now()
	host, pathname := requestLogTarget(endpoint)
	c.debug("开始加密请求", "操作", operation, "方法", http.MethodPost, "主机", host, "路径", pathname)
	statusCode := 0
	defer func() {
		fields := []any{"操作", operation, "方法", http.MethodPost, "主机", host, "路径", pathname, "状态码", statusCode, "耗时", time.Since(started)}
		if returnErr != nil {
			c.debug("加密请求失败", append(fields, safeErrorFields(returnErr)...)...)
			return
		}
		c.debug("加密请求成功", fields...)
	}()
	res, err := c.resty.R().
		SetContext(ctx).
		SetHeaders(headers).
		SetBody(payload).
		SetContentLength(true).
		SetDoNotParseResponse(true).
		Post(endpoint)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: %w", operation, err)
	}
	statusCode = res.StatusCode()
	defer res.RawBody().Close()
	responseBody, err := io.ReadAll(io.LimitReader(res.RawBody(), 8<<20))
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: read response: %w", operation, err)
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, &APIError{Operation: operation, StatusCode: statusCode, Message: http.StatusText(statusCode)}
	}
	decrypted, err = decryptEnvelope(responseBody, key)
	if err != nil {
		return nil, fmt.Errorf("yun139: %s: decrypt response: %w", operation, err)
	}
	var base baseResponse
	if err := json.Unmarshal(decrypted, &base); err == nil && base.Success != nil && !*base.Success {
		message := base.Message
		if message == "" {
			message = "provider rejected request"
		}
		return nil, &APIError{Operation: operation, StatusCode: statusCode, Code: base.Code, Message: message}
	}
	if result != nil {
		if err := json.Unmarshal(decrypted, result); err != nil {
			return nil, fmt.Errorf("yun139: %s: decode response: %w", operation, err)
		}
	}
	return decrypted, nil
}

func decryptEnvelope(responseBody, key []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(responseBody)
	if json.Valid(trimmed) && len(trimmed) > 0 && trimmed[0] != '"' {
		return trimmed, nil
	}
	var encoded string
	if len(trimmed) > 1 && trimmed[0] == '"' {
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return nil, errors.New("invalid encrypted response encoding")
		}
	} else {
		encoded = string(trimmed)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("invalid encrypted response encoding")
	}
	if len(decoded) < 2*aes.BlockSize || (len(decoded)-aes.BlockSize)%aes.BlockSize != 0 {
		return nil, errors.New("invalid encrypted response length")
	}
	return aesCBCDecrypt(decoded[aes.BlockSize:], key, decoded[:aes.BlockSize])
}
