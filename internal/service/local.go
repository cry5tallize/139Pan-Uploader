package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"139Pan-Manager/internal/model"
)

type LocalService struct {
	config *ConfigService
}

func NewLocalService(config *ConfigService) *LocalService {
	return &LocalService{config: config}
}

func (s *LocalService) Roots() ([]model.LocalRootStatus, error) {
	config, err := s.config.Snapshot()
	if err != nil {
		return nil, err
	}
	result := make([]model.LocalRootStatus, 0, len(config.LocalRoots))
	for _, root := range config.LocalRoots {
		status := model.LocalRootStatus{LocalRoot: root, Available: true}
		handle, err := os.OpenRoot(root.Path)
		if err != nil {
			status.Available = false
			status.Error = "目录不可访问"
		} else {
			_ = handle.Close()
		}
		result = append(result, status)
	}
	return result, nil
}

func (s *LocalService) Volumes() []model.DirectoryEntry {
	if runtime.GOOS != "windows" {
		return []model.DirectoryEntry{{Name: "/", Path: "/", Readable: true, Writable: canWriteDirectory("/")}}
	}
	volumes := make([]model.DirectoryEntry, 0)
	for letter := 'A'; letter <= 'Z'; letter++ {
		volume := fmt.Sprintf("%c:\\", letter)
		info, err := os.Stat(volume)
		if err != nil || !info.IsDir() {
			continue
		}
		volumes = append(volumes, model.DirectoryEntry{Name: volume, Path: volume, Readable: true, Writable: canWriteDirectory(volume)})
	}
	return volumes
}

func (s *LocalService) Directories(directory string) ([]model.DirectoryEntry, error) {
	absPath, err := filepath.Abs(strings.TrimSpace(directory))
	if err != nil {
		return nil, WrapError(CodeInvalid, "目录路径无效", err)
	}
	absPath = filepath.Clean(absPath)
	if runtime.GOOS == "windows" && strings.HasPrefix(absPath, `\\`) {
		return nil, NewError(CodeForbidden, "不支持网络共享目录")
	}
	entries, err := os.ReadDir(absPath)
	if err != nil {
		return nil, WrapError(CodeForbidden, "目录不可读取", err)
	}
	result := make([]model.DirectoryEntry, 0)
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		child := filepath.Join(absPath, entry.Name())
		result = append(result, model.DirectoryEntry{Name: entry.Name(), Path: child, Readable: canReadDirectory(child), Writable: canWriteDirectory(child)})
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name) })
	return result, nil
}

func (s *LocalService) List(rootID, apiPath string, offset, limit int, sortBy, direction string) (model.LocalList, error) {
	rootConfig, root, relative, err := s.openRoot(rootID, apiPath, false)
	if err != nil {
		return model.LocalList{}, err
	}
	defer root.Close()
	directory, err := root.Open(relative)
	if err != nil {
		return model.LocalList{}, mapLocalError("目录不存在或不可读取", err)
	}
	defer directory.Close()
	info, err := directory.Stat()
	if err != nil || !info.IsDir() {
		return model.LocalList{}, NewError(CodeInvalid, "目标不是目录")
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return model.LocalList{}, WrapError(CodeForbidden, "读取目录失败", err)
	}
	items := make([]model.LocalEntry, 0, len(entries))
	for _, entry := range entries {
		entryInfo, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, model.LocalEntry{
			Name: entry.Name(), Path: apiJoin(apiPath, entry.Name()), IsDir: entry.IsDir(),
			Size: entryInfo.Size(), ModifiedAt: entryInfo.ModTime(), Writable: rootConfig.Writable(),
		})
	}
	sortLocalEntries(items, sortBy, direction)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	total := len(items)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	next := 0
	if end < total {
		next = end
	}
	return model.LocalList{Items: items[offset:end], Total: total, NextOffset: next}, nil
}

func (s *LocalService) CreateFolder(request model.LocalCreateFolderRequest) error {
	_, root, parent, err := s.openRoot(request.Parent.RootID, request.Parent.Path, true)
	if err != nil {
		return err
	}
	defer root.Close()
	name, err := localName(request.Name)
	if err != nil {
		return err
	}
	target := joinRelative(parent, name)
	if _, err := root.Lstat(target); err == nil {
		return NewError(CodeConflict, "目标名称已经存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return mapLocalError("无法检查目标目录", err)
	}
	if err := root.Mkdir(target, 0o755); err != nil {
		return mapLocalError("创建目录失败", err)
	}
	return nil
}

func (s *LocalService) Rename(request model.LocalRenameRequest) error {
	_, root, source, err := s.openRoot(request.Source.RootID, request.Source.Path, true)
	if err != nil {
		return err
	}
	defer root.Close()
	if source == "." {
		return NewError(CodeForbidden, "不能重命名授权根目录")
	}
	name, err := localName(request.Name)
	if err != nil {
		return err
	}
	target := joinRelative(path.Dir(source), name)
	if _, err := root.Lstat(target); err == nil {
		return NewError(CodeConflict, "目标名称已经存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return mapLocalError("无法检查目标名称", err)
	}
	if err := root.Rename(source, target); err != nil {
		return mapLocalError("重命名失败", err)
	}
	return nil
}

func (s *LocalService) Copy(ctx context.Context, request model.LocalTransferRequest) error {
	return s.copyOrMove(ctx, request, false)
}

func (s *LocalService) Move(ctx context.Context, request model.LocalTransferRequest) error {
	return s.copyOrMove(ctx, request, true)
}

func (s *LocalService) Delete(request model.LocalDeleteRequest) error {
	for _, item := range request.Items {
		_, root, relative, err := s.openRoot(item.RootID, item.Path, true)
		if err != nil {
			return err
		}
		if relative == "." {
			root.Close()
			return NewError(CodeForbidden, "不能删除授权根目录")
		}
		err = root.RemoveAll(relative)
		root.Close()
		if err != nil {
			return mapLocalError("永久删除失败", err)
		}
	}
	return nil
}

func (s *LocalService) OpenUploadSource(reference model.LocalRef) (*FileSource, error) {
	return s.openFileSource(reference, "打开上传文件失败", "上传来源不是普通文件")
}

func (s *LocalService) OpenContent(reference model.LocalRef) (*FileSource, error) {
	return s.openFileSource(reference, "打开本地文件失败", "目标不是普通文件")
}

func (s *LocalService) openFileSource(reference model.LocalRef, openMessage, typeMessage string) (*FileSource, error) {
	_, root, relative, err := s.openRoot(reference.RootID, reference.Path, false)
	if err != nil {
		return nil, err
	}
	file, err := root.Open(relative)
	if err != nil {
		root.Close()
		return nil, mapLocalError(openMessage, err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		root.Close()
		return nil, NewError(CodeInvalid, typeMessage)
	}
	return &FileSource{File: file, root: root, size: info.Size(), modifiedAt: info.ModTime()}, nil
}

type FileSource struct {
	*os.File
	root       *os.Root
	size       int64
	modifiedAt time.Time
}

func (s *FileSource) Size() int64           { return s.size }
func (s *FileSource) ModifiedAt() time.Time { return s.modifiedAt }
func (s *FileSource) Close() error {
	err := s.File.Close()
	rootErr := s.root.Close()
	if err != nil {
		return err
	}
	return rootErr
}

type ScannedFile struct {
	Reference    model.LocalRef
	RelativeName string
	Size         int64
	ModifiedAt   time.Time
}

type ScannedDirectory struct {
	RelativeName string
}

func (s *LocalService) Scan(ctx context.Context, sources []model.LocalRef) ([]ScannedFile, []ScannedDirectory, error) {
	var files []ScannedFile
	var directories []ScannedDirectory
	seen := make(map[string]struct{})
	for _, source := range sources {
		_, root, relative, err := s.openRoot(source.RootID, source.Path, false)
		if err != nil {
			return nil, nil, err
		}
		info, err := root.Lstat(relative)
		if err != nil {
			root.Close()
			return nil, nil, mapLocalError("上传来源不存在", err)
		}
		walkRoot := apiFromRelative(relative)
		if walkRoot == "" {
			walkRoot = "."
		}
		base := path.Base(walkRoot)
		if relative == "." {
			base = source.RootID
		}
		if info.Mode().IsRegular() {
			key := source.RootID + ":" + relative
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				files = append(files, ScannedFile{Reference: source, RelativeName: base, Size: info.Size(), ModifiedAt: info.ModTime()})
			}
			root.Close()
			continue
		}
		if !info.IsDir() {
			root.Close()
			return nil, nil, NewError(CodeInvalid, "上传来源包含不支持的文件类型")
		}
		err = fs.WalkDir(root.FS(), walkRoot, func(current string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			entryInfo, err := entry.Info()
			if err != nil {
				return err
			}
			if entryInfo.Mode()&os.ModeSymlink != 0 {
				return NewError(CodeForbidden, "上传目录不能包含符号链接")
			}
			relativeToSource := "."
			if current != walkRoot {
				if walkRoot == "." {
					relativeToSource = current
				} else {
					relativeToSource = strings.TrimPrefix(current, walkRoot+"/")
				}
			}
			cloudName := base
			if relativeToSource != "." {
				cloudName = path.Join(base, relativeToSource)
			}
			if entry.IsDir() {
				directories = append(directories, ScannedDirectory{RelativeName: cloudName})
				return nil
			}
			if !entryInfo.Mode().IsRegular() {
				return NewError(CodeInvalid, "上传目录包含不支持的文件类型")
			}
			key := source.RootID + ":" + current
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				files = append(files, ScannedFile{Reference: model.LocalRef{RootID: source.RootID, Path: apiFromRelative(current)}, RelativeName: cloudName, Size: entryInfo.Size(), ModifiedAt: entryInfo.ModTime()})
			}
			return nil
		})
		root.Close()
		if err != nil {
			return nil, nil, mapLocalError("扫描上传目录失败", err)
		}
	}
	sort.Slice(directories, func(i, j int) bool {
		leftDepth := strings.Count(directories[i].RelativeName, "/")
		rightDepth := strings.Count(directories[j].RelativeName, "/")
		if leftDepth != rightDepth {
			return leftDepth < rightDepth
		}
		return directories[i].RelativeName < directories[j].RelativeName
	})
	return files, directories, nil
}

func (s *LocalService) copyOrMove(ctx context.Context, request model.LocalTransferRequest, move bool) error {
	sourceConfig, sourceRoot, source, err := s.openRoot(request.Source.RootID, request.Source.Path, move)
	if err != nil {
		return err
	}
	defer sourceRoot.Close()
	_, targetRoot, targetDirectory, err := s.openRoot(request.Target.RootID, request.Target.Path, true)
	if err != nil {
		return err
	}
	defer targetRoot.Close()
	if source == "." {
		return NewError(CodeForbidden, "不能移动或复制授权根目录")
	}
	info, err := sourceRoot.Lstat(source)
	if err != nil {
		return mapLocalError("源文件不存在", err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return NewError(CodeInvalid, "不支持该文件类型")
	}
	target := joinRelative(targetDirectory, path.Base(source))
	if sourceConfig.ID == request.Target.RootID && info.IsDir() && (target == source || strings.HasPrefix(target+"/", source+"/")) {
		return NewError(CodeInvalid, "目标目录不能位于源目录内部")
	}
	if _, err := targetRoot.Lstat(target); err == nil {
		return NewError(CodeConflict, "目标名称已经存在")
	} else if !errors.Is(err, os.ErrNotExist) {
		return mapLocalError("无法检查目标", err)
	}
	if move && sourceConfig.ID == request.Target.RootID {
		if err := sourceRoot.Rename(source, target); err != nil {
			return mapLocalError("移动失败", err)
		}
		return nil
	}
	temporary := joinRelative(targetDirectory, ".139pan-copy-"+newID())
	if err := copyTree(ctx, sourceRoot, source, targetRoot, temporary); err != nil {
		_ = targetRoot.RemoveAll(temporary)
		return err
	}
	if err := targetRoot.Rename(temporary, target); err != nil {
		_ = targetRoot.RemoveAll(temporary)
		return mapLocalError("提交复制结果失败", err)
	}
	if move {
		if err := sourceRoot.RemoveAll(source); err != nil {
			return mapLocalError("目标已复制，但删除源文件失败", err)
		}
	}
	return nil
}

func copyTree(ctx context.Context, sourceRoot *os.Root, source string, targetRoot *os.Root, target string) error {
	info, err := sourceRoot.Lstat(source)
	if err != nil {
		return mapLocalError("读取源文件失败", err)
	}
	if info.IsDir() {
		if err := targetRoot.Mkdir(target, info.Mode().Perm()); err != nil {
			return mapLocalError("创建目标目录失败", err)
		}
		entries, err := fs.ReadDir(sourceRoot.FS(), source)
		if err != nil {
			return mapLocalError("读取源目录失败", err)
		}
		for _, entry := range entries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if err := copyTree(ctx, sourceRoot, joinRelative(source, entry.Name()), targetRoot, joinRelative(target, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return NewError(CodeInvalid, "不支持复制符号链接或特殊文件")
	}
	input, err := sourceRoot.Open(source)
	if err != nil {
		return mapLocalError("打开源文件失败", err)
	}
	defer input.Close()
	output, err := targetRoot.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return mapLocalError("创建目标文件失败", err)
	}
	_, copyErr := io.Copy(output, &contextReader{ctx: ctx, reader: input})
	if copyErr == nil {
		copyErr = output.Sync()
	}
	closeErr := output.Close()
	if copyErr != nil {
		return mapLocalError("复制文件失败", copyErr)
	}
	if closeErr != nil {
		return mapLocalError("关闭目标文件失败", closeErr)
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
	onRead func(int)
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		count, err := r.reader.Read(buffer)
		if count > 0 && r.onRead != nil {
			r.onRead(count)
		}
		return count, err
	}
}

func (s *LocalService) openRoot(rootID, apiPath string, writable bool) (model.LocalRoot, *os.Root, string, error) {
	config, err := s.config.Snapshot()
	if err != nil {
		return model.LocalRoot{}, nil, "", err
	}
	index := rootIndex(config.LocalRoots, rootID)
	if index < 0 {
		return model.LocalRoot{}, nil, "", NewError(CodeNotFound, "本地目录不存在")
	}
	rootConfig := config.LocalRoots[index]
	if writable && !rootConfig.Writable() {
		return model.LocalRoot{}, nil, "", NewError(CodeForbidden, "本地目录为只读")
	}
	relative, err := localRelative(apiPath)
	if err != nil {
		return model.LocalRoot{}, nil, "", err
	}
	root, err := os.OpenRoot(rootConfig.Path)
	if err != nil {
		return model.LocalRoot{}, nil, "", WrapError(CodeForbidden, "本地目录不可访问", err)
	}
	return rootConfig, root, relative, nil
}

func localRelative(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "." {
		return ".", nil
	}
	if strings.Contains(value, "\\") || strings.HasPrefix(value, "/") || !fs.ValidPath(value) {
		return "", NewError(CodeInvalid, "本地相对路径无效")
	}
	localized, err := filepath.Localize(value)
	if err != nil {
		return "", NewError(CodeInvalid, "本地相对路径无效")
	}
	return localized, nil
}

func localName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "." || strings.ContainsAny(value, `/\\`) || !fs.ValidPath(value) {
		return "", NewError(CodeInvalid, "文件名称无效")
	}
	return value, nil
}

func joinRelative(parent, name string) string {
	if parent == "." {
		return name
	}
	return filepath.Join(parent, name)
}

func apiJoin(parent, name string) string {
	if parent == "" || parent == "." {
		return name
	}
	return path.Join(parent, name)
}

func apiFromRelative(relative string) string {
	if relative == "." {
		return ""
	}
	return filepath.ToSlash(relative)
}

func sortLocalEntries(items []model.LocalEntry, sortBy, direction string) {
	descending := strings.EqualFold(direction, "desc")
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		comparison := 0
		switch sortBy {
		case "size":
			if items[i].Size < items[j].Size {
				comparison = -1
			} else if items[i].Size > items[j].Size {
				comparison = 1
			}
		case "modifiedAt":
			if items[i].ModifiedAt.Before(items[j].ModifiedAt) {
				comparison = -1
			} else if items[i].ModifiedAt.After(items[j].ModifiedAt) {
				comparison = 1
			}
		default:
			comparison = strings.Compare(strings.ToLower(items[i].Name), strings.ToLower(items[j].Name))
		}
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func canReadDirectory(directory string) bool {
	file, err := os.Open(directory)
	if err != nil {
		return false
	}
	defer file.Close()
	_, err = file.Readdirnames(1)
	return err == nil || errors.Is(err, io.EOF)
}

func canWriteDirectory(directory string) bool {
	file, err := os.CreateTemp(directory, ".139pan-write-test-*")
	if err != nil {
		return false
	}
	name := file.Name()
	_ = file.Close()
	_ = os.Remove(name)
	return true
}

func mapLocalError(message string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return WrapError(CodeNotFound, message, err)
	}
	if errors.Is(err, os.ErrPermission) {
		return WrapError(CodeForbidden, message, err)
	}
	return WrapError(CodeUpstream, message, err)
}
