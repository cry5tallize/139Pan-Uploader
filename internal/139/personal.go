package yun139

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
)

const defaultCloudHost = "https://yun.139.com"

type accountInfo struct {
	Account     string `json:"account"`
	AccountType int    `json:"accountType"`
}

type pageInfo struct {
	PageCursor string `json:"pageCursor,omitempty"`
	PageSize   int    `json:"pageSize"`
	PageNum    int    `json:"pageNum,omitempty"`
}

type personalListRequest struct {
	ImageThumbnailStyleList []string `json:"imageThumbnailStyleList"`
	OrderBy                 string   `json:"orderBy"`
	OrderDirection          string   `json:"orderDirection"`
	PageInfo                pageInfo `json:"pageInfo"`
	ParentFileID            string   `json:"parentFileId"`
}

type personalThumbnail struct {
	Style string `json:"style"`
	URL   string `json:"url"`
}

type personalFile struct {
	FileID        string              `json:"fileId"`
	Name          string              `json:"name"`
	Size          int64               `json:"size"`
	Type          string              `json:"type"`
	CreatedAt     string              `json:"createdAt"`
	UpdatedAt     string              `json:"updatedAt"`
	ThumbnailURLs []personalThumbnail `json:"thumbnailUrls"`
}

type personalListResponse struct {
	baseResponse
	Data struct {
		Items          []personalFile `json:"items"`
		NextPageCursor string         `json:"nextPageCursor"`
	} `json:"data"`
}

type fileIDsRequest struct {
	FileIDs        []string `json:"fileIds"`
	ToParentFileID string   `json:"toParentFileId,omitempty"`
}

type personalCreateRequest struct {
	ParentFileID   string `json:"parentFileId"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Type           string `json:"type"`
	FileRenameMode string `json:"fileRenameMode"`
}

type personalUpdateRequest struct {
	FileID      string `json:"fileId"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type personalLinkRequest struct {
	FileID string `json:"fileId"`
}

type personalLinkResponse struct {
	baseResponse
	Data struct {
		URL       string `json:"url"`
		CDNURL    string `json:"cdnUrl"`
		CDNSwitch bool   `json:"cdnSwitch"`
	} `json:"data"`
}

type VideoPreviewInfo struct {
	Category string          `json:"category,omitempty"`
	URLs     json.RawMessage `json:"urls,omitempty"`
	Raw      json.RawMessage `json:"-"`
}

type videoPreviewRequest struct {
	Category string `json:"category"`
	FileID   string `json:"fileId"`
}

type videoPreviewResponse struct {
	baseResponse
	Data json.RawMessage `json:"data"`
}

func (c *Client) List(ctx context.Context, request ListRequest) (result ListResult, returnErr error) {
	c.info("调度列表请求", "空间", request.Space, "父级ID", request.ParentID)
	defer func() {
		if returnErr != nil {
			c.error("列表请求失败", append([]any{"空间", request.Space, "父级ID", request.ParentID}, safeErrorFields(returnErr)...)...)
			return
		}
		c.info("列表请求完成", "空间", request.Space, "父级ID", request.ParentID, "项目数", len(result.Items), "已完成", result.Complete)
	}()
	switch request.Space {
	case PersonalNew:
		return c.listPersonal(ctx, request)
	case Personal:
		return c.listPersonalLegacy(ctx, request)
	case Family:
		return c.listFamily(ctx, request)
	case Group:
		return c.listGroup(ctx, request)
	default:
		return ListResult{}, fmt.Errorf("%w: list for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) ListAll(ctx context.Context, request ListRequest) ([]Item, error) {
	var items []Item
	for {
		previousCursor, previousPage, previousStart := request.PageCursor, request.PageNumber, request.StartNumber
		result, err := c.List(ctx, request)
		if err != nil {
			return nil, err
		}
		items = append(items, result.Items...)
		if result.Complete || len(result.Items) == 0 {
			return items, nil
		}
		if result.NextPageCursor == previousCursor && result.NextPageNumber == previousPage && result.NextStart == previousStart {
			return nil, fmt.Errorf("yun139: list all: provider pagination made no progress")
		}
		request.PageCursor = result.NextPageCursor
		request.PageNumber = result.NextPageNumber
		request.StartNumber = result.NextStart
	}
}

func (c *Client) DownloadURL(ctx context.Context, request LinkRequest) (result string, returnErr error) {
	c.info("开始解析下载链接", "空间", request.Space, "对象ID", request.Object.ID)
	defer func() {
		if returnErr != nil {
			c.error("解析下载链接失败", append([]any{"空间", request.Space, "对象ID", request.Object.ID}, safeErrorFields(returnErr)...)...)
			return
		}
		c.info("解析下载链接成功", "空间", request.Space, "对象ID", request.Object.ID)
	}()
	switch request.Space {
	case PersonalNew:
		return c.personalDownloadURL(ctx, request)
	case Personal:
		return c.personalLegacyDownloadURL(ctx, request)
	case Family:
		return c.familyDownloadURL(ctx, request)
	case Group:
		return c.groupDownloadURL(ctx, request)
	default:
		return "", fmt.Errorf("%w: download URL for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) Link(ctx context.Context, request LinkRequest) (string, error) {
	return c.DownloadURL(ctx, request)
}

func (c *Client) VideoPreview(ctx context.Context, request LinkRequest) (result json.RawMessage, returnErr error) {
	c.info("开始获取视频预览", "对象ID", request.Object.ID)
	defer func() {
		if returnErr != nil {
			c.error("获取视频预览失败", append([]any{"对象ID", request.Object.ID}, safeErrorFields(returnErr)...)...)
			return
		}
		c.info("获取视频预览成功", "对象ID", request.Object.ID)
	}()
	if request.Space != PersonalNew {
		return nil, fmt.Errorf("%w: video preview for space %q", ErrUnsupported, request.Space)
	}
	var response videoPreviewResponse
	_, err := c.doSignedJSON(ctx, "get personal video preview", c.personalEndpoint("/videoPreview/getPreviewInfo"), "1", true,
		videoPreviewRequest{Category: "video", FileID: request.Object.ID}, &response)
	if err != nil {
		return nil, err
	}
	return response.Data, nil
}

func (c *Client) CreateFolder(ctx context.Context, request MutationRequest) (returnErr error) {
	c.info("调度变更请求", "操作", "创建文件夹", "空间", request.Space, "目标ID", request.Target.ID)
	defer c.logMutationResult("创建文件夹", request.Space, &returnErr)
	switch request.Space {
	case PersonalNew:
		body := personalCreateRequest{ParentFileID: request.Target.ID, Name: request.Name, Description: "", Type: "folder", FileRenameMode: "force_rename"}
		_, err := c.doSignedJSON(ctx, "create personal folder", c.personalEndpoint("/file/create"), "1", true, body, nil)
		return err
	case Personal:
		return c.createPersonalLegacyFolder(ctx, request)
	case Family:
		return c.createFamilyFolder(ctx, request)
	case Group:
		return c.createGroupFolder(ctx, request)
	default:
		return fmt.Errorf("%w: create folder for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) Move(ctx context.Context, request MutationRequest) (returnErr error) {
	c.info("调度变更请求", "操作", "移动", "空间", request.Space, "源ID", request.Source.ID, "目标ID", request.Target.ID)
	defer c.logMutationResult("移动", request.Space, &returnErr)
	switch request.Space {
	case PersonalNew:
		_, err := c.doSignedJSON(ctx, "move personal object", c.personalEndpoint("/file/batchMove"), "1", true,
			fileIDsRequest{FileIDs: []string{request.Source.ID}, ToParentFileID: request.Target.ID}, nil)
		return err
	case Personal:
		return c.movePersonalLegacy(ctx, request)
	case Family:
		return c.moveFamily(ctx, request)
	case Group:
		return c.moveGroup(ctx, request)
	default:
		return fmt.Errorf("%w: move for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) Rename(ctx context.Context, request MutationRequest) (returnErr error) {
	c.info("调度变更请求", "操作", "重命名", "空间", request.Space, "源ID", request.Source.ID)
	defer c.logMutationResult("重命名", request.Space, &returnErr)
	switch request.Space {
	case PersonalNew:
		_, err := c.doSignedJSON(ctx, "rename personal object", c.personalEndpoint("/file/update"), "1", true,
			personalUpdateRequest{FileID: request.Source.ID, Name: request.Name, Description: ""}, nil)
		return err
	case Personal:
		return c.renamePersonalLegacy(ctx, request)
	case Family:
		return c.renameFamily(ctx, request)
	case Group:
		return c.renameGroup(ctx, request)
	default:
		return fmt.Errorf("%w: rename for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) Copy(ctx context.Context, request MutationRequest) (returnErr error) {
	c.info("调度变更请求", "操作", "复制", "空间", request.Space, "源ID", request.Source.ID, "目标ID", request.Target.ID)
	defer c.logMutationResult("复制", request.Space, &returnErr)
	switch request.Space {
	case PersonalNew:
		_, err := c.doSignedJSON(ctx, "copy personal object", c.personalEndpoint("/file/batchCopy"), "1", true,
			fileIDsRequest{FileIDs: []string{request.Source.ID}, ToParentFileID: request.Target.ID}, nil)
		return err
	case Personal:
		return c.copyPersonalLegacy(ctx, request)
	case Family:
		return c.copyFamily(ctx, request)
	case Group:
		return c.copyGroup(ctx, request)
	default:
		return fmt.Errorf("%w: copy for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) Trash(ctx context.Context, request MutationRequest) (returnErr error) {
	c.info("调度变更请求", "操作", "移入回收站", "空间", request.Space, "源ID", request.Source.ID)
	defer c.logMutationResult("移入回收站", request.Space, &returnErr)
	switch request.Space {
	case PersonalNew:
		_, err := c.doSignedJSON(ctx, "trash personal object", c.personalEndpoint("/recyclebin/batchTrash"), "1", true,
			fileIDsRequest{FileIDs: []string{request.Source.ID}}, nil)
		return err
	case Personal:
		return c.trashPersonalLegacy(ctx, request)
	case Family:
		return c.trashFamily(ctx, request)
	case Group:
		return c.trashGroup(ctx, request)
	default:
		return fmt.Errorf("%w: trash for space %q", ErrUnsupported, request.Space)
	}
}

func (c *Client) logMutationResult(operation string, space Space, err *error) {
	if *err != nil {
		c.error("变更请求失败", append([]any{"操作", operation, "空间", space}, safeErrorFields(*err)...)...)
		return
	}
	c.info("变更请求完成", "操作", operation, "空间", space)
}

func (c *Client) Remove(ctx context.Context, request MutationRequest) error {
	return c.Trash(ctx, request)
}

func (c *Client) listPersonal(ctx context.Context, request ListRequest) (ListResult, error) {
	pageSize := normalizedPageSize(request.PageSize)
	body := personalListRequest{
		ImageThumbnailStyleList: []string{"Small", "Large"}, OrderBy: "updated_at", OrderDirection: "DESC",
		PageInfo: pageInfo{PageCursor: request.PageCursor, PageSize: pageSize}, ParentFileID: request.ParentID,
	}
	var response personalListResponse
	_, err := c.doSignedJSON(ctx, "list personal files", c.personalEndpoint("/file/list"), "1", true, body, &response)
	if err != nil {
		return ListResult{}, err
	}
	items := make([]Item, 0, len(response.Data.Items))
	for _, file := range response.Data.Items {
		thumbnail := ""
		if request.LargeThumb {
			for _, candidate := range file.ThumbnailURLs {
				if strings.Contains(candidate.Style, "Large") {
					thumbnail = candidate.URL
					break
				}
			}
		}
		if thumbnail == "" && len(file.ThumbnailURLs) > 0 {
			thumbnail = file.ThumbnailURLs[len(file.ThumbnailURLs)-1].URL
		}
		created, err := parsePersonalTime(file.CreatedAt)
		if err != nil {
			return ListResult{}, fmt.Errorf("yun139: list personal files: parse created time: %w", err)
		}
		updated, err := parsePersonalTime(file.UpdatedAt)
		if err != nil {
			return ListResult{}, fmt.Errorf("yun139: list personal files: parse updated time: %w", err)
		}
		items = append(items, Item{ID: file.FileID, Name: file.Name, Size: file.Size, IsDir: file.Type == "folder", CreatedAt: created, UpdatedAt: updated, ThumbnailURL: thumbnail})
	}
	return ListResult{Items: items, NextPageCursor: response.Data.NextPageCursor, Complete: response.Data.NextPageCursor == ""}, nil
}

func (c *Client) personalDownloadURL(ctx context.Context, request LinkRequest) (string, error) {
	var response personalLinkResponse
	_, err := c.doSignedJSON(ctx, "get personal download URL", c.personalEndpoint("/file/getDownloadUrl"), "1", true,
		personalLinkRequest{FileID: request.Object.ID}, &response)
	if err != nil {
		return "", err
	}
	if response.Data.CDNSwitch && response.Data.CDNURL != "" {
		return response.Data.CDNURL, nil
	}
	if response.Data.URL == "" {
		return "", &APIError{Operation: "get personal download URL", Message: "response did not contain a download URL"}
	}
	return response.Data.URL, nil
}

func (c *Client) personalEndpoint(pathname string) string {
	host := c.Hosts().Personal
	if host == "" {
		host = defaultCloudHost
	}
	return strings.TrimRight(host, "/") + pathname
}

func (c *Client) legacyEndpoint(space Space, pathname string) string {
	return strings.TrimRight(c.endpoints.Legacy, "/") + pathname
}

func normalizedPageSize(size int) int {
	if size <= 0 {
		return 100
	}
	return size
}

func parsePersonalTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.Parse("2006-01-02T15:04:05.999-07:00", value)
}

func parseLegacyTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation("20060102150405", value, time.FixedZone("CST", 8*60*60))
}

func objectPath(object ObjectRef, family bool) string {
	if object.Path == "" {
		if family {
			return "root:/" + object.ID
		}
		return object.ID
	}
	return path.Join(object.Path, object.ID)
}

func rootedObjectPath(object ObjectRef) string {
	return path.Join("root:/", object.Path, object.ID)
}

func stripRootPrefix(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "root:/")
	return strings.TrimPrefix(value, "root:")
}

func escapeEndpoint(host, pathname string) string {
	return strings.TrimRight(host, "/") + "/" + strings.TrimLeft(pathname, "/")
}
