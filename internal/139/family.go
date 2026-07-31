package yun139

import (
	"context"
	"fmt"
	"strings"
)

type familyListRequest struct {
	CatalogID         string      `json:"catalogID"`
	CatalogType       int         `json:"catalogType"`
	CloudID           string      `json:"cloudID"`
	CloudType         int         `json:"cloudType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	ContentSortType   int         `json:"contentSortType"`
	PageInfo          pageInfo    `json:"pageInfo"`
	SortDirection     int         `json:"sortDirection"`
}

type familyCatalog struct {
	CatalogID      string `json:"catalogID"`
	CatalogName    string `json:"catalogName"`
	CreateTime     string `json:"createTime"`
	LastUpdateTime string `json:"lastUpdateTime"`
	Path           string `json:"path"`
}

type familyContent struct {
	ContentID      string `json:"contentID"`
	ContentName    string `json:"contentName"`
	ContentSize    int64  `json:"contentSize"`
	CreateTime     string `json:"createTime"`
	LastUpdateTime string `json:"lastUpdateTime"`
	ThumbnailURL   string `json:"thumbnailURL"`
	Digest         string `json:"digest"`
}

type familyListResponse struct {
	baseResponse
	Data struct {
		Path             string          `json:"path"`
		CloudContentList []familyContent `json:"cloudContentList"`
		CloudCatalogList []familyCatalog `json:"cloudCatalogList"`
		TotalCount       int             `json:"totalCount"`
	} `json:"data"`
}

type familyBaseRequest struct {
	CatalogType       int         `json:"catalogType"`
	CloudID           string      `json:"cloudID"`
	CloudType         int         `json:"cloudType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type familyCreateFolderRequest struct {
	familyBaseRequest
	DocLibName string `json:"docLibName"`
	Path       string `json:"path"`
}

type familyDownloadRequest struct {
	familyBaseRequest
	ContentID string `json:"contentID"`
	Path      string `json:"path"`
}

type familyDownloadResponse struct {
	baseResponse
	Data struct {
		DownloadURL string `json:"downloadURL"`
	} `json:"data"`
}

type familyBatchRequest struct {
	CatalogList       []string    `json:"catalogList"`
	ContentList       []string    `json:"contentList"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	SourceCloudID     string      `json:"sourceCloudID"`
	SourceCatalogType int         `json:"sourceCatalogType"`
	TaskType          int         `json:"taskType"`
	Path              string      `json:"path"`
}

type familyMoveAccountInfo struct {
	AccountName string `json:"accountName"`
	AccountType string `json:"accountType"`
}

type familyMoveRequest struct {
	CatalogList   []string              `json:"catalogList"`
	AccountInfo   familyMoveAccountInfo `json:"accountInfo"`
	ContentList   []string              `json:"contentList"`
	DestCatalogID string                `json:"destCatalogID"`
	DestGroupID   string                `json:"destGroupID"`
	DestPath      string                `json:"destPath"`
	DestType      int                   `json:"destType"`
	SrcGroupID    string                `json:"srcGroupID"`
	SrcType       int                   `json:"srcType"`
	TaskType      int                   `json:"taskType"`
}

type operationResult struct {
	Result struct {
		ResultCode string `json:"resultCode"`
		ResultDesc string `json:"resultDesc"`
	} `json:"result"`
}

type familyFileRenameRequest struct {
	ContentID         string      `json:"contentID"`
	ContentName       string      `json:"contentName"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	Path              string      `json:"path"`
}

type albumAccountInfo struct {
	AccountType   string `json:"accountType"`
	AccountUserID string `json:"accountUserId"`
}

type albumCopyRequest struct {
	CommonAccountInfo albumAccountInfo `json:"commonAccountInfo"`
	DestCatalogID     string           `json:"destCatalogID"`
	DestCloudID       string           `json:"destCloudID"`
	SourceCatalogIDs  []string         `json:"sourceCatalogIDs"`
	SourceCloudID     string           `json:"sourceCloudID"`
	SourceContentIDs  []string         `json:"sourceContentIDs"`
}

type familyFolderRenameRequest struct {
	CatalogType       int    `json:"catalogType"`
	CloudID           string `json:"cloudID"`
	CommonAccountInfo struct {
		Account     string `json:"account"`
		AccountType string `json:"accountType"`
	} `json:"commonAccountInfo"`
	DocLibName   string `json:"docLibName"`
	DocLibraryID string `json:"docLibraryID"`
	Path         string `json:"path"`
}

func (c *Client) listFamily(ctx context.Context, request ListRequest) (ListResult, error) {
	pageNum := request.PageNumber
	if pageNum <= 0 {
		pageNum = 1
	}
	catalogID := request.ParentID
	if catalogID == request.ProviderRoot {
		catalogID = ""
	}
	body := familyListRequest{
		CatalogID: catalogID, CatalogType: 3, CloudID: request.CloudID, CloudType: 1,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, ContentSortType: 0,
		PageInfo: pageInfo{PageNum: pageNum, PageSize: normalizedPageSize(request.PageSize)}, SortDirection: 1,
	}
	var response familyListResponse
	_, err := c.doSignedJSON(ctx, "list family files", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/content/v1.2/queryContentList"), "2", false, body, &response)
	if err != nil {
		return ListResult{}, err
	}
	items, err := familyItems(response.Data.CloudCatalogList, response.Data.CloudContentList, response.Data.Path)
	if err != nil {
		return ListResult{}, fmt.Errorf("yun139: list family files: %w", err)
	}
	pageSize := normalizedPageSize(request.PageSize)
	return ListResult{Items: items, Path: response.Data.Path, NextPageNumber: pageNum + 1, Complete: response.Data.TotalCount == 0 || len(items) < pageSize}, nil
}

func (c *Client) FamilyRoot(ctx context.Context, cloudID string) (string, error) {
	body := familyListRequest{
		CatalogID: "", CatalogType: 3, CloudID: cloudID, CloudType: 1,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, ContentSortType: 0,
		PageInfo: pageInfo{PageNum: 1, PageSize: 1}, SortDirection: 1,
	}
	var response familyListResponse
	_, err := c.doSignedJSON(ctx, "discover family root", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/content/v1.2/queryContentList"), "2", false, body, &response)
	if err != nil {
		return "", err
	}
	if response.Data.Path != "" {
		return stripRootPrefix(response.Data.Path), nil
	}
	for _, catalog := range response.Data.CloudCatalogList {
		if catalog.Path != "" {
			return stripRootPrefix(catalog.Path), nil
		}
	}
	return "", &APIError{Operation: "discover family root", Message: "response did not contain a root path"}
}

func (c *Client) createFamilyFolder(ctx context.Context, request MutationRequest) error {
	body := familyCreateFolderRequest{
		familyBaseRequest: familyBaseRequest{CatalogType: 3, CloudID: request.CloudID, CloudType: 1, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}},
		DocLibName:        request.Name, Path: objectPath(request.Target, true),
	}
	_, err := c.doSignedJSON(ctx, "create family folder", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/cloudCatalog/v1.0/createCloudDoc"), "2", false, body, nil)
	return err
}

func (c *Client) familyDownloadURL(ctx context.Context, request LinkRequest) (string, error) {
	body := familyDownloadRequest{
		familyBaseRequest: familyBaseRequest{CatalogType: 3, CloudID: request.CloudID, CloudType: 1, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}},
		ContentID:         request.Object.ID, Path: request.Object.Path,
	}
	var response familyDownloadResponse
	_, err := c.doSignedJSON(ctx, "get family download URL", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/content/v1.0/getFileDownLoadURL"), "2", false, body, &response)
	if err != nil {
		return "", err
	}
	if response.Data.DownloadURL == "" {
		return "", &APIError{Operation: "get family download URL", Message: "response did not contain a download URL"}
	}
	return response.Data.DownloadURL, nil
}

func (c *Client) moveFamily(ctx context.Context, request MutationRequest) error {
	body := familyMoveRequest{
		AccountInfo:   familyMoveAccountInfo{AccountName: c.account(), AccountType: "1"},
		DestCatalogID: request.Target.ID, DestGroupID: request.CloudID, DestPath: objectPath(request.Target, true),
		DestType: 0, SrcGroupID: request.CloudID, SrcType: 0, TaskType: 3,
	}
	if request.Source.IsDir {
		body.CatalogList = []string{objectPath(request.Source, true)}
	} else {
		body.ContentList = []string{objectPath(request.Source, true)}
	}
	var response operationResult
	_, err := c.doSignedJSON(ctx, "move family object", c.familyAdapterEndpoint("/isbo/openApi/createBatchOprTask"), "2", false, body, &response)
	if err != nil {
		return err
	}
	return checkOperationResult("move family object", response)
}

func (c *Client) renameFamily(ctx context.Context, request MutationRequest) error {
	if request.Source.IsDir {
		var body familyFolderRenameRequest
		body.CatalogType = 3
		body.CloudID = request.CloudID
		body.CommonAccountInfo.Account = c.account()
		body.CommonAccountInfo.AccountType = "1"
		body.DocLibName = request.Name
		body.DocLibraryID = request.Source.ID
		body.Path = objectPath(request.Source, true)
		var response operationResult
		if err := c.doAlbumJSON(ctx, "rename family folder", "/modifyCloudDocV2", body, &response); err != nil {
			return err
		}
		return checkOperationResult("rename family folder", response)
	}
	body := familyFileRenameRequest{ContentID: request.Source.ID, ContentName: request.Name, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, Path: request.Source.Path}
	_, err := c.doSignedJSON(ctx, "rename family file", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/photoContent/v1.0/modifyContentInfo"), "2", false, body, nil)
	return err
}

func (c *Client) copyFamily(ctx context.Context, request MutationRequest) error {
	body := albumCopyRequest{
		CommonAccountInfo: albumAccountInfo{AccountType: "1", AccountUserID: c.Credentials().UserDomainID},
		DestCatalogID:     request.Target.ID, DestCloudID: request.CloudID, SourceCloudID: request.CloudID,
	}
	if request.Source.IsDir {
		body.SourceCatalogIDs = []string{request.Source.ID}
	} else {
		body.SourceContentIDs = []string{request.Source.ID}
	}
	return c.doAlbumJSON(ctx, "copy family object", "/copyContentCatalog", body, nil)
}

func (c *Client) trashFamily(ctx context.Context, request MutationRequest) error {
	body := familyBatchRequest{
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, SourceCloudID: request.CloudID,
		SourceCatalogType: 1002, TaskType: 2, Path: request.Source.Path,
	}
	if request.Source.IsDir {
		body.CatalogList = []string{request.Source.ID}
	} else {
		body.ContentList = []string{request.Source.ID}
	}
	_, err := c.doSignedJSON(ctx, "trash family object", c.legacyEndpoint(Family, "/orchestration/familyCloud-rebuild/batchOprTask/v1.0/createBatchOprTask"), "2", false, body, nil)
	return err
}

func familyItems(catalogs []familyCatalog, contents []familyContent, parentPath string) ([]Item, error) {
	legacyCatalogs := make([]legacyCatalog, 0, len(catalogs))
	for _, item := range catalogs {
		legacyCatalogs = append(legacyCatalogs, legacyCatalog{CatalogID: item.CatalogID, CatalogName: item.CatalogName, CreateTime: item.CreateTime, UpdateTime: item.LastUpdateTime})
	}
	legacyContents := make([]legacyContent, 0, len(contents))
	for _, item := range contents {
		legacyContents = append(legacyContents, legacyContent{ContentID: item.ContentID, ContentName: item.ContentName, ContentSize: item.ContentSize, CreateTime: item.CreateTime, UpdateTime: item.LastUpdateTime, ThumbnailURL: item.ThumbnailURL, Digest: item.Digest})
	}
	return legacyItems(legacyCatalogs, legacyContents, parentPath, false)
}

func checkOperationResult(operation string, response operationResult) error {
	if response.Result.ResultCode != "0" {
		if response.Result.ResultDesc == "" {
			response.Result.ResultDesc = "response is missing a successful result code"
		}
		return &APIError{Operation: operation, Code: response.Result.ResultCode, Message: response.Result.ResultDesc}
	}
	return nil
}

func (c *Client) familyAdapterEndpoint(pathname string) string {
	return escapeEndpoint(c.endpoints.Adapter, pathname)
}

func (c *Client) doAlbumJSON(ctx context.Context, operation, pathname string, body, result any) error {
	if strings.TrimSpace(c.authorization()) == "" {
		return fmt.Errorf("%w: authorization is required for %s", ErrInvalidCredentials, operation)
	}
	host := c.Hosts().Family
	if host == "" {
		host = defaultCloudHost
	}
	endpoint := escapeEndpoint(host, "/andAlbum/openApi/"+strings.TrimLeft(pathname, "/"))
	headers := map[string]string{
		"Authorization":       "Basic " + c.authorization(),
		"X-SvcType":           "2",
		"Hcy-Cool-Flag":       "1",
		"Api-Version":         "v2",
		"X-Huawei-ChannelSrc": "10246600",
		"X-MM-Source":         "0",
		"X-DeviceInfo":        "1|127.0.0.1|1|12.3.2|Xiaomi|23116PN5BC||02-00-00-00-00-00|android 15|1440x3200|android|zh||||032|0|",
		"Content-Type":        "application/json; charset=utf-8",
	}
	_, err := c.doEncryptedJSON(ctx, operation, endpoint, body, headers, loginKeyHex, result)
	return err
}
