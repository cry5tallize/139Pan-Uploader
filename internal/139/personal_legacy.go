package yun139

import (
	"context"
	"encoding/json"
	"fmt"
)

type legacyListRequest struct {
	CatalogID         string      `json:"catalogID"`
	SortDirection     int         `json:"sortDirection"`
	StartNumber       int         `json:"startNumber"`
	EndNumber         int         `json:"endNumber"`
	FilterType        int         `json:"filterType"`
	CatalogSortType   int         `json:"catalogSortType"`
	ContentSortType   int         `json:"contentSortType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type legacyCatalog struct {
	CatalogID   string `json:"catalogID"`
	CatalogName string `json:"catalogName"`
	CreateTime  string `json:"createTime"`
	UpdateTime  string `json:"updateTime"`
	Path        string `json:"path"`
}

type legacyContent struct {
	ContentID    string `json:"contentID"`
	ContentName  string `json:"contentName"`
	ContentSize  int64  `json:"contentSize"`
	CreateTime   string `json:"createTime"`
	UpdateTime   string `json:"updateTime"`
	ThumbnailURL string `json:"thumbnailURL"`
	Digest       string `json:"digest"`
}

type legacyListResponse struct {
	baseResponse
	Data struct {
		GetDiskResult struct {
			ParentCatalogID string          `json:"parentCatalogID"`
			NodeCount       int             `json:"nodeCount"`
			CatalogList     []legacyCatalog `json:"catalogList"`
			ContentList     []legacyContent `json:"contentList"`
		} `json:"getDiskResult"`
	} `json:"data"`
}

type createCatalogExtRequest struct {
	CreateCatalogExtReq struct {
		ParentCatalogID   string      `json:"parentCatalogID"`
		NewCatalogName    string      `json:"newCatalogName"`
		CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	} `json:"createCatalogExtReq"`
}

type legacyTaskInfo struct {
	ContentInfoList []string `json:"contentInfoList"`
	CatalogInfoList []string `json:"catalogInfoList"`
	NewCatalogID    string   `json:"newCatalogID"`
}

type legacyBatchTaskRequest struct {
	CreateBatchOprTaskReq struct {
		TaskType          int              `json:"taskType"`
		ActionType        legacyActionType `json:"actionType"`
		TaskInfo          legacyTaskInfo   `json:"taskInfo"`
		CommonAccountInfo accountInfo      `json:"commonAccountInfo"`
	} `json:"createBatchOprTaskReq"`
}

type legacyActionType struct {
	value  int
	quoted bool
}

func (a legacyActionType) MarshalJSON() ([]byte, error) {
	if a.quoted {
		return json.Marshal(fmt.Sprint(a.value))
	}
	return json.Marshal(a.value)
}

type legacyCatalogRenameRequest struct {
	CatalogID         string      `json:"catalogID"`
	CatalogName       string      `json:"catalogName"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type legacyContentRenameRequest struct {
	ContentID         string      `json:"contentID"`
	ContentName       string      `json:"contentName"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type legacyDownloadRequest struct {
	AppName           string      `json:"appName"`
	ContentID         string      `json:"contentID"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type legacyDownloadResponse struct {
	baseResponse
	Data struct {
		DownloadURL string `json:"downloadURL"`
	} `json:"data"`
}

func (c *Client) listPersonalLegacy(ctx context.Context, request ListRequest) (ListResult, error) {
	pageSize := normalizedPageSize(request.PageSize)
	start := request.StartNumber
	if start <= 0 {
		start = 1
	}
	body := legacyListRequest{
		CatalogID: request.ParentID, SortDirection: 1, StartNumber: start, EndNumber: start + pageSize - 1,
		FilterType: 0, CatalogSortType: 0, ContentSortType: 0,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1},
	}
	var response legacyListResponse
	_, err := c.doSignedJSON(ctx, "list legacy personal files", c.legacyEndpoint(Personal, "/orchestration/personalCloud/catalog/v1.0/getDisk"), "1", false, body, &response)
	if err != nil {
		return ListResult{}, err
	}
	items, err := legacyItems(response.Data.GetDiskResult.CatalogList, response.Data.GetDiskResult.ContentList, response.Data.GetDiskResult.ParentCatalogID, false)
	if err != nil {
		return ListResult{}, fmt.Errorf("yun139: list legacy personal files: %w", err)
	}
	next := start + pageSize
	return ListResult{Items: items, NextStart: next, Complete: next > response.Data.GetDiskResult.NodeCount}, nil
}

func (c *Client) createPersonalLegacyFolder(ctx context.Context, request MutationRequest) error {
	var body createCatalogExtRequest
	body.CreateCatalogExtReq.ParentCatalogID = request.Target.ID
	body.CreateCatalogExtReq.NewCatalogName = request.Name
	body.CreateCatalogExtReq.CommonAccountInfo = accountInfo{Account: c.account(), AccountType: 1}
	_, err := c.doSignedJSON(ctx, "create legacy personal folder", c.legacyEndpoint(Personal, "/orchestration/personalCloud/catalog/v1.0/createCatalogExt"), "1", false, body, nil)
	return err
}

func (c *Client) movePersonalLegacy(ctx context.Context, request MutationRequest) error {
	return c.personalLegacyBatch(ctx, "move legacy personal object", request, legacyActionType{value: 304, quoted: true}, request.Target.ID)
}

func (c *Client) copyPersonalLegacy(ctx context.Context, request MutationRequest) error {
	return c.personalLegacyBatch(ctx, "copy legacy personal object", request, legacyActionType{value: 309}, request.Target.ID)
}

func (c *Client) trashPersonalLegacy(ctx context.Context, request MutationRequest) error {
	return c.personalLegacyBatch(ctx, "trash legacy personal object", request, legacyActionType{value: 201}, "")
}

func (c *Client) personalLegacyBatch(ctx context.Context, operation string, request MutationRequest, actionType legacyActionType, targetID string) error {
	var body legacyBatchTaskRequest
	body.CreateBatchOprTaskReq.TaskType = 3
	if actionType.value == 201 {
		body.CreateBatchOprTaskReq.TaskType = 2
	}
	body.CreateBatchOprTaskReq.ActionType = actionType
	body.CreateBatchOprTaskReq.TaskInfo.NewCatalogID = targetID
	if request.Source.IsDir {
		body.CreateBatchOprTaskReq.TaskInfo.CatalogInfoList = []string{request.Source.ID}
	} else {
		body.CreateBatchOprTaskReq.TaskInfo.ContentInfoList = []string{request.Source.ID}
	}
	body.CreateBatchOprTaskReq.CommonAccountInfo = accountInfo{Account: c.account(), AccountType: 1}
	_, err := c.doSignedJSON(ctx, operation, c.legacyEndpoint(Personal, "/orchestration/personalCloud/batchOprTask/v1.0/createBatchOprTask"), "1", false, body, nil)
	return err
}

func (c *Client) renamePersonalLegacy(ctx context.Context, request MutationRequest) error {
	account := accountInfo{Account: c.account(), AccountType: 1}
	if request.Source.IsDir {
		body := legacyCatalogRenameRequest{CatalogID: request.Source.ID, CatalogName: request.Name, CommonAccountInfo: account}
		_, err := c.doSignedJSON(ctx, "rename legacy personal folder", c.legacyEndpoint(Personal, "/orchestration/personalCloud/catalog/v1.0/updateCatalogInfo"), "1", false, body, nil)
		return err
	}
	body := legacyContentRenameRequest{ContentID: request.Source.ID, ContentName: request.Name, CommonAccountInfo: account}
	_, err := c.doSignedJSON(ctx, "rename legacy personal file", c.legacyEndpoint(Personal, "/orchestration/personalCloud/content/v1.0/updateContentInfo"), "1", false, body, nil)
	return err
}

func (c *Client) personalLegacyDownloadURL(ctx context.Context, request LinkRequest) (string, error) {
	body := legacyDownloadRequest{AppName: "", ContentID: request.Object.ID, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}}
	var response legacyDownloadResponse
	_, err := c.doSignedJSON(ctx, "get legacy personal download URL", c.legacyEndpoint(Personal, "/orchestration/personalCloud/uploadAndDownload/v1.0/downloadRequest"), "1", false, body, &response)
	if err != nil {
		return "", err
	}
	if response.Data.DownloadURL == "" {
		return "", &APIError{Operation: "get legacy personal download URL", Message: "response did not contain a download URL"}
	}
	return response.Data.DownloadURL, nil
}

func legacyItems(catalogs []legacyCatalog, contents []legacyContent, parentPath string, catalogOwnPath bool) ([]Item, error) {
	items := make([]Item, 0, len(catalogs)+len(contents))
	for _, catalog := range catalogs {
		created, err := parseLegacyTime(catalog.CreateTime)
		if err != nil {
			return nil, fmt.Errorf("parse catalog created time: %w", err)
		}
		updated, err := parseLegacyTime(catalog.UpdateTime)
		if err != nil {
			return nil, fmt.Errorf("parse catalog updated time: %w", err)
		}
		itemPath := parentPath
		if catalogOwnPath {
			itemPath = catalog.Path
		}
		items = append(items, Item{ID: catalog.CatalogID, Name: catalog.CatalogName, IsDir: true, CreatedAt: created, UpdatedAt: updated, Path: itemPath})
	}
	for _, content := range contents {
		created, err := parseLegacyTime(content.CreateTime)
		if err != nil {
			return nil, fmt.Errorf("parse content created time: %w", err)
		}
		updated, err := parseLegacyTime(content.UpdateTime)
		if err != nil {
			return nil, fmt.Errorf("parse content updated time: %w", err)
		}
		items = append(items, Item{ID: content.ContentID, Name: content.ContentName, Size: content.ContentSize, CreatedAt: created, UpdatedAt: updated, Path: parentPath, ThumbnailURL: content.ThumbnailURL, Digest: content.Digest})
	}
	return items, nil
}
