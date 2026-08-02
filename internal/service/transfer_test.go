package service

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	yun139 "139Pan-Manager/internal/139"
	"139Pan-Manager/internal/model"
)

type blockingCloud struct {
	mu         sync.Mutex
	running    int
	maximum    int
	started    chan struct{}
	releaseAll chan struct{}
}

func (c *blockingCloud) EnsureFolder(_ context.Context, parentID, _ string) (string, error) {
	return parentID, nil
}

func (c *blockingCloud) Upload(ctx context.Context, _, name, _ string, source yun139.UploadSource, progress func(int64, int64), sending func(int64, int64), transferred func(int64)) (yun139.UploadResult, error) {
	c.mu.Lock()
	c.running++
	if c.running > c.maximum {
		c.maximum = c.running
	}
	c.mu.Unlock()
	sending(source.Size(), source.Size())
	transferred(source.Size())
	c.started <- struct{}{}
	select {
	case <-ctx.Done():
		return yun139.UploadResult{}, ctx.Err()
	case <-c.releaseAll:
	}
	progress(source.Size(), source.Size())
	c.mu.Lock()
	c.running--
	c.mu.Unlock()
	return yun139.UploadResult{FileName: name, BytesWritten: source.Size()}, nil
}

func TestTransferServiceAppliesDynamicConcurrency(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		if err := os.WriteFile(filepath.Join(rootPath, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}})
	local := NewLocalService(config)
	cloud := &blockingCloud{started: make(chan struct{}, 3), releaseAll: make(chan struct{})}
	transfers := NewTransferService(config, local, cloud, 1)
	t.Cleanup(transfers.Close)

	created, err := transfers.CreateUpload(model.CreateUploadRequest{
		Sources: []model.LocalRef{{RootID: "root", Path: "one.txt"}, {RootID: "root", Path: "two.txt"}, {RootID: "root", Path: "three.txt"}},
		Target:  model.CloudRef{ID: "/", IsDir: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, cloud.started)
	time.Sleep(20 * time.Millisecond)
	active, err := transfers.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.Speed <= 0 || len(active.CurrentFiles) != 3 {
		t.Fatalf("active transfer should expose all files: %#v", active)
	}
	var activeFile *model.TransferFile
	queuedFiles := 0
	for index := range active.CurrentFiles {
		file := &active.CurrentFiles[index]
		switch file.Status {
		case model.TransferUploading, model.TransferHashing:
			activeFile = file
		case model.TransferQueued:
			queuedFiles++
		}
	}
	if activeFile == nil || activeFile.Speed <= 0 {
		t.Fatalf("active transfer has no speed: %#v", active)
	}
	if queuedFiles != 2 {
		t.Fatalf("queued files in list = %d, want 2: %#v", queuedFiles, active.CurrentFiles)
	}
	if active.UploadedBytes == 0 || active.ConfirmedBytes != 0 || activeFile.Completed == 0 || activeFile.Confirmed != 0 {
		t.Fatalf("active transfer progress = %#v", active)
	}
	select {
	case <-cloud.started:
		t.Fatal("more than one upload started at limit 1")
	case <-time.After(50 * time.Millisecond):
	}
	transfers.SetLimit(3)
	waitSignal(t, cloud.started)
	waitSignal(t, cloud.started)
	cloud.mu.Lock()
	maximum := cloud.maximum
	cloud.mu.Unlock()
	if maximum != 3 {
		t.Fatalf("maximum concurrency = %d", maximum)
	}
	transfers.SetLimit(1)
	queued, err := transfers.CreateUpload(model.CreateUploadRequest{
		Sources: []model.LocalRef{{RootID: "root", Path: "one.txt"}},
		Target:  model.CloudRef{ID: "/", IsDir: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-cloud.started:
		t.Fatal("new upload started while running count exceeded reduced limit")
	case <-time.After(50 * time.Millisecond):
	}
	close(cloud.releaseAll)
	deadline := time.Now().Add(2 * time.Second)
	for {
		transfer, getErr := transfers.Get(created.ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if transfer.Status == model.TransferCompleted {
			if transfer.CompletedFiles != 3 {
				t.Fatalf("completed files = %d", transfer.CompletedFiles)
			}
			if len(transfer.CurrentFiles) != 3 {
				t.Fatalf("completed transfer should keep full file list: %#v", transfer.CurrentFiles)
			}
			for _, file := range transfer.CurrentFiles {
				if file.Status != model.TransferCompleted {
					t.Fatalf("completed file status = %q", file.Status)
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("transfer did not complete: %#v", transfer)
		}
		time.Sleep(10 * time.Millisecond)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		transfer, getErr := transfers.Get(queued.ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if transfer.Status == model.TransferCompleted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued transfer did not complete: %#v", transfer)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPersistentTransferServiceCancelsInterruptedTasksOnLoad(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	storePath := filepath.Join(directory, "transfers.json")
	store, err := newTransferStore(storePath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute)
	if err := store.save([]model.Transfer{{
		ID: "interrupted", Status: model.TransferUploading, CreatedAt: now, UpdatedAt: now,
		CurrentFiles: []model.TransferFile{{Name: "file.bin", Size: 10, Completed: 5}},
		Errors:       []model.TransferError{},
	}}); err != nil {
		t.Fatal(err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{})
	transfers, err := NewPersistentTransferService(config, NewLocalService(config), &blockingCloud{}, 1, storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transfers.Close)
	loaded, err := transfers.Get("interrupted")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != model.TransferCancelled || len(loaded.CurrentFiles) != 0 {
		t.Fatalf("loaded transfer = %#v", loaded)
	}
	if loaded.CurrentFiles == nil || loaded.Errors == nil {
		t.Fatalf("loaded transfer arrays must not be nil: %#v", loaded)
	}
	if len(loaded.Errors) != 1 || loaded.Errors[0].Message != "应用退出，未完成任务已取消" {
		t.Fatalf("loaded errors = %#v", loaded.Errors)
	}
}

func TestCancelMarksAllFilesCancelled(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		if err := os.WriteFile(filepath.Join(rootPath, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}})
	cloud := &blockingCloud{started: make(chan struct{}, 3), releaseAll: make(chan struct{})}
	transfers := NewTransferService(config, NewLocalService(config), cloud, 1)
	t.Cleanup(transfers.Close)

	created, err := transfers.CreateUpload(model.CreateUploadRequest{
		Sources: []model.LocalRef{{RootID: "root", Path: "one.txt"}, {RootID: "root", Path: "two.txt"}, {RootID: "root", Path: "three.txt"}},
		Target:  model.CloudRef{ID: "/", IsDir: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, cloud.started)
	time.Sleep(20 * time.Millisecond)
	if err := transfers.Cancel(created.ID); err != nil {
		t.Fatal(err)
	}
	// 排队文件的取消是同步的，活跃文件由 worker 异步收尾，轮询等待全部落定
	deadline := time.Now().Add(2 * time.Second)
	for {
		cancelled, getErr := transfers.Get(created.ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		allCancelled := cancelled.Status == model.TransferCancelled && len(cancelled.CurrentFiles) == 3
		for _, file := range cancelled.CurrentFiles {
			if file.Status != model.TransferCancelled {
				allCancelled = false
			}
		}
		if allCancelled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cancel did not settle: %#v", cancelled)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPersistentTransferServiceKeepsTerminalFileListOnLoad(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	storePath := filepath.Join(directory, "transfers.json")
	store, err := newTransferStore(storePath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute)
	if err := store.save([]model.Transfer{{
		ID: "done", Status: model.TransferCompleted, CreatedAt: now, UpdatedAt: now,
		TotalFiles: 1, CompletedFiles: 1,
		CurrentFiles: []model.TransferFile{{Name: "file.bin", Size: 10, Completed: 10, Confirmed: 10, Status: model.TransferCompleted}},
		Errors:       []model.TransferError{},
	}}); err != nil {
		t.Fatal(err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{})
	transfers, err := NewPersistentTransferService(config, NewLocalService(config), &blockingCloud{}, 1, storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transfers.Close)
	loaded, err := transfers.Get("done")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != model.TransferCompleted {
		t.Fatalf("loaded transfer = %#v", loaded)
	}
	if len(loaded.CurrentFiles) != 1 || loaded.CurrentFiles[0].Name != "file.bin" || loaded.CurrentFiles[0].Status != model.TransferCompleted {
		t.Fatalf("terminal file list lost after reload: %#v", loaded.CurrentFiles)
	}
}

func TestTransferDeleteCancelsAndRemovesActiveTask(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, "file.txt"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}})
	cloud := &blockingCloud{started: make(chan struct{}, 1), releaseAll: make(chan struct{})}
	storePath := filepath.Join(directory, "transfers.json")
	transfers, err := NewPersistentTransferService(config, NewLocalService(config), cloud, 1, storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transfers.Close)
	created, err := transfers.CreateUpload(model.CreateUploadRequest{
		Sources: []model.LocalRef{{RootID: "root", Path: "file.txt"}},
		Target:  model.CloudRef{ID: "/", IsDir: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, cloud.started)
	result, err := transfers.Delete(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Pending {
		t.Fatal("active deletion was not reported as pending")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, getErr := transfers.Get(created.ID)
		if ErrorCodeOf(getErr) == CodeNotFound {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cancelled task was not deleted after its worker stopped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stored, err := storeItems(storePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 0 {
		t.Fatalf("stored transfers = %#v", stored)
	}
}

func TestTransferClearTerminalPersistsDeletion(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	storePath := filepath.Join(directory, "transfers.json")
	store, err := newTransferStore(storePath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.save([]model.Transfer{{ID: "done", Status: model.TransferCompleted, CreatedAt: now, UpdatedAt: now}}); err != nil {
		t.Fatal(err)
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{})
	transfers, err := NewPersistentTransferService(config, NewLocalService(config), &blockingCloud{}, 1, storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transfers.Close)
	result, err := transfers.ClearTerminal()
	if err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 1 || len(transfers.List()) != 0 {
		t.Fatalf("clear result = %#v, tasks = %#v", result, transfers.List())
	}
	stored, err := storeItems(storePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 0 {
		t.Fatalf("stored transfers = %#v", stored)
	}
}

func TestTransferPauseWaitsForActiveFileAndResumeContinues(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		if err := os.WriteFile(filepath.Join(rootPath, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}})
	cloud := &blockingCloud{started: make(chan struct{}, 3), releaseAll: make(chan struct{})}
	transfers := NewTransferService(config, NewLocalService(config), cloud, 1)
	t.Cleanup(transfers.Close)
	created, err := transfers.CreateUpload(model.CreateUploadRequest{
		Sources: []model.LocalRef{{RootID: "root", Path: ""}},
		Target:  model.CloudRef{ID: "/", IsDir: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, cloud.started)
	paused, err := transfers.Pause(created.ID)
	if err != nil || paused.Status != model.TransferPausing {
		t.Fatalf("pause = %#v, %v", paused, err)
	}
	close(cloud.releaseAll)
	waitTransferStatus(t, transfers, created.ID, model.TransferPaused)
	select {
	case <-cloud.started:
		t.Fatal("paused task started another file")
	case <-time.After(50 * time.Millisecond):
	}
	resumed, err := transfers.Resume(created.ID)
	if err != nil || resumed.Status != model.TransferQueued {
		t.Fatalf("resume = %#v, %v", resumed, err)
	}
	waitSignal(t, cloud.started)
	waitSignal(t, cloud.started)
	completed := waitTransferStatus(t, transfers, created.ID, model.TransferCompleted)
	if !completed.Retryable {
		t.Fatal("completed task with persisted request is not retryable")
	}
	retried, err := transfers.Retry(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.RetryOf != created.ID || len(retried.Sources) != 1 {
		t.Fatalf("retried transfer = %#v", retried)
	}
}

func TestTransferMoveTopControlsNextTask(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "root")
	if err := os.Mkdir(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		if err := os.WriteFile(filepath.Join(rootPath, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := newLocalTestConfig(t, directory, []model.LocalRoot{{ID: "root", Name: "Root", Path: rootPath, Mode: model.RootModeReadOnly}})
	cloud := &orderedBlockingCloud{started: make(chan string, 3), release: make(chan struct{}, 3)}
	transfers := NewTransferService(config, NewLocalService(config), cloud, 1)
	t.Cleanup(transfers.Close)
	create := func(name string) model.Transfer {
		transfer, err := transfers.CreateUpload(model.CreateUploadRequest{
			Sources: []model.LocalRef{{RootID: "root", Path: name}},
			Target:  model.CloudRef{ID: "/", IsDir: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		return transfer
	}
	first := create("one.txt")
	if name := waitStartedName(t, cloud.started); name != "one.txt" {
		t.Fatalf("first started = %s", name)
	}
	second := create("two.txt")
	third := create("three.txt")
	waitTransferScanned(t, transfers, second.ID)
	waitTransferScanned(t, transfers, third.ID)
	if _, err := transfers.Move(third.ID, "top"); err != nil {
		t.Fatal(err)
	}
	cloud.release <- struct{}{}
	if name := waitStartedName(t, cloud.started); name != "three.txt" {
		t.Fatalf("next started = %s", name)
	}
	cloud.release <- struct{}{}
	if name := waitStartedName(t, cloud.started); name != "two.txt" {
		t.Fatalf("last started = %s", name)
	}
	cloud.release <- struct{}{}
	waitTransferStatus(t, transfers, first.ID, model.TransferCompleted)
}

type orderedBlockingCloud struct {
	started chan string
	release chan struct{}
}

func (c *orderedBlockingCloud) EnsureFolder(_ context.Context, parentID, _ string) (string, error) {
	return parentID, nil
}

func (c *orderedBlockingCloud) Upload(ctx context.Context, _, name, _ string, source yun139.UploadSource, progress func(int64, int64), sending func(int64, int64), transferred func(int64)) (yun139.UploadResult, error) {
	c.started <- name
	select {
	case <-ctx.Done():
		return yun139.UploadResult{}, ctx.Err()
	case <-c.release:
	}
	sending(source.Size(), source.Size())
	transferred(source.Size())
	progress(source.Size(), source.Size())
	return yun139.UploadResult{FileName: name, BytesWritten: source.Size()}, nil
}

func waitStartedName(t *testing.T, started <-chan string) string {
	t.Helper()
	select {
	case name := <-started:
		return name
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upload")
		return ""
	}
}

func waitTransferStatus(t *testing.T, transfers *TransferService, id, status string) model.Transfer {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		transfer, err := transfers.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if transfer.Status == status {
			return transfer
		}
		if time.Now().After(deadline) {
			t.Fatalf("transfer did not reach %s: %#v", status, transfer)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitTransferScanned 等待任务完成扫描并入队。
// 不能直接等 queued：任务创建时的初始状态就是 queued（扫描尚未开始），
// 只有 TotalFiles 被设置（扫描完成，同一临界区内入队）才是可靠信号。
func waitTransferScanned(t *testing.T, transfers *TransferService, id string) model.Transfer {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		transfer, err := transfers.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if transfer.Status == model.TransferQueued && transfer.TotalFiles == 1 {
			return transfer
		}
		if time.Now().After(deadline) {
			t.Fatalf("transfer was not scanned and queued: %#v", transfer)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func storeItems(path string) ([]model.Transfer, error) {
	store, err := newTransferStore(path)
	if err != nil {
		return nil, err
	}
	// 后端 persist 使用临时文件 + 原子替换写 transfers.json，
	// Windows 上替换瞬间读可能撞上文件锁，短暂重试
	var items []model.Transfer
	deadline := time.Now().Add(2 * time.Second)
	for {
		items, err = store.load()
		if err == nil {
			return items, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitSignal(t *testing.T, channel <-chan struct{}) {
	t.Helper()
	select {
	case <-channel:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upload to start")
	}
}
