package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"path"
	"sort"
	"sync"
	"time"

	yun139 "139Pan-Manager/internal/139"
	"139Pan-Manager/internal/model"
)

type transferCloud interface {
	EnsureFolder(context.Context, string, string) (string, error)
	Upload(context.Context, string, string, string, yun139.UploadSource, func(int64, int64), func(int64, int64), func(int64)) (yun139.UploadResult, error)
}

type transferStoreBackend interface {
	load() ([]model.Transfer, error)
	save([]model.Transfer) error
}

type TransferService struct {
	mu                  sync.Mutex
	config              *ConfigService
	local               *LocalService
	cloud               transferCloud
	limit               int
	running             int
	jobs                map[string]*transferState
	pending             []*uploadWork
	notify              chan struct{}
	closing             bool
	lastTask            string
	nextQueueOrder      int64
	wg                  sync.WaitGroup
	store               transferStoreBackend
	persistMu           sync.Mutex
	lastProgressPersist time.Time
}

type transferState struct {
	transfer        model.Transfer
	ctx             context.Context
	cancel          context.CancelFunc
	rootIDs         []string
	works           []*uploadWork
	active          map[string]*uploadWork
	finished        int
	workers         int
	pending         int
	deleteRequested bool
	pauseRequested  bool
}

type uploadWork struct {
	taskID            string
	file              ScannedFile
	parentID          string
	progress          int64
	confirmed         int64
	finalName         string
	speed             float64
	windowAt          time.Time
	windowBytes       int64
	lastTransferredAt time.Time
	phase             string
	status            string
	hashed            int64
	hashSpeed         float64
	hashWindowAt      time.Time
	hashWindowBytes   int64
	lastHashedAt      time.Time
}

func NewTransferService(config *ConfigService, local *LocalService, cloud transferCloud, limit int) *TransferService {
	service, err := newTransferService(config, local, cloud, limit, nil)
	if err != nil {
		panic(err)
	}
	return service
}

func NewPersistentTransferService(config *ConfigService, local *LocalService, cloud transferCloud, limit int, storePath string) (*TransferService, error) {
	store, err := newTransferStore(storePath)
	if err != nil {
		return nil, err
	}
	return newTransferService(config, local, cloud, limit, store)
}

// NewSQLiteTransferService 使用共享 SQLite 数据库持久化上传任务。
// legacyPath 仅用于首次启动时导入旧版 transfers.json。
func NewSQLiteTransferService(config *ConfigService, local *LocalService, cloud transferCloud, limit int, database *Database, legacyPath string) (*TransferService, error) {
	store, err := newSQLiteTransferStore(database, legacyPath)
	if err != nil {
		return nil, err
	}
	return newTransferService(config, local, cloud, limit, store)
}

func newTransferService(config *ConfigService, local *LocalService, cloud transferCloud, limit int, store transferStoreBackend) (*TransferService, error) {
	if limit < model.MinimumUploadLimit || limit > model.MaximumUploadLimit {
		limit = model.DefaultUploadLimit
	}
	service := &TransferService{
		config: config, local: local, cloud: cloud, limit: limit,
		jobs: make(map[string]*transferState), notify: make(chan struct{}, 1), store: store,
	}
	if store != nil {
		items, err := store.load()
		if err != nil {
			return nil, err
		}
		now := time.Now()
		for _, transfer := range items {
			if transfer.ID == "" {
				return nil, errors.New("transfer store contains an empty task ID")
			}
			if _, exists := service.jobs[transfer.ID]; exists {
				return nil, errors.New("transfer store contains duplicate task IDs")
			}
			transfer.Speed = 0
			transfer.HashSpeed = 0
			transfer.Retryable = len(transfer.Sources) > 0 && transfer.Target.ID != "" && terminalTransfer(transfer.Status)
			if transfer.QueueOrder <= 0 {
				service.nextQueueOrder++
				transfer.QueueOrder = service.nextQueueOrder
			} else if transfer.QueueOrder > service.nextQueueOrder {
				service.nextQueueOrder = transfer.QueueOrder
			}
			if transfer.Errors == nil {
				transfer.Errors = []model.TransferError{}
			}
			if !terminalTransfer(transfer.Status) {
				transfer.Status = model.TransferCancelled
				transfer.UpdatedAt = now
				transfer.Errors = append(transfer.Errors, model.TransferError{Message: "应用退出，未完成任务已取消"})
				// 未完成任务不恢复文件清单，避免展示过期进度
				transfer.CurrentFiles = []model.TransferFile{}
			} else if transfer.CurrentFiles == nil {
				// 终态任务保留持久化的完整文件清单；旧数据可能为 null，规范化为空数组
				transfer.CurrentFiles = []model.TransferFile{}
			}
			service.jobs[transfer.ID] = &transferState{transfer: transfer, active: make(map[string]*uploadWork)}
		}
		if err := service.persist(); err != nil {
			return nil, err
		}
	}
	service.wg.Add(1)
	go service.dispatchLoop()
	return service, nil
}

func (s *TransferService) SetLimit(limit int) {
	if limit < model.MinimumUploadLimit || limit > model.MaximumUploadLimit {
		return
	}
	s.mu.Lock()
	s.limit = limit
	s.mu.Unlock()
	s.signal()
}

func (s *TransferService) CreateUpload(request model.CreateUploadRequest) (model.Transfer, error) {
	return s.createUpload(request, "")
}

func (s *TransferService) createUpload(request model.CreateUploadRequest, retryOf string) (model.Transfer, error) {
	if !request.Target.IsDir || request.Target.ID == "" {
		return model.Transfer{}, NewError(CodeInvalid, "上传目标必须是云端目录")
	}
	rootIDs := uniqueRootIDs(request.Sources)
	if err := s.config.AcquireRoots(rootIDs); err != nil {
		return model.Transfer{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	s.mu.Lock()
	s.nextQueueOrder++
	queueOrder := s.nextQueueOrder
	s.mu.Unlock()
	state := &transferState{
		transfer: model.Transfer{
			ID: newID(), Status: model.TransferQueued, CreatedAt: now, UpdatedAt: now,
			CurrentFiles: []model.TransferFile{}, Errors: []model.TransferError{},
			Sources: append([]model.LocalRef(nil), request.Sources...), Target: request.Target,
			RetryOf: retryOf, QueueOrder: queueOrder,
		},
		ctx: ctx, cancel: cancel, rootIDs: rootIDs, active: make(map[string]*uploadWork), workers: 1,
	}
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		cancel()
		s.config.ReleaseRoots(rootIDs)
		return model.Transfer{}, NewError(CodeConflict, "服务正在关闭")
	}
	s.wg.Add(1)
	s.jobs[state.transfer.ID] = state
	result := cloneTransfer(state.transfer)
	s.mu.Unlock()
	if err := s.persist(); err != nil {
		s.mu.Lock()
		delete(s.jobs, state.transfer.ID)
		s.mu.Unlock()
		cancel()
		s.config.ReleaseRoots(rootIDs)
		s.wg.Done()
		return model.Transfer{}, err
	}
	go s.scanAndPrepare(state, request)
	return result, nil
}

func (s *TransferService) List() []model.Transfer {
	return s.Snapshot().Items
}

func (s *TransferService) Snapshot() model.TransferSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]model.Transfer, 0, len(s.jobs))
	var summary model.TransferSummary
	for _, state := range s.jobs {
		s.refreshCurrentFilesLocked(state)
		transfer := cloneTransfer(state.transfer)
		result = append(result, transfer)
		summary.ActiveFiles += transfer.ActiveFiles
		summary.QueuedFiles += transfer.QueuedFiles
		summary.Speed += transfer.Speed
		summary.HashSpeed += transfer.HashSpeed
		summary.ConfirmedBytes += transfer.ConfirmedBytes
		summary.TotalBytes += transfer.TotalBytes
		switch transfer.Status {
		case model.TransferScanning, model.TransferHashing, model.TransferUploading, model.TransferPausing:
			summary.ActiveTasks++
		case model.TransferQueued:
			summary.QueuedTasks++
		case model.TransferPaused:
			summary.PausedTasks++
		case model.TransferFailed, model.TransferPartiallyFailed:
			summary.FailedTasks++
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		leftTerminal, rightTerminal := terminalTransfer(result[i].Status), terminalTransfer(result[j].Status)
		if leftTerminal != rightTerminal {
			return !leftTerminal
		}
		if !leftTerminal && result[i].QueueOrder != result[j].QueueOrder {
			return result[i].QueueOrder < result[j].QueueOrder
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	for index := range result {
		if !terminalTransfer(result[index].Status) {
			result[index].QueuePosition = index + 1
		}
	}
	if summary.Speed > 0 && summary.TotalBytes > summary.ConfirmedBytes {
		eta := (summary.TotalBytes - summary.ConfirmedBytes + summary.Speed - 1) / summary.Speed
		summary.ETASeconds = &eta
	}
	return model.TransferSnapshot{Items: result, Summary: summary}
}

func (s *TransferService) Get(id string) (model.Transfer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.jobs[id]
	if state == nil {
		return model.Transfer{}, NewError(CodeNotFound, "传输任务不存在")
	}
	s.refreshCurrentFilesLocked(state)
	return cloneTransfer(state.transfer), nil
}

func (s *TransferService) Cancel(id string) error {
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return NewError(CodeNotFound, "传输任务不存在")
	}
	if terminalTransfer(state.transfer.Status) {
		s.mu.Unlock()
		return nil
	}
	s.cancelLocked(state)
	rootIDs := s.takeQuiescentRootsLocked(state)
	s.mu.Unlock()
	if len(rootIDs) > 0 {
		s.config.ReleaseRoots(rootIDs)
	}
	s.signal()
	return s.persist()
}

func (s *TransferService) Pause(id string) (model.Transfer, error) {
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeNotFound, "传输任务不存在")
	}
	if terminalTransfer(state.transfer.Status) {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeConflict, "已结束任务不能暂停")
	}
	state.pauseRequested = true
	if len(state.active) == 0 && state.pending > 0 {
		state.transfer.Status = model.TransferPaused
	} else {
		state.transfer.Status = model.TransferPausing
	}
	state.transfer.UpdatedAt = time.Now()
	result := cloneTransfer(state.transfer)
	s.mu.Unlock()
	return result, s.persist()
}

func (s *TransferService) Resume(id string) (model.Transfer, error) {
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeNotFound, "传输任务不存在")
	}
	if !state.pauseRequested && state.transfer.Status != model.TransferPaused && state.transfer.Status != model.TransferPausing {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeConflict, "任务未暂停")
	}
	state.pauseRequested = false
	if len(state.active) > 0 {
		state.transfer.Status = activeTransferStatus(state)
	} else if state.pending > 0 {
		state.transfer.Status = model.TransferQueued
	} else {
		state.transfer.Status = model.TransferScanning
	}
	state.transfer.UpdatedAt = time.Now()
	result := cloneTransfer(state.transfer)
	s.mu.Unlock()
	s.signal()
	return result, s.persist()
}

func (s *TransferService) Move(id, direction string) (model.Transfer, error) {
	if direction != "up" && direction != "down" && direction != "top" {
		return model.Transfer{}, NewError(CodeInvalid, "direction 必须是 up、down 或 top")
	}
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeNotFound, "传输任务不存在")
	}
	if terminalTransfer(state.transfer.Status) {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeConflict, "已结束任务不能调整顺序")
	}
	queue := s.queuedStatesLocked()
	index := -1
	for i, candidate := range queue {
		if candidate == state {
			index = i
			break
		}
	}
	if direction == "top" && index > 0 {
		moved := queue[index]
		copy(queue[1:index+1], queue[0:index])
		queue[0] = moved
	} else if direction == "up" && index > 0 {
		queue[index-1], queue[index] = queue[index], queue[index-1]
	} else if direction == "down" && index >= 0 && index < len(queue)-1 {
		queue[index], queue[index+1] = queue[index+1], queue[index]
	}
	for i, candidate := range queue {
		candidate.transfer.QueueOrder = int64(i + 1)
	}
	s.nextQueueOrder = int64(len(queue))
	s.lastTask = ""
	state.transfer.UpdatedAt = time.Now()
	result := cloneTransfer(state.transfer)
	s.mu.Unlock()
	return result, s.persist()
}

func (s *TransferService) Retry(id string) (model.Transfer, error) {
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeNotFound, "传输任务不存在")
	}
	if !terminalTransfer(state.transfer.Status) || !state.transfer.Retryable {
		s.mu.Unlock()
		return model.Transfer{}, NewError(CodeConflict, "此任务当前不能重试")
	}
	request := model.CreateUploadRequest{Sources: append([]model.LocalRef(nil), state.transfer.Sources...), Target: state.transfer.Target}
	s.mu.Unlock()
	return s.createUpload(request, id)
}

func (s *TransferService) PauseAll() error {
	s.mu.Lock()
	for _, state := range s.jobs {
		if terminalTransfer(state.transfer.Status) || state.pauseRequested {
			continue
		}
		state.pauseRequested = true
		if len(state.active) == 0 && state.pending > 0 {
			state.transfer.Status = model.TransferPaused
		} else {
			state.transfer.Status = model.TransferPausing
		}
		state.transfer.UpdatedAt = time.Now()
	}
	s.mu.Unlock()
	return s.persist()
}

func (s *TransferService) ResumeAll() error {
	s.mu.Lock()
	for _, state := range s.jobs {
		if !state.pauseRequested {
			continue
		}
		state.pauseRequested = false
		if state.pending > 0 || len(state.active) > 0 {
			state.transfer.Status = model.TransferQueued
		} else {
			state.transfer.Status = model.TransferScanning
		}
		state.transfer.UpdatedAt = time.Now()
	}
	s.mu.Unlock()
	s.signal()
	return s.persist()
}

func (s *TransferService) CancelAll() error {
	var roots [][]string
	s.mu.Lock()
	for _, state := range s.jobs {
		if terminalTransfer(state.transfer.Status) {
			continue
		}
		s.cancelLocked(state)
		if rootIDs := s.takeQuiescentRootsLocked(state); len(rootIDs) > 0 {
			roots = append(roots, rootIDs)
		}
	}
	s.mu.Unlock()
	for _, rootIDs := range roots {
		s.config.ReleaseRoots(rootIDs)
	}
	s.signal()
	return s.persist()
}

func (s *TransferService) Delete(id string) (model.DeleteTransferResult, error) {
	s.mu.Lock()
	state := s.jobs[id]
	if state == nil {
		s.mu.Unlock()
		return model.DeleteTransferResult{}, NewError(CodeNotFound, "传输任务不存在")
	}
	if !terminalTransfer(state.transfer.Status) {
		s.cancelLocked(state)
	}
	rootIDs := s.takeQuiescentRootsLocked(state)
	if state.workers == 0 && state.pending == 0 {
		delete(s.jobs, id)
		s.mu.Unlock()
		if len(rootIDs) > 0 {
			s.config.ReleaseRoots(rootIDs)
		}
		return model.DeleteTransferResult{}, s.persist()
	}
	state.deleteRequested = true
	s.mu.Unlock()
	if len(rootIDs) > 0 {
		s.config.ReleaseRoots(rootIDs)
	}
	s.signal()
	return model.DeleteTransferResult{Pending: true}, s.persist()
}

func (s *TransferService) ClearTerminal() (model.ClearTransfersResult, error) {
	s.mu.Lock()
	deleted := 0
	for id, state := range s.jobs {
		if terminalTransfer(state.transfer.Status) && state.workers == 0 && state.pending == 0 {
			delete(s.jobs, id)
			deleted++
		}
	}
	s.mu.Unlock()
	if deleted > 0 {
		if err := s.persist(); err != nil {
			return model.ClearTransfersResult{}, err
		}
	}
	return model.ClearTransfersResult{Deleted: deleted}, nil
}

func (s *TransferService) Close() {
	var roots [][]string
	s.mu.Lock()
	s.closing = true
	for _, state := range s.jobs {
		if !terminalTransfer(state.transfer.Status) {
			s.cancelLocked(state)
			if rootIDs := s.takeQuiescentRootsLocked(state); len(rootIDs) > 0 {
				roots = append(roots, rootIDs)
			}
		}
	}
	s.pending = nil
	s.mu.Unlock()
	for _, rootIDs := range roots {
		s.config.ReleaseRoots(rootIDs)
	}
	s.signal()
	s.wg.Wait()
	if err := s.persist(); err != nil {
		slog.Error("保存上传任务失败", "错误", err)
	}
}

func (s *TransferService) scanAndPrepare(state *transferState, request model.CreateUploadRequest) {
	defer func() {
		s.stateWorkerDone(state)
		s.wg.Done()
	}()
	if !s.updateStatus(state, model.TransferScanning) {
		return
	}
	files, directories, err := s.local.Scan(state.ctx, request.Sources)
	if err != nil {
		s.failPreparation(state, err)
		return
	}
	parents := map[string]string{"": request.Target.ID}
	for _, directory := range directories {
		select {
		case <-state.ctx.Done():
			s.cancelPrepared(state)
			return
		default:
		}
		parentPath := path.Dir(directory.RelativeName)
		if parentPath == "." {
			parentPath = ""
		}
		parentID, exists := parents[parentPath]
		if !exists {
			s.failPreparation(state, NewError(CodeUpstream, "无法解析云端父目录"))
			return
		}
		folderID, err := s.cloud.EnsureFolder(state.ctx, parentID, path.Base(directory.RelativeName))
		if err != nil {
			s.failPreparation(state, err)
			return
		}
		parents[directory.RelativeName] = folderID
	}
	works := make([]*uploadWork, 0, len(files))
	var totalBytes int64
	for _, file := range files {
		parentPath := path.Dir(file.RelativeName)
		if parentPath == "." {
			parentPath = ""
		}
		parentID, exists := parents[parentPath]
		if !exists {
			s.failPreparation(state, NewError(CodeUpstream, "无法解析文件的云端目标目录"))
			return
		}
		works = append(works, &uploadWork{taskID: state.transfer.ID, file: file, parentID: parentID, status: model.TransferQueued})
		totalBytes += file.Size
	}
	s.mu.Lock()
	if state.ctx.Err() != nil {
		s.mu.Unlock()
		s.cancelPrepared(state)
		return
	}
	state.works = works
	state.transfer.TotalFiles = len(files)
	state.transfer.TotalBytes = totalBytes
	state.transfer.UpdatedAt = time.Now()
	if len(works) == 0 {
		state.transfer.Status = model.TransferCompleted
		s.mu.Unlock()
		s.persistBestEffort()
		return
	}
	if state.pauseRequested {
		state.transfer.Status = model.TransferPaused
	} else {
		state.transfer.Status = model.TransferQueued
	}
	s.pending = append(s.pending, works...)
	state.pending = len(works)
	s.mu.Unlock()
	s.persistBestEffort()
	s.signal()
}

func (s *TransferService) dispatchLoop() {
	defer s.wg.Done()
	for range s.notify {
		for {
			s.mu.Lock()
			if s.closing && s.running == 0 {
				s.mu.Unlock()
				return
			}
			if s.running >= s.limit || len(s.pending) == 0 {
				s.mu.Unlock()
				break
			}
			index := s.nextWorkIndexLocked()
			if index < 0 {
				s.mu.Unlock()
				break
			}
			work := s.pending[index]
			s.pending = append(s.pending[:index], s.pending[index+1:]...)
			state := s.jobs[work.taskID]
			if state == nil || state.ctx.Err() != nil || terminalTransfer(state.transfer.Status) || state.pauseRequested {
				s.mu.Unlock()
				continue
			}
			s.running++
			state.pending--
			state.workers++
			// 任务状态先置 uploading；对应文件的状态由 runWork 在哈希开始后
			// 经 updateWorkPhase 从 queued 推进到 hashing，间隙内文件仍显示排队中
			state.transfer.Status = model.TransferUploading
			s.lastTask = work.taskID
			state.active[work.file.Reference.RootID+":"+work.file.Reference.Path] = work
			s.refreshCurrentFilesLocked(state)
			s.wg.Add(1)
			s.mu.Unlock()
			go s.runWork(state, work)
			s.persistBestEffort()
		}
	}
}

func (s *TransferService) runWork(state *transferState, work *uploadWork) {
	defer func() {
		s.stateWorkerDone(state)
		s.wg.Done()
	}()
	source, err := s.local.OpenUploadSource(work.file.Reference)
	if err == nil && (source.Size() != work.file.Size || !source.ModifiedAt().Equal(work.file.ModifiedAt)) {
		err = NewError(CodeConflict, "文件在扫描后发生变化")
	}
	var digest string
	if err == nil {
		s.updateWorkPhase(state, work, "hashing")
		digest, err = hashSource(state.ctx, source, func(bytes int) {
			s.updateHashProgress(state, work, bytes)
		})
	}
	if err == nil {
		s.updateWorkPhase(state, work, "uploading")
		result, uploadErr := s.cloud.Upload(
			state.ctx, work.parentID, path.Base(work.file.RelativeName), digest, source,
			func(completed, _ int64) { s.updateConfirmedProgress(state, work, completed) },
			func(completed, _ int64) { s.updateSentProgress(state, work, completed) },
			func(bytes int64) { s.updateTransferred(state, work, bytes) },
		)
		if uploadErr != nil {
			err = uploadErr
		} else {
			work.finalName = result.FileName
		}
	}
	if source != nil {
		_ = source.Close()
	}
	s.finishWork(state, work, err)
}

func (s *TransferService) updateWorkPhase(state *transferState, work *uploadWork, phase string) {
	s.mu.Lock()
	work.phase = phase
	work.status = phase
	if !state.pauseRequested {
		state.transfer.Status = activeTransferStatus(state)
	}
	state.transfer.UpdatedAt = time.Now()
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
}

func (s *TransferService) updateHashProgress(state *transferState, work *uploadWork, bytes int) {
	if bytes <= 0 {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if work.hashWindowAt.IsZero() {
		work.hashWindowAt = now
	}
	work.hashed += int64(bytes)
	work.hashWindowBytes += int64(bytes)
	work.lastHashedAt = now
	elapsed := now.Sub(work.hashWindowAt)
	if elapsed >= 500*time.Millisecond {
		instant := float64(work.hashWindowBytes) / elapsed.Seconds()
		if work.hashSpeed == 0 {
			work.hashSpeed = instant
		} else {
			work.hashSpeed = work.hashSpeed*0.65 + instant*0.35
		}
		work.hashWindowAt = now
		work.hashWindowBytes = 0
	}
	state.transfer.UpdatedAt = now
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
	s.persistProgressBestEffort()
}

func (s *TransferService) updateConfirmedProgress(state *transferState, work *uploadWork, completed int64) {
	s.mu.Lock()
	if completed < work.confirmed {
		s.mu.Unlock()
		return
	}
	state.transfer.ConfirmedBytes += completed - work.confirmed
	work.confirmed = completed
	if completed > work.progress {
		state.transfer.UploadedBytes += completed - work.progress
		work.progress = completed
	}
	state.transfer.UpdatedAt = time.Now()
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
	s.persistBestEffort()
}

func (s *TransferService) updateSentProgress(state *transferState, work *uploadWork, completed int64) {
	s.mu.Lock()
	if completed < work.progress {
		s.mu.Unlock()
		return
	}
	state.transfer.UploadedBytes += completed - work.progress
	work.progress = completed
	state.transfer.UpdatedAt = time.Now()
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
	s.persistProgressBestEffort()
}

func (s *TransferService) updateTransferred(state *transferState, work *uploadWork, bytes int64) {
	if bytes <= 0 {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if work.windowAt.IsZero() {
		work.windowAt = now
	}
	work.windowBytes += bytes
	work.lastTransferredAt = now
	elapsed := now.Sub(work.windowAt)
	if elapsed >= 500*time.Millisecond {
		instant := float64(work.windowBytes) / elapsed.Seconds()
		if work.speed == 0 {
			work.speed = instant
		} else {
			work.speed = work.speed*0.65 + instant*0.35
		}
		work.windowAt = now
		work.windowBytes = 0
	}
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
}

func (s *TransferService) finishWork(state *transferState, work *uploadWork, workErr error) {
	s.mu.Lock()
	s.running--
	delete(state.active, work.file.Reference.RootID+":"+work.file.Reference.Path)
	state.finished++
	switch {
	case state.ctx.Err() != nil:
		work.status = model.TransferCancelled
	case workErr != nil:
		state.transfer.FailedFiles++
		state.transfer.Errors = append(state.transfer.Errors, model.TransferError{Path: work.file.RelativeName, Message: publicErrorMessage(workErr)})
		work.status = model.TransferFailed
	default:
		state.transfer.CompletedFiles++
		if work.progress < work.file.Size {
			state.transfer.UploadedBytes += work.file.Size - work.progress
		}
		if work.confirmed < work.file.Size {
			state.transfer.ConfirmedBytes += work.file.Size - work.confirmed
		}
		work.status = model.TransferCompleted
	}
	state.transfer.UpdatedAt = time.Now()
	s.refreshCurrentFilesLocked(state)
	terminal := state.finished == state.transfer.TotalFiles || state.ctx.Err() != nil
	if state.ctx.Err() != nil {
		state.transfer.Status = model.TransferCancelled
	} else if terminal {
		if state.transfer.FailedFiles == 0 {
			state.transfer.Status = model.TransferCompleted
		} else if state.transfer.CompletedFiles == 0 {
			state.transfer.Status = model.TransferFailed
		} else {
			state.transfer.Status = model.TransferPartiallyFailed
		}
	} else if state.pauseRequested {
		if len(state.active) == 0 {
			state.transfer.Status = model.TransferPaused
		} else {
			state.transfer.Status = model.TransferPausing
		}
	} else if len(state.active) == 0 {
		state.transfer.Status = model.TransferQueued
	} else {
		state.transfer.Status = activeTransferStatus(state)
	}
	s.refreshCurrentFilesLocked(state)
	s.mu.Unlock()
	s.persistBestEffort()
	s.signal()
}

func (s *TransferService) updateStatus(state *transferState, status string) bool {
	s.mu.Lock()
	if state.ctx.Err() != nil || terminalTransfer(state.transfer.Status) {
		s.mu.Unlock()
		return false
	}
	state.transfer.Status = status
	state.transfer.UpdatedAt = time.Now()
	s.mu.Unlock()
	s.persistBestEffort()
	return true
}

func (s *TransferService) failPreparation(state *transferState, err error) {
	s.mu.Lock()
	if errors.Is(err, context.Canceled) || state.ctx.Err() != nil {
		state.transfer.Status = model.TransferCancelled
	} else {
		state.transfer.Status = model.TransferFailed
		state.transfer.Errors = append(state.transfer.Errors, model.TransferError{Message: publicErrorMessage(err)})
	}
	state.transfer.UpdatedAt = time.Now()
	s.mu.Unlock()
	s.persistBestEffort()
}

func (s *TransferService) cancelPrepared(state *transferState) {
	s.mu.Lock()
	state.transfer.Status = model.TransferCancelled
	state.transfer.UpdatedAt = time.Now()
	s.mu.Unlock()
	s.persistBestEffort()
}

func (s *TransferService) stateWorkerDone(state *transferState) {
	var rootIDs []string
	s.mu.Lock()
	state.workers--
	if state.workers == 0 && state.pending == 0 {
		rootIDs = state.rootIDs
		state.rootIDs = nil
		if state.deleteRequested {
			delete(s.jobs, state.transfer.ID)
		}
	}
	s.mu.Unlock()
	if len(rootIDs) > 0 {
		s.config.ReleaseRoots(rootIDs)
	}
	s.persistBestEffort()
}

func (s *TransferService) refreshCurrentFilesLocked(state *transferState) {
	state.transfer.Speed = 0
	state.transfer.HashSpeed = 0
	state.transfer.QueuedFiles = state.pending
	state.transfer.ActiveFiles = len(state.active)
	state.transfer.Retryable = len(state.transfer.Sources) > 0 && state.transfer.Target.ID != "" && terminalTransfer(state.transfer.Status)
	state.transfer.ETASeconds = nil
	if state.works == nil {
		// 扫描尚未完成，或重启后恢复的终态任务（无 work 数据）：保留已持久化的文件清单
		return
	}
	now := time.Now()
	files := make([]model.TransferFile, 0, len(state.works))
	for _, work := range state.works {
		speed := work.currentSpeed(now)
		hashSpeed := work.currentHashSpeed(now)
		state.transfer.Speed += speed
		state.transfer.HashSpeed += hashSpeed
		files = append(files, model.TransferFile{
			Name: work.file.RelativeName, Size: work.file.Size, Completed: work.progress, Confirmed: work.confirmed,
			Speed: speed, Phase: work.phase, Hashed: work.hashed, HashSpeed: hashSpeed, Status: work.status,
		})
	}
	state.transfer.CurrentFiles = files
	if state.transfer.Speed > 0 && state.transfer.TotalBytes > state.transfer.ConfirmedBytes && !state.pauseRequested {
		eta := (state.transfer.TotalBytes - state.transfer.ConfirmedBytes + state.transfer.Speed - 1) / state.transfer.Speed
		state.transfer.ETASeconds = &eta
	}
	sort.Slice(state.transfer.CurrentFiles, func(i, j int) bool { return state.transfer.CurrentFiles[i].Name < state.transfer.CurrentFiles[j].Name })
}

func (w *uploadWork) currentHashSpeed(now time.Time) int64 {
	if w.lastHashedAt.IsZero() || now.Sub(w.lastHashedAt) > 2*time.Second {
		return 0
	}
	if w.hashWindowBytes > 0 && !w.hashWindowAt.IsZero() {
		elapsed := now.Sub(w.hashWindowAt)
		if elapsed > 0 {
			return int64(float64(w.hashWindowBytes) / elapsed.Seconds())
		}
	}
	return int64(w.hashSpeed)
}

func activeTransferStatus(state *transferState) string {
	for _, work := range state.active {
		if work.phase == "uploading" {
			return model.TransferUploading
		}
	}
	for _, work := range state.active {
		if work.phase == "hashing" {
			return model.TransferHashing
		}
	}
	return model.TransferUploading
}

func (w *uploadWork) currentSpeed(now time.Time) int64 {
	if w.lastTransferredAt.IsZero() || now.Sub(w.lastTransferredAt) > 2*time.Second {
		return 0
	}
	if w.windowBytes > 0 && !w.windowAt.IsZero() {
		elapsed := now.Sub(w.windowAt)
		if elapsed > 0 {
			return int64(float64(w.windowBytes) / elapsed.Seconds())
		}
	}
	return int64(w.speed)
}

func (s *TransferService) nextWorkIndexLocked() int {
	queue := s.queuedStatesLocked()
	if len(queue) == 0 {
		return -1
	}
	start := 0
	for index, state := range queue {
		if state.transfer.ID == s.lastTask {
			start = (index + 1) % len(queue)
			break
		}
	}
	for offset := 0; offset < len(queue); offset++ {
		state := queue[(start+offset)%len(queue)]
		if state.pauseRequested || state.pending == 0 || terminalTransfer(state.transfer.Status) {
			continue
		}
		for index, work := range s.pending {
			if work.taskID == state.transfer.ID {
				return index
			}
		}
	}
	return -1
}

func (s *TransferService) queuedStatesLocked() []*transferState {
	queue := make([]*transferState, 0, len(s.jobs))
	for _, state := range s.jobs {
		if !terminalTransfer(state.transfer.Status) {
			queue = append(queue, state)
		}
	}
	sort.SliceStable(queue, func(i, j int) bool {
		return queue[i].transfer.QueueOrder < queue[j].transfer.QueueOrder
	})
	return queue
}

func (s *TransferService) cancelLocked(state *transferState) {
	state.cancel()
	state.transfer.Status = model.TransferCancelled
	state.transfer.UpdatedAt = time.Now()
	filtered := s.pending[:0]
	for _, work := range s.pending {
		if work.taskID != state.transfer.ID {
			filtered = append(filtered, work)
		} else {
			// 排队中文件不会被 finishWork 处理，这里直接标记取消
			work.status = model.TransferCancelled
		}
	}
	s.pending = filtered
	state.pending = 0
	// 纯排队任务（无活跃 worker）取消后没有 finishWork 兜底，
	// 必须在这里重建文件清单，否则文件状态停留在 queued/uploading 并被持久化
	s.refreshCurrentFilesLocked(state)
}

func (s *TransferService) takeQuiescentRootsLocked(state *transferState) []string {
	if state.workers != 0 || state.pending != 0 {
		return nil
	}
	rootIDs := state.rootIDs
	state.rootIDs = nil
	return rootIDs
}

func (s *TransferService) persist() error {
	if s.store == nil {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.mu.Lock()
	items := make([]model.Transfer, 0, len(s.jobs))
	for _, state := range s.jobs {
		if state.deleteRequested {
			continue
		}
		items = append(items, cloneTransfer(state.transfer))
	}
	s.mu.Unlock()
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if err := s.store.save(items); err != nil {
		return WrapError(CodeUpstream, "保存上传任务失败", err)
	}
	return nil
}

func (s *TransferService) persistBestEffort() {
	if err := s.persist(); err != nil {
		slog.Error("保存上传任务失败", "错误", err)
	}
}

func (s *TransferService) persistProgressBestEffort() {
	now := time.Now()
	s.mu.Lock()
	if now.Sub(s.lastProgressPersist) < 2*time.Second {
		s.mu.Unlock()
		return
	}
	s.lastProgressPersist = now
	s.mu.Unlock()
	s.persistBestEffort()
}

func (s *TransferService) signal() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func hashSource(ctx context.Context, source *FileSource, onRead func(int)) (string, error) {
	hash := sha256.New()
	reader := io.NewSectionReader(source, 0, source.Size())
	buffer := make([]byte, 4<<20)
	if _, err := io.CopyBuffer(hash, &contextReader{ctx: ctx, reader: reader, onRead: onRead}, buffer); err != nil {
		return "", err
	}
	info, err := source.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() != source.Size() || !info.ModTime().Equal(source.ModifiedAt()) {
		return "", NewError(CodeConflict, "文件在校验期间发生变化")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func uniqueRootIDs(sources []model.LocalRef) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0)
	for _, source := range sources {
		if _, exists := seen[source.RootID]; exists {
			continue
		}
		seen[source.RootID] = struct{}{}
		result = append(result, source.RootID)
	}
	return result
}

func terminalTransfer(status string) bool {
	return status == model.TransferCompleted || status == model.TransferPartiallyFailed || status == model.TransferFailed || status == model.TransferCancelled
}

func cloneTransfer(transfer model.Transfer) model.Transfer {
	clone := transfer
	clone.CurrentFiles = append([]model.TransferFile{}, transfer.CurrentFiles...)
	clone.Errors = append([]model.TransferError{}, transfer.Errors...)
	return clone
}

func publicErrorMessage(err error) string {
	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr.Message
	}
	if errors.Is(err, context.Canceled) {
		return "任务已取消"
	}
	return "上传失败"
}
