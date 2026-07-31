package yun139

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	mailLoginEndpoint  = "https://mail.10086.cn/Login/Login.ashx"
	artifactEndpoint   = "https://smsrebuild1.mail.10086.cn/setting/s"
	thirdLoginEndpoint = "https://user-njs.yun.139.com/user/thirdlogin"
	refreshEndpoint    = "https://aas.caiyun.feixin.10086.cn:443/tellin/authTokenRefresh.do"
	refreshWindow      = 15 * 24 * time.Hour
)

type authorizationParts struct {
	prefix    string
	account   string
	token     string
	expiresAt time.Time
}

func parseAuthorization(value string) (authorizationParts, error) {
	value = stripBasicScheme(value)
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return authorizationParts{}, fmt.Errorf("%w: authorization is not valid base64", ErrInvalidCredentials)
	}
	parts := strings.SplitN(string(decoded), ":", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return authorizationParts{}, fmt.Errorf("%w: authorization has an invalid format", ErrInvalidCredentials)
	}
	tokenParts := strings.Split(parts[2], "|")
	if len(tokenParts) < 4 {
		return authorizationParts{}, fmt.Errorf("%w: authorization token has an invalid format", ErrInvalidCredentials)
	}
	expiresMillis, err := strconv.ParseInt(tokenParts[3], 10, 64)
	if err != nil || expiresMillis <= 0 {
		return authorizationParts{}, fmt.Errorf("%w: authorization expiry is invalid", ErrInvalidCredentials)
	}
	return authorizationParts{
		prefix:    parts[0],
		account:   parts[1],
		token:     parts[2],
		expiresAt: time.UnixMilli(expiresMillis),
	}, nil
}

func stripBasicScheme(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(strings.ToLower(value), "basic ") {
		return strings.TrimSpace(value[6:])
	}
	return value
}

func (c *Client) Initialize(ctx context.Context) (Credentials, error) {
	c.info("开始初始化客户端")
	c.info("初始化步骤 1/3：检查登录状态")
	credentials := c.Credentials()
	if credentials.Authorization == "" {
		if _, err := c.Login(ctx); err != nil {
			c.error("客户端初始化失败", append([]any{"阶段", "登录"}, safeErrorFields(err)...)...)
			return Credentials{}, err
		}
	} else {
		parts, err := parseAuthorization(credentials.Authorization)
		if err != nil || !parts.expiresAt.After(c.now()) {
			if !canPasswordLogin(credentials) {
				if err != nil {
					c.error("客户端初始化失败", append([]any{"阶段", "校验令牌"}, safeErrorFields(err)...)...)
					return Credentials{}, err
				}
				err := fmt.Errorf("%w: authorization has expired", ErrInvalidCredentials)
				c.error("客户端初始化失败", append([]any{"阶段", "校验令牌"}, safeErrorFields(err)...)...)
				return Credentials{}, err
			}
			c.warn("初始化令牌不可用，回退到密码登录")
			if _, loginErr := c.Login(ctx); loginErr != nil {
				c.error("客户端初始化失败", append([]any{"阶段", "密码登录回退"}, safeErrorFields(loginErr)...)...)
				return Credentials{}, loginErr
			}
		} else {
			credentials = c.updateAuthorizationMetadata(credentials.Authorization, stripBasicScheme(credentials.Authorization), parts.account)
			if parts.expiresAt.Sub(c.now()) <= refreshWindow {
				if _, err := c.Refresh(ctx); err != nil {
					if !canPasswordLogin(credentials) {
						c.error("客户端初始化失败", append([]any{"阶段", "刷新令牌"}, safeErrorFields(err)...)...)
						return Credentials{}, err
					}
					c.warn("初始化刷新令牌失败，回退到密码登录", safeErrorFields(err)...)
					if _, loginErr := c.Login(ctx); loginErr != nil {
						combinedErr := fmt.Errorf("yun139: refresh authorization: %v; password login: %w", err, loginErr)
						c.error("客户端初始化失败", append([]any{"阶段", "密码登录回退"}, safeErrorFields(combinedErr)...)...)
						return Credentials{}, combinedErr
					}
				}
			}
		}
	}
	c.info("初始化步骤 2/3：发现服务路由")
	if _, err := c.DiscoverRoutes(ctx); err != nil {
		c.error("客户端初始化失败", append([]any{"阶段", "发现路由"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	c.info("初始化步骤 3/3：启动令牌自动刷新")
	if err := c.StartAutoRefresh(); err != nil {
		c.error("客户端初始化失败", append([]any{"阶段", "启动自动刷新"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	c.info("客户端初始化成功")
	return c.Credentials(), nil
}

func canPasswordLogin(credentials Credentials) bool {
	return credentials.Username != "" && credentials.Password != "" && credentials.MailCookies != ""
}

func (c *Client) Login(ctx context.Context) (Credentials, error) {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	credentials := c.Credentials()
	if !canPasswordLogin(credentials) {
		err := fmt.Errorf("%w: username, password, and mail cookies are required", ErrInvalidCredentials)
		c.error("密码登录失败", append([]any{"阶段", "校验凭据"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	c.info("开始密码登录")
	c.info("密码登录步骤 1/3：提交邮箱凭据")
	sid, cookies, err := c.passwordLogin(ctx, credentials)
	if err != nil {
		c.error("密码登录失败", append([]any{"阶段", "提交邮箱凭据"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	credentials.MailCookies = cookies
	c.info("密码登录步骤 2/3：交换登录凭证")
	artifact, err := c.exchangeArtifact(ctx, sid, cookies)
	if err != nil {
		c.error("密码登录失败", append([]any{"阶段", "交换登录凭证"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	c.info("密码登录步骤 3/3：获取云盘令牌")
	account, userDomainID, token, err := c.thirdPartyLogin(ctx, credentials.Username, artifact)
	if err != nil {
		c.error("密码登录失败", append([]any{"阶段", "获取云盘令牌"}, safeErrorFields(err)...)...)
		return Credentials{}, err
	}
	credentials.Authorization = base64.StdEncoding.EncodeToString([]byte("pc:" + account + ":" + token))
	credentials.Account = account
	credentials.UserDomainID = userDomainID
	c.setCredentials(credentials)
	c.info("密码登录成功")
	return credentials, nil
}

func (c *Client) Refresh(ctx context.Context) (result Credentials, returnErr error) {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	c.info("开始检查并刷新令牌")
	defer func() {
		if returnErr != nil {
			c.error("令牌刷新失败", safeErrorFields(returnErr)...)
		}
	}()
	credentials := c.Credentials()
	parts, err := parseAuthorization(credentials.Authorization)
	if err != nil {
		return Credentials{}, err
	}
	credentials.Authorization = stripBasicScheme(credentials.Authorization)
	credentials.Account = parts.account
	if !parts.expiresAt.After(c.now()) {
		return Credentials{}, fmt.Errorf("%w: authorization has expired", ErrInvalidCredentials)
	}
	if parts.expiresAt.Sub(c.now()) > refreshWindow {
		c.setCredentials(credentials)
		c.info("令牌仍在有效期内，跳过刷新", "剩余有效期", parts.expiresAt.Sub(c.now()))
		return credentials, nil
	}
	type refreshRequest struct {
		XMLName    xml.Name `xml:"root"`
		Token      string   `xml:"token"`
		Account    string   `xml:"account"`
		ClientType string   `xml:"clienttype"`
	}
	payload, err := xml.Marshal(refreshRequest{Token: parts.token, Account: parts.account, ClientType: "656"})
	if err != nil {
		return Credentials{}, fmt.Errorf("yun139: refresh authorization: encode request: %w", err)
	}
	c.debug("开始请求", "操作", "刷新令牌", "方法", http.MethodPost, "主机", "aas.caiyun.feixin.10086.cn", "路径", "/tellin/authTokenRefresh.do")
	started := time.Now()
	res, err := c.resty.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/xml").
		SetBody(payload).
		SetContentLength(true).
		SetDoNotParseResponse(true).
		Post(refreshEndpoint)
	if err != nil {
		c.debug("请求失败", append([]any{"操作", "刷新令牌", "耗时", time.Since(started)}, safeErrorFields(err)...)...)
		return Credentials{}, fmt.Errorf("yun139: refresh authorization: %w", err)
	}
	defer res.RawBody().Close()
	if res.StatusCode() < 200 || res.StatusCode() >= 300 {
		c.debug("请求失败", "操作", "刷新令牌", "状态码", res.StatusCode(), "耗时", time.Since(started))
		return Credentials{}, &APIError{Operation: "refresh authorization", StatusCode: res.StatusCode(), Message: http.StatusText(res.StatusCode())}
	}
	c.debug("请求成功", "操作", "刷新令牌", "状态码", res.StatusCode(), "耗时", time.Since(started))
	var response struct {
		Return string `xml:"return"`
		Token  string `xml:"token"`
		Desc   string `xml:"desc"`
	}
	if err := xml.NewDecoder(io.LimitReader(res.RawBody(), 1<<20)).Decode(&response); err != nil {
		return Credentials{}, fmt.Errorf("yun139: refresh authorization: decode response: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.RawBody(), 1<<20))
	if response.Return != "0" || response.Token == "" {
		return Credentials{}, &APIError{Operation: "refresh authorization", Code: response.Return, Message: response.Desc}
	}
	credentials.Authorization = base64.StdEncoding.EncodeToString([]byte(parts.prefix + ":" + parts.account + ":" + response.Token))
	c.setCredentials(credentials)
	c.info("令牌刷新成功")
	return credentials, nil
}

func (c *Client) passwordLogin(ctx context.Context, credentials Credentials) (string, string, error) {
	cguid := strconv.FormatInt(c.now().UnixMilli(), 10)
	form := url.Values{
		"UserName":             {credentials.Username},
		"passOld":              {""},
		"auto":                 {"on"},
		"Password":             {sha1Hex("fetion.com.cn:" + credentials.Password)},
		"webIndexPagePwdLogin": {"1"},
		"pwdType":              {"1"},
		"clientId":             {"1003"},
		"authType":             {"2"},
	}
	redirectClient := *c.resty.GetClient()
	redirectClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	loginClient := resty.NewWithClient(&redirectClient)
	started := time.Now()
	c.debug("开始请求", "操作", "邮箱密码登录", "方法", http.MethodPost, "主机", "mail.10086.cn", "路径", "/Login/Login.ashx")
	res, err := loginClient.R().
		SetContext(ctx).
		SetHeaders(map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
			"Cookie":       credentials.MailCookies,
			"Accept":       "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			"Origin":       "https://mail.10086.cn",
			"Referer":      "https://mail.10086.cn/default.html?u=" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(credentials.Username))) + "&cguid=" + cguid,
			"User-Agent":   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/141.0.0.0 Safari/537.36",
		}).
		SetBody(form.Encode()).
		SetContentLength(true).
		SetDoNotParseResponse(true).
		Post(mailLoginEndpoint)
	if err != nil {
		c.debug("请求失败", append([]any{"操作", "邮箱密码登录", "耗时", time.Since(started)}, safeErrorFields(err)...)...)
		return "", "", fmt.Errorf("yun139: password login: %w", err)
	}
	defer res.RawBody().Close()
	if res.StatusCode() < 200 || res.StatusCode() >= 400 {
		c.debug("请求失败", "操作", "邮箱密码登录", "状态码", res.StatusCode(), "耗时", time.Since(started))
		return "", "", &APIError{Operation: "password login", StatusCode: res.StatusCode(), Message: http.StatusText(res.StatusCode())}
	}
	c.debug("请求成功", "操作", "邮箱密码登录", "状态码", res.StatusCode(), "耗时", time.Since(started))
	sid, returnedCGUID := loginIdentifiers(res.RawResponse)
	if sid == "" || returnedCGUID == "" {
		return "", "", errors.New("yun139: password login: response is missing sid or cguid")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.RawBody(), 1<<20))
	return sid, mergeCookies(credentials.MailCookies, res.Cookies()), nil
}

func loginIdentifiers(res *http.Response) (string, string) {
	var sid, cguid string
	if location := res.Header.Get("Location"); location != "" {
		if parsed, err := url.Parse(location); err == nil {
			sid = parsed.Query().Get("sid")
			cguid = parsed.Query().Get("cguid")
		}
	}
	for _, cookie := range res.Cookies() {
		switch strings.ToLower(cookie.Name) {
		case "os_sso_sid":
			if sid == "" {
				sid = cookie.Value
			}
		case "cguid":
			if cguid == "" {
				cguid = cookie.Value
			}
		}
	}
	return sid, cguid
}

func mergeCookies(existing string, additions []*http.Cookie) string {
	values := make(map[string]string)
	order := make([]string, 0)
	for _, item := range strings.Split(existing, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || name == "" {
			continue
		}
		if _, found := values[name]; !found {
			order = append(order, name)
		}
		values[name] = value
	}
	for _, cookie := range additions {
		if cookie.Name == "" || cookie.MaxAge < 0 {
			continue
		}
		if _, found := values[cookie.Name]; !found {
			order = append(order, cookie.Name)
		}
		values[cookie.Name] = cookie.Value
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		parts = append(parts, name+"="+values[name])
	}
	return strings.Join(parts, "; ")
}

func (c *Client) exchangeArtifact(ctx context.Context, sid, cookies string) (string, error) {
	rmkey := cookieValue(cookies, "RMKEY")
	if rmkey == "" {
		return "", errors.New("yun139: artifact exchange: RMKEY cookie is missing")
	}
	query := url.Values{"func": {"umc:getArtifact"}, "sid": {sid}, "cguid": {strconv.FormatInt(c.now().UnixMilli(), 10)}}
	started := time.Now()
	c.debug("开始请求", "操作", "交换登录凭证", "方法", http.MethodPost, "主机", "smsrebuild1.mail.10086.cn", "路径", "/setting/s")
	res, err := c.resty.R().
		SetContext(ctx).
		SetHeaders(map[string]string{
			"Cookie":       "RMKEY=" + rmkey,
			"Content-Type": "text/xml; charset=utf-8",
			"User-Agent":   "okhttp/4.12.0",
		}).
		SetDoNotParseResponse(true).
		Post(artifactEndpoint + "?" + query.Encode())
	if err != nil {
		c.debug("请求失败", append([]any{"操作", "交换登录凭证", "耗时", time.Since(started)}, safeErrorFields(err)...)...)
		return "", fmt.Errorf("yun139: artifact exchange: %w", err)
	}
	defer res.RawBody().Close()
	if res.StatusCode() < 200 || res.StatusCode() >= 300 {
		c.debug("请求失败", "操作", "交换登录凭证", "状态码", res.StatusCode(), "耗时", time.Since(started))
		return "", &APIError{Operation: "artifact exchange", StatusCode: res.StatusCode(), Message: http.StatusText(res.StatusCode())}
	}
	c.debug("请求成功", "操作", "交换登录凭证", "状态码", res.StatusCode(), "耗时", time.Since(started))
	var response struct {
		Var struct {
			Artifact string `json:"artifact"`
		} `json:"var"`
	}
	if err := json.NewDecoder(io.LimitReader(res.RawBody(), 1<<20)).Decode(&response); err != nil {
		return "", fmt.Errorf("yun139: artifact exchange: decode response: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.RawBody(), 1<<20))
	if response.Var.Artifact == "" {
		return "", errors.New("yun139: artifact exchange: response is missing artifact")
	}
	return response.Var.Artifact, nil
}

func cookieValue(header, wanted string) string {
	for _, item := range strings.Split(header, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(item), "=")
		if ok && strings.EqualFold(name, wanted) {
			return value
		}
	}
	return ""
}

func (c *Client) thirdPartyLogin(ctx context.Context, username, artifact string) (string, string, string, error) {
	body := map[string]any{
		"clientkey_decrypt": "l3TryM&Q+X7@dzwk)qP",
		"clienttype":        "886",
		"cpid":              "507",
		"dycpwd":            artifact,
		"extInfo":           map[string]any{"ifOpenAccount": "0"},
		"loginMode":         "0",
		"msisdn":            username,
		"pintype":           "13",
		"secinfo":           strings.ToUpper(sha1Hex("fetion.com.cn:" + artifact)),
		"version":           "20250901",
	}
	headers := map[string]string{
		"Content-Type":        "text/plain;charset=UTF-8",
		"User-Agent":          "okhttp/3.12.2",
		"hcy-cool-flag":       "1",
		"x-huawei-channelSrc": "10246600",
		"x-MM-Source":         "0",
		"x-UserAgent":         "android|23116PN5BC|android15|1.2.6|||1440x3200|10246600",
		"x-DeviceInfo":        "4|127.0.0.1|5|1.2.6|Xiaomi|23116PN5BC||02-00-00-00-00-00|android 15|1440x3200|android|||",
	}
	outer, err := c.doEncryptedJSON(ctx, "third-party login", thirdLoginEndpoint, body, headers, loginKeyHex, nil)
	if err != nil {
		return "", "", "", err
	}
	var envelope struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(outer, &envelope); err != nil || envelope.Data == "" {
		return "", "", "", errors.New("yun139: third-party login: response is missing encrypted data")
	}
	innerCiphertext, err := hex.DecodeString(envelope.Data)
	if err != nil {
		return "", "", "", errors.New("yun139: third-party login: invalid inner response encoding")
	}
	innerKey, err := hex.DecodeString(loginInnerKeyHex)
	if err != nil {
		return "", "", "", fmt.Errorf("yun139: third-party login: decode inner key: %w", err)
	}
	inner, err := aesECBDecrypt(innerCiphertext, innerKey)
	if err != nil {
		return "", "", "", fmt.Errorf("yun139: third-party login: decrypt inner response: %w", err)
	}
	var response struct {
		AuthToken    string `json:"authToken"`
		Account      string `json:"account"`
		UserDomainID string `json:"userDomainId"`
	}
	if err := json.Unmarshal(inner, &response); err != nil {
		return "", "", "", fmt.Errorf("yun139: third-party login: decode inner response: %w", err)
	}
	if response.AuthToken == "" || response.Account == "" || response.UserDomainID == "" {
		return "", "", "", errors.New("yun139: third-party login: response is missing credentials")
	}
	return response.Account, response.UserDomainID, response.AuthToken, nil
}

func sha1Hex(value string) string {
	digest := sha1.Sum([]byte(value))
	return hex.EncodeToString(digest[:])
}
