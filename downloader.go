package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	chunkSizeBytes = 4 * 1024 * 1024 // 每片 4 MB，兼顾高速并发与精确断点续传
	maxChunkRetry  = 5
)

type TaskStatus string

const (
	StatusQueued      TaskStatus = "queued"
	StatusDownloading TaskStatus = "downloading"
	StatusPaused      TaskStatus = "paused"
	StatusCompleted   TaskStatus = "completed"
	StatusFailed      TaskStatus = "failed"
)

type ChunkState struct {
	Index int   `json:"i"`
	Start int64 `json:"s"`
	End   int64 `json:"e"`
	Done  bool  `json:"d"`
}

type DownloadTask struct {
	ID          string       `json:"id"`
	RemotePath  string       `json:"remote_path"`
	FileName    string       `json:"file_name"`
	LocalPath   string       `json:"local_path"`
	TotalSize   int64        `json:"total_size"`
	Downloaded  int64        `json:"downloaded"`
	SpeedBps    int64        `json:"speed_bps"`
	Status      TaskStatus   `json:"status"`
	Error       string       `json:"error,omitempty"`
	Threads     int          `json:"threads"`
	CreatedAt   int64        `json:"created_at"`
	CompletedAt int64        `json:"completed_at,omitempty"`
	Chunks      []ChunkState `json:"chunks,omitempty"`

	// 运行时字段，不持久化
	cancelFn      context.CancelFunc `json:"-"`
	liveBytes     atomic.Int64       `json:"-"`
	lastSampleVal int64              `json:"-"`
	lastSampleAt  time.Time          `json:"-"`
}

type TaskSnapshot struct {
	ID          string     `json:"id"`
	RemotePath  string     `json:"remote_path"`
	FileName    string     `json:"file_name"`
	LocalPath   string     `json:"local_path"`
	TotalSize   int64      `json:"total_size"`
	Downloaded  int64      `json:"downloaded"`
	SpeedBps    int64      `json:"speed_bps"`
	Status      TaskStatus `json:"status"`
	Error       string     `json:"error,omitempty"`
	Threads     int        `json:"threads"`
	CreatedAt   int64      `json:"created_at"`
	CompletedAt int64      `json:"completed_at,omitempty"`
}

type URLResolver func(ctx context.Context, remotePath string) ([]string, error)

type DownloadManager struct {
	mu           sync.Mutex
	tasksPath    string
	store        *ConfigStore
	resolveURLs  URLResolver
	httpClient   *http.Client
	tasks        []*DownloadTask
	activeCount  int
	notifyCh     chan struct{}
	stopCh       chan struct{}
}

func newDownloadManager(tasksPath string, store *ConfigStore, resolver URLResolver) *DownloadManager {
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableCompression:    true,
	}
	dm := &DownloadManager{
		tasksPath:   tasksPath,
		store:       store,
		resolveURLs: resolver,
		httpClient:  &http.Client{Transport: tr, Timeout: 0},
		notifyCh:    make(chan struct{}, 16),
		stopCh:      make(chan struct{}),
	}
	dm.loadTasks()
	go dm.schedulerLoop()
	go dm.speedSamplerLoop()
	return dm
}

func (dm *DownloadManager) loadTasks() {
	raw, err := os.ReadFile(dm.tasksPath)
	if err != nil {
		return
	}
	var loaded []*DownloadTask
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return
	}
	for _, t := range loaded {
		if t.Status == StatusDownloading {
			// 重启后将上次未完成的下载任务改为已暂停，避免意外自动跑满带宽，用户可一键继续
			t.Status = StatusPaused
			t.SpeedBps = 0
		}
		t.liveBytes.Store(t.Downloaded)
	}
	dm.tasks = loaded
}

func (dm *DownloadManager) saveTasksLocked() {
	if err := os.MkdirAll(filepath.Dir(dm.tasksPath), 0755); err != nil {
		return
	}
	raw, err := json.MarshalIndent(dm.tasks, "", "  ")
	if err != nil {
		return
	}
	tmp := dm.tasksPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err == nil {
		_ = os.Rename(tmp, dm.tasksPath)
	}
}

func (dm *DownloadManager) triggerSchedule() {
	select {
	case dm.notifyCh <- struct{}{}:
	default:
	}
}

func sanitizeRelSubpath(rel string) string {
	rel = strings.ReplaceAll(rel, "\\", "/")
	parts := strings.Split(rel, "/")
	cleanParts := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		cleanParts = append(cleanParts, p)
	}
	return filepath.Join(cleanParts...)
}

func (dm *DownloadManager) AddTask(remotePath, fileName string, size int64, relSubDir, customBaseDir string) (*TaskSnapshot, error) {
	cfg := dm.store.Get()
	baseDir := strings.TrimSpace(customBaseDir)
	if baseDir == "" {
		baseDir = strings.TrimSpace(cfg.DownloadDir)
	}
	if baseDir == "" {
		return nil, errors.New("未设置下载保存目录")
	}

	if fileName == "" {
		fileName = path.Base(remotePath)
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" || fileName == "/" || fileName == "." {
		fileName = fmt.Sprintf("file_%d", time.Now().Unix())
	}

	targetDir := baseDir
	if sub := sanitizeRelSubpath(relSubDir); sub != "" {
		targetDir = filepath.Join(baseDir, sub)
	}
	localPath := filepath.Join(targetDir, fileName)

	dm.mu.Lock()
	defer dm.mu.Unlock()

	t := &DownloadTask{
		ID:         randomHex(8),
		RemotePath: remotePath,
		FileName:   fileName,
		LocalPath:  localPath,
		TotalSize:  size,
		Status:     StatusQueued,
		Threads:    cfg.ThreadsPerTask,
		CreatedAt:  time.Now().Unix(),
	}
	dm.tasks = append([]*DownloadTask{t}, dm.tasks...)
	dm.saveTasksLocked()
	dm.triggerSchedule()
	snap := dm.toSnapshotLocked(t)
	return &snap, nil
}

func (dm *DownloadManager) toSnapshotLocked(t *DownloadTask) TaskSnapshot {
	dl := t.Downloaded
	if t.Status == StatusDownloading {
		if live := t.liveBytes.Load(); live > dl {
			dl = live
		}
		if t.TotalSize > 0 && dl > t.TotalSize {
			dl = t.TotalSize
		}
	}
	return TaskSnapshot{
		ID:          t.ID,
		RemotePath:  t.RemotePath,
		FileName:    t.FileName,
		LocalPath:   t.LocalPath,
		TotalSize:   t.TotalSize,
		Downloaded:  dl,
		SpeedBps:    t.SpeedBps,
		Status:      t.Status,
		Error:       t.Error,
		Threads:     t.Threads,
		CreatedAt:   t.CreatedAt,
		CompletedAt: t.CompletedAt,
	}
}

func (dm *DownloadManager) ListTasks() ([]TaskSnapshot, int64) {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	out := make([]TaskSnapshot, 0, len(dm.tasks))
	var totalSpeed int64
	for _, t := range dm.tasks {
		snap := dm.toSnapshotLocked(t)
		if snap.Status == StatusDownloading {
			totalSpeed += snap.SpeedBps
		}
		out = append(out, snap)
	}
	return out, totalSpeed
}

func (dm *DownloadManager) PauseTask(id string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	for _, t := range dm.tasks {
		if t.ID == id {
			if t.Status == StatusDownloading || t.Status == StatusQueued {
				t.Status = StatusPaused
				t.SpeedBps = 0
				if t.cancelFn != nil {
					t.cancelFn()
					t.cancelFn = nil
				}
				dm.saveTasksLocked()
			}
			return nil
		}
	}
	return errors.New("任务不存在")
}

func (dm *DownloadManager) ResumeTask(id string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	for _, t := range dm.tasks {
		if t.ID == id {
			if t.Status == StatusPaused || t.Status == StatusFailed {
				t.Status = StatusQueued
				t.Error = ""
				t.SpeedBps = 0
				t.Threads = dm.store.Get().ThreadsPerTask
				dm.saveTasksLocked()
				dm.triggerSchedule()
			}
			return nil
		}
	}
	return errors.New("任务不存在")
}

func (dm *DownloadManager) DeleteTask(id string, removeFiles bool) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	idx := -1
	var target *DownloadTask
	for i, t := range dm.tasks {
		if t.ID == id {
			idx = i
			target = t
			break
		}
	}
	if idx == -1 {
		return errors.New("任务不存在")
	}
	if target.cancelFn != nil {
		target.cancelFn()
		target.cancelFn = nil
	}
	dm.tasks = append(dm.tasks[:idx], dm.tasks[idx+1:]...)
	dm.saveTasksLocked()

	// 清理临时 .downloading 文件；如勾选也删正式文件
	_ = os.Remove(target.LocalPath + ".downloading")
	if removeFiles {
		_ = os.Remove(target.LocalPath)
	}
	return nil
}

func (dm *DownloadManager) ClearCompleted() int {
	dm.mu.Lock()
	defer dm.mu.Unlock()
	kept := make([]*DownloadTask, 0, len(dm.tasks))
	removed := 0
	for _, t := range dm.tasks {
		if t.Status == StatusCompleted {
			removed++
			continue
		}
		kept = append(kept, t)
	}
	dm.tasks = kept
	dm.saveTasksLocked()
	return removed
}

func (dm *DownloadManager) schedulerLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-dm.stopCh:
			return
		case <-dm.notifyCh:
			dm.tryStartNext()
		case <-ticker.C:
			dm.tryStartNext()
		}
	}
}

func (dm *DownloadManager) speedSamplerLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-dm.stopCh:
			return
		case now := <-ticker.C:
			dm.mu.Lock()
			for _, t := range dm.tasks {
				if t.Status != StatusDownloading {
					t.SpeedBps = 0
					continue
				}
				cur := t.liveBytes.Load()
				if !t.lastSampleAt.IsZero() {
					dt := now.Sub(t.lastSampleAt).Seconds()
					if dt > 0.2 {
						delta := cur - t.lastSampleVal
						if delta < 0 {
							delta = 0
						}
						t.SpeedBps = int64(float64(delta) / dt)
					}
				}
				t.lastSampleVal = cur
				t.lastSampleAt = now
			}
			dm.mu.Unlock()
		}
	}
}

func (dm *DownloadManager) tryStartNext() {
	maxParallel := dm.store.Get().MaxParallelTask
	if maxParallel < 1 {
		maxParallel = 1
	}

	dm.mu.Lock()
	defer dm.mu.Unlock()

	for dm.activeCount < maxParallel {
		var next *DownloadTask
		// 从最早入队的任务开始调度
		for i := len(dm.tasks) - 1; i >= 0; i-- {
			if dm.tasks[i].Status == StatusQueued {
				next = dm.tasks[i]
				break
			}
		}
		if next == nil {
			break
		}
		ctx, cancel := context.WithCancel(context.Background())
		next.Status = StatusDownloading
		next.Error = ""
		next.cancelFn = cancel
		next.lastSampleAt = time.Now()
		next.lastSampleVal = next.liveBytes.Load()
		dm.activeCount++
		dm.saveTasksLocked()
		go dm.runTask(ctx, next)
	}
}

func (dm *DownloadManager) runTask(ctx context.Context, task *DownloadTask) {
	err := dm.executeDownload(ctx, task)

	dm.mu.Lock()
	dm.activeCount--
	if dm.activeCount < 0 {
		dm.activeCount = 0
	}
	task.cancelFn = nil
	task.SpeedBps = 0

	if err == nil {
		task.Status = StatusCompleted
		task.Downloaded = task.TotalSize
		task.liveBytes.Store(task.TotalSize)
		task.Chunks = nil
		task.CompletedAt = time.Now().Unix()
		task.Error = ""
	} else if task.Status == StatusPaused || errors.Is(err, context.Canceled) {
		if task.Status != StatusPaused {
			task.Status = StatusPaused
		}
	} else {
		task.Status = StatusFailed
		task.Error = err.Error()
		log.Printf("下载任务失败 [%s]: %v", task.FileName, err)
	}
	dm.saveTasksLocked()
	dm.mu.Unlock()

	dm.triggerSchedule()
}

func (dm *DownloadManager) executeDownload(ctx context.Context, task *DownloadTask) error {
	if err := os.MkdirAll(filepath.Dir(task.LocalPath), 0755); err != nil {
		return fmt.Errorf("创建目标目录失败: %w", err)
	}

	urls, err := dm.resolveURLs(ctx, task.RemotePath)
	if err != nil || len(urls) == 0 {
		if err == nil {
			err = errors.New("未获取到有效下载链接")
		}
		return err
	}

	cfg := dm.store.Get()

	// 若尚未获知总大小，发 Range: 0-0 探测
	if task.TotalSize <= 0 {
		size, probeErr := dm.probeSize(ctx, urls[0], cfg)
		if probeErr == nil && size >= 0 {
			dm.mu.Lock()
			task.TotalSize = size
			dm.mu.Unlock()
		}
	}

	// 空文件直接落盘
	if task.TotalSize == 0 {
		f, err := os.Create(task.LocalPath)
		if err != nil {
			return err
		}
		return f.Close()
	}

	partPath := task.LocalPath + ".downloading"
	outFile, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0666)
	if err != nil {
		return fmt.Errorf("打开本地临时文件失败: %w", err)
	}
	defer outFile.Close()

	// 初始化或复用断点续传分片表
	dm.mu.Lock()
	if len(task.Chunks) == 0 {
		var chunks []ChunkState
		idx := 0
		for start := int64(0); start < task.TotalSize; start += chunkSizeBytes {
			end := start + chunkSizeBytes - 1
			if end >= task.TotalSize {
				end = task.TotalSize - 1
			}
			chunks = append(chunks, ChunkState{Index: idx, Start: start, End: end})
			idx++
		}
		task.Chunks = chunks
		task.Downloaded = 0
		task.liveBytes.Store(0)
		dm.saveTasksLocked()
	} else {
		var doneBytes int64
		for _, c := range task.Chunks {
			if c.Done {
				doneBytes += (c.End - c.Start + 1)
			}
		}
		task.Downloaded = doneBytes
		task.liveBytes.Store(doneBytes)
	}
	threads := task.Threads
	if threads < 1 {
		threads = cfg.ThreadsPerTask
	}
	if threads < 1 {
		threads = 1
	}
	pending := make([]int, 0, len(task.Chunks))
	for i, c := range task.Chunks {
		if !c.Done {
			pending = append(pending, i)
		}
	}
	dm.mu.Unlock()

	if len(pending) > 0 {
		var urlMu sync.RWMutex
		curURLs := append([]string(nil), urls...)

		getURL := func(attempt int) string {
			urlMu.RLock()
			defer urlMu.RUnlock()
			return curURLs[attempt%len(curURLs)]
		}
		refreshURLs := func() {
			fresh, rerr := dm.resolveURLs(ctx, task.RemotePath)
			if rerr == nil && len(fresh) > 0 {
				urlMu.Lock()
				curURLs = fresh
				urlMu.Unlock()
			}
		}

		jobs := make(chan int, len(pending))
		for _, idx := range pending {
			jobs <- idx
		}
		close(jobs)

		workerCount := threads
		if workerCount > len(pending) {
			workerCount = len(pending)
		}

		workerCtx, cancelWorkers := context.WithCancel(ctx)
		defer cancelWorkers()

		var firstErr error
		var errOnce sync.Once
		var wg sync.WaitGroup

		for w := 0; w < workerCount; w++ {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				buf := make([]byte, 128*1024)
				for chunkIdx := range jobs {
					if workerCtx.Err() != nil {
						return
					}
					dm.mu.Lock()
					chunk := task.Chunks[chunkIdx]
					dm.mu.Unlock()

					if err := dm.downloadChunkWithRetry(workerCtx, outFile, task, chunk, workerID, getURL, refreshURLs, buf); err != nil {
						errOnce.Do(func() {
							firstErr = err
							cancelWorkers()
						})
						return
					}

					chunkBytes := chunk.End - chunk.Start + 1
					dm.mu.Lock()
					task.Chunks[chunkIdx].Done = true
					task.Downloaded += chunkBytes
					dm.saveTasksLocked()
					dm.mu.Unlock()
				}
			}(w)
		}
		wg.Wait()

		if firstErr != nil {
			return firstErr
		}
	}

	if err := outFile.Sync(); err != nil {
		return err
	}
	if err := outFile.Close(); err != nil {
		return err
	}
	// 原子重命名为正式文件名
	if err := os.Rename(partPath, task.LocalPath); err != nil {
		return fmt.Errorf("重命名下载文件失败: %w", err)
	}
	return nil
}

func (dm *DownloadManager) probeSize(ctx context.Context, rawURL string, cfg AppConfig) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return -1, err
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("User-Agent", cfg.UserAgent)
	if ck := buildDownloadCookie(cfg); ck != "" {
		req.Header.Set("Cookie", ck)
	}

	resp, err := dm.httpClient.Do(req)
	if err != nil {
		return -1, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))

	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if slash := strings.LastIndex(cr, "/"); slash != -1 {
			if sz, err := strconv.ParseInt(strings.TrimSpace(cr[slash+1:]), 10, 64); err == nil {
				return sz, nil
			}
		}
	}
	if resp.ContentLength >= 0 {
		return resp.ContentLength, nil
	}
	return -1, errors.New("无法获取文件大小")
}

func (dm *DownloadManager) downloadChunkWithRetry(
	ctx context.Context,
	outFile *os.File,
	task *DownloadTask,
	chunk ChunkState,
	workerID int,
	getURL func(int) string,
	refreshURLs func(),
	buf []byte,
) error {
	expected := chunk.End - chunk.Start + 1
	var lastErr error

	for attempt := 0; attempt < maxChunkRetry; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		targetURL := getURL(workerID + attempt)
		written, statusCode, err := dm.downloadSingleRange(ctx, outFile, task, targetURL, chunk.Start, chunk.End, buf)
		if err == nil && written == expected {
			return nil
		}
		// 回滚本分片失败前计入的实时字节数
		if written > 0 {
			task.liveBytes.Add(-written)
		}
		lastErr = err
		if err == nil {
			lastErr = fmt.Errorf("分片 #%d 字节不完整: 期望 %d 实际 %d", chunk.Index, expected, written)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if statusCode == http.StatusForbidden || statusCode == http.StatusGone || statusCode == http.StatusUnauthorized {
			refreshURLs()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	return lastErr
}

func (dm *DownloadManager) downloadSingleRange(
	ctx context.Context,
	outFile *os.File,
	task *DownloadTask,
	rawURL string,
	start, end int64,
	buf []byte,
) (int64, int, error) {
	cfg := dm.store.Get()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("User-Agent", cfg.UserAgent)
	if ck := buildDownloadCookie(cfg); ck != "" {
		req.Header.Set("Cookie", ck)
	}

	resp, err := dm.httpClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return 0, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	expected := end - start + 1
	var written int64
	offset := start

	for written < expected {
		toRead := int64(len(buf))
		if rem := expected - written; rem < toRead {
			toRead = rem
		}
		n, rerr := resp.Body.Read(buf[:toRead])
		if n > 0 {
			wn, werr := outFile.WriteAt(buf[:n], offset)
			if werr != nil {
				return written, resp.StatusCode, werr
			}
			offset += int64(wn)
			written += int64(wn)
			task.liveBytes.Add(int64(wn))
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return written, resp.StatusCode, rerr
		}
	}

	return written, resp.StatusCode, nil
}

func buildDownloadCookie(cfg AppConfig) string {
	if strings.TrimSpace(cfg.RawCookie) != "" {
		return strings.TrimSpace(cfg.RawCookie)
	}
	if strings.TrimSpace(cfg.BDUSS) == "" {
		return ""
	}
	cookie := "BDUSS=" + strings.TrimSpace(cfg.BDUSS)
	if strings.TrimSpace(cfg.STOKEN) != "" {
		cookie += "; STOKEN=" + strings.TrimSpace(cfg.STOKEN)
	}
	return cookie
}
