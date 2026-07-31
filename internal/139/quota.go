package yun139

import (
	"context"
	"fmt"
	"strings"
)

const megabyte = int64(1024 * 1024)

type quotaRequest struct {
	UserDomainID string `json:"userDomainId,omitempty"`
}

type quotaResponse struct {
	baseResponse
	Data struct {
		FreeDiskSize int64 `json:"freeDiskSize"`
		DiskSize     int64 `json:"diskSize"`
	} `json:"data"`
}

func (c *Client) Quota(ctx context.Context, spaces ...Space) (result Quota, returnErr error) {
	space := PersonalNew
	if len(spaces) > 1 {
		return Quota{}, fmt.Errorf("yun139: quota accepts at most one space")
	}
	if len(spaces) == 1 {
		space = spaces[0]
	}
	if space == Share {
		return Quota{}, fmt.Errorf("%w: quota for space %q", ErrUnsupported, space)
	}
	c.info("开始查询容量", "空间", space)
	defer func() {
		if returnErr != nil {
			c.error("查询容量失败", safeErrorFields(returnErr)...)
			return
		}
		c.info("查询容量成功", "总字节", result.TotalBytes, "已用字节", result.UsedBytes)
	}()
	credentials := c.Credentials()
	//if credentials.UserDomainID == "" {
	//	return Quota{}, fmt.Errorf("%w: user domain ID is required for quota", ErrInvalidCredentials)
	//}
	host := c.endpoints.User
	serviceType := "1"
	if space == Family {
		serviceType = "2"
	}
	var response quotaResponse
	_, err := c.doSignedJSON(ctx, "get disk quota", strings.TrimRight(host, "/")+"/user/disk/quota/detail", serviceType, false,
		quotaRequest{UserDomainID: credentials.UserDomainID}, &response)
	if err != nil {
		return Quota{}, err
	}
	return Quota{
		TotalBytes: response.Data.DiskSize * megabyte,
		UsedBytes:  (response.Data.DiskSize - response.Data.FreeDiskSize) * megabyte,
	}, nil
}

func (c *Client) GetQuota(ctx context.Context, spaces ...Space) (Quota, error) {
	return c.Quota(ctx, spaces...)
}
