package yun139

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

const routeEndpoint = "https://user-njs.yun.139.com/user/route/qryRoutePolicy"

func (c *Client) DiscoverRoutes(ctx context.Context) (Hosts, error) {
	c.info("开始发现服务路由")
	credentials := c.Credentials()
	originalAuthorization := credentials.Authorization
	credentials = c.updateAuthorizationMetadata(originalAuthorization, stripBasicScheme(originalAuthorization), credentials.Account)
	account := c.account()
	if account == "" {
		parts, err := parseAuthorization(c.authorization())
		if err != nil {
			return Hosts{}, err
		}
		account = parts.account
		credentials = c.updateAuthorizationMetadata(credentials.Authorization, credentials.Authorization, account)
		account = credentials.Account
	}
	body := map[string]any{
		"userInfo": map[string]any{
			"userType":    1,
			"accountType": 1,
			"accountName": account,
		},
		"modAddrType": 1,
	}
	var response struct {
		baseResponse
		Data struct {
			RoutePolicyList []struct {
				ModName  string `json:"modName"`
				HTTPSURL string `json:"httpsUrl"`
			} `json:"routePolicyList"`
		} `json:"data"`
	}
	if _, err := c.doSignedJSON(ctx, "discover routes", routeEndpoint, "1", false, body, &response); err != nil {
		c.error("服务路由发现失败", safeErrorFields(err)...)
		return Hosts{}, err
	}
	hosts := Hosts{}
	for _, route := range response.Data.RoutePolicyList {
		if route.ModName != "personal" && route.ModName != "family" && route.ModName != "group" {
			continue
		}
		host, err := validRouteHost(route.HTTPSURL)
		if err != nil {
			routeErr := fmt.Errorf("yun139: discover routes: %s route: %w", route.ModName, err)
			c.error("服务路由发现失败", append([]any{"模块", route.ModName}, safeErrorFields(routeErr)...)...)
			return Hosts{}, routeErr
		}
		switch route.ModName {
		case "personal":
			hosts.Personal = host
		case "family":
			hosts.Family = host
		case "group":
			hosts.Group = host
		}
		c.info("发现服务路由", "模块", route.ModName, "主机", host)
	}
	if hosts.Personal == "" {
		err := fmt.Errorf("yun139: discover routes: personal route is missing")
		c.error("服务路由发现失败", safeErrorFields(err)...)
		return Hosts{}, err
	}
	c.setHosts(hosts)
	c.info("服务路由发现完成")
	return hosts, nil
}

func validRouteHost(value string) (string, error) {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid HTTPS URL")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("route URL contains a query or fragment")
	}
	return strings.TrimRight(value, "/"), nil
}
