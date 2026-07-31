package yun139

import (
	"context"
	"fmt"
	"path"
)

type groupListRequest struct {
	CatalogID         string      `json:"catalogID"`
	CatalogType       int         `json:"catalogType"`
	CloudID           string      `json:"cloudID"`
	CloudType         int         `json:"cloudType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	ContentSortType   int         `json:"contentSortType"`
	EndNumber         int         `json:"endNumber"`
	GroupID           string      `json:"groupID"`
	Path              string      `json:"path"`
	SortDirection     int         `json:"sortDirection"`
	StartNumber       int         `json:"startNumber"`
}

type groupListResponse struct {
	baseResponse
	Data struct {
		GetGroupContentResult struct {
			ParentCatalogID string          `json:"parentCatalogID"`
			CatalogList     []legacyCatalog `json:"catalogList"`
			ContentList     []legacyContent `json:"contentList"`
			NodeCount       int             `json:"nodeCount"`
		} `json:"getGroupContentResult"`
	} `json:"data"`
}

type groupCreateFolderRequest struct {
	CatalogName       string      `json:"catalogName"`
	CatalogType       int         `json:"catalogType"`
	CloudID           string      `json:"cloudID"`
	CloudType         int         `json:"cloudType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	GroupID           string      `json:"groupID"`
	ParentFileID      string      `json:"parentFileId"`
	Path              string      `json:"path"`
}

type groupDownloadRequest struct {
	CatalogType       int         `json:"catalogType"`
	CloudID           string      `json:"cloudID"`
	CloudType         int         `json:"cloudType"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
	ContentID         string      `json:"contentID"`
	GroupID           string      `json:"groupID"`
	Path              string      `json:"path"`
}

type groupTaskRequest struct {
	TaskType          int         `json:"taskType"`
	SrcType           int         `json:"srcType,omitempty"`
	SrcGroupID        string      `json:"srcGroupID"`
	DestType          int         `json:"destType,omitempty"`
	DestGroupID       string      `json:"destGroupID,omitempty"`
	DestPath          string      `json:"destPath,omitempty"`
	ContentList       []string    `json:"contentList"`
	CatalogList       []string    `json:"catalogList"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type groupFolderRenameRequest struct {
	GroupID           string      `json:"groupID"`
	ModifyCatalogID   string      `json:"modifyCatalogID"`
	ModifyCatalogName string      `json:"modifyCatalogName"`
	Path              string      `json:"path"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

type groupFileRenameRequest struct {
	GroupID           string      `json:"groupID"`
	ContentID         string      `json:"contentID"`
	ContentName       string      `json:"contentName"`
	Path              string      `json:"path"`
	CommonAccountInfo accountInfo `json:"commonAccountInfo"`
}

func (c *Client) listGroup(ctx context.Context, request ListRequest) (ListResult, error) {
	pageSize := normalizedPageSize(request.PageSize)
	start := request.StartNumber
	if start <= 0 {
		start = 1
	}
	body := groupListRequest{
		CatalogID: path.Base(request.ParentID), CatalogType: 3, CloudID: request.CloudID, CloudType: 1,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, ContentSortType: 0,
		EndNumber: start + pageSize - 1, GroupID: request.CloudID, Path: path.Join(request.ParentPath, request.ParentID),
		SortDirection: 1, StartNumber: start,
	}
	var response groupListResponse
	_, err := c.doSignedJSON(ctx, "list group files", c.legacyEndpoint(Group, "/orchestration/group-rebuild/content/v1.0/queryGroupContentList"), "1", false, body, &response)
	if err != nil {
		return ListResult{}, err
	}
	result := response.Data.GetGroupContentResult
	items, err := legacyItems(result.CatalogList, result.ContentList, result.ParentCatalogID, true)
	if err != nil {
		return ListResult{}, fmt.Errorf("yun139: list group files: %w", err)
	}
	next := start + pageSize
	return ListResult{Items: items, Path: result.ParentCatalogID, NextStart: next, Complete: next > result.NodeCount}, nil
}

func (c *Client) createGroupFolder(ctx context.Context, request MutationRequest) error {
	body := groupCreateFolderRequest{
		CatalogName: request.Name, CatalogType: 3, CloudID: request.CloudID, CloudType: 1,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, GroupID: request.CloudID,
		ParentFileID: request.Target.ID, Path: objectPath(request.Target, false),
	}
	_, err := c.doSignedJSON(ctx, "create group folder", c.legacyEndpoint(Group, "/orchestration/group-rebuild/catalog/v1.0/createGroupCatalog"), "1", false, body, nil)
	return err
}

func (c *Client) groupDownloadURL(ctx context.Context, request LinkRequest) (string, error) {
	body := groupDownloadRequest{
		CatalogType: 3, CloudID: request.CloudID, CloudType: 1,
		CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}, ContentID: request.Object.ID,
		GroupID: request.CloudID, Path: request.Object.Path,
	}
	var response familyDownloadResponse
	_, err := c.doSignedJSON(ctx, "get group download URL", c.legacyEndpoint(Group, "/orchestration/group-rebuild/groupManage/v1.0/getGroupFileDownLoadURL"), "1", false, body, &response)
	if err != nil {
		return "", err
	}
	if response.Data.DownloadURL == "" {
		return "", &APIError{Operation: "get group download URL", Message: "response did not contain a download URL"}
	}
	return response.Data.DownloadURL, nil
}

func (c *Client) moveGroup(ctx context.Context, request MutationRequest) error {
	body := groupTaskRequest{
		TaskType: 3, SrcType: 2, SrcGroupID: request.CloudID, DestType: 2, DestGroupID: request.CloudID,
		DestPath: request.Target.Path, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1},
	}
	if request.Source.IsDir {
		body.CatalogList = []string{request.Source.ID}
	} else {
		body.ContentList = []string{request.Source.ID}
	}
	_, err := c.doSignedJSON(ctx, "move group object", c.legacyEndpoint(Group, "/orchestration/group-rebuild/task/v1.0/createBatchOprTask"), "1", false, body, nil)
	return err
}

func (c *Client) renameGroup(ctx context.Context, request MutationRequest) error {
	account := accountInfo{Account: c.account(), AccountType: 1}
	if request.Source.IsDir {
		body := groupFolderRenameRequest{GroupID: request.CloudID, ModifyCatalogID: request.Source.ID, ModifyCatalogName: request.Name, Path: request.Source.Path, CommonAccountInfo: account}
		_, err := c.doSignedJSON(ctx, "rename group folder", c.legacyEndpoint(Group, "/orchestration/group-rebuild/catalog/v1.0/modifyGroupCatalog"), "1", false, body, nil)
		return err
	}
	body := groupFileRenameRequest{GroupID: request.CloudID, ContentID: request.Source.ID, ContentName: request.Name, Path: request.Source.Path, CommonAccountInfo: account}
	_, err := c.doSignedJSON(ctx, "rename group file", c.legacyEndpoint(Group, "/orchestration/group-rebuild/content/v1.0/modifyGroupContent"), "1", false, body, nil)
	return err
}

func (c *Client) copyGroup(ctx context.Context, request MutationRequest) error {
	body := albumCopyRequest{
		CommonAccountInfo: albumAccountInfo{AccountType: "1", AccountUserID: c.Credentials().UserDomainID},
		DestCatalogID:     rootedObjectPath(request.Target), DestCloudID: request.CloudID, SourceCloudID: request.CloudID,
	}
	if request.Source.IsDir {
		body.SourceCatalogIDs = []string{rootedObjectPath(request.Source)}
	} else {
		body.SourceContentIDs = []string{rootedObjectPath(request.Source)}
	}
	return c.doAlbumJSON(ctx, "copy group object", "/copyContentCatalog", body, nil)
}

func (c *Client) trashGroup(ctx context.Context, request MutationRequest) error {
	body := groupTaskRequest{TaskType: 2, SrcGroupID: request.CloudID, CommonAccountInfo: accountInfo{Account: c.account(), AccountType: 1}}
	if request.Source.IsDir {
		body.CatalogList = []string{request.Source.Path}
	} else {
		body.ContentList = []string{path.Join(request.Source.Path, request.Source.ID)}
	}
	_, err := c.doSignedJSON(ctx, "trash group object", c.legacyEndpoint(Group, "/orchestration/group-rebuild/task/v1.0/createBatchOprTask"), "1", false, body, nil)
	return err
}
