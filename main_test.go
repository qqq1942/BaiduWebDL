package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestChunkedMultiThreadDownloadIntegrity(t *testing.T) {
	// 生成 10.5 MB 随机测试数据（跨越 3 个 4MB 分片），验证多线程并发原位写入字节级 100% 完整
	payload := make([]byte, 10*1024*1024+512*1024+123)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	expectedSum := sha256.Sum256(payload)

	// 模拟支持 HTTP Range 的多节点文件服务器
	fileSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "movie.mkv", time.Now(), bytes.NewReader(payload))
	}))
	defer fileSrv.Close()

	tmpDir := t.TempDir()
	dlDir := filepath.Join(tmpDir, "downloads")
	store, err := newConfigStore(filepath.Join(tmpDir, "config.json"), dlDir)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Update(func(c *AppConfig) error {
		c.ThreadsPerTask = 4
		return nil
	})

	resolver := func(ctx context.Context, remotePath string) ([]string, error) {
		return []string{fileSrv.URL + remotePath, fileSrv.URL + remotePath}, nil
	}
	dm := newDownloadManager(filepath.Join(tmpDir, "tasks.json"), store, resolver)

	snap, err := dm.AddTask("/movies/movie.mkv", "movie.mkv", int64(len(payload)), "4K", "")
	if err != nil {
		t.Fatalf("AddTask failed: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tasks, _ := dm.ListTasks()
		if len(tasks) == 1 && tasks[0].ID == snap.ID {
			if tasks[0].Status == StatusCompleted {
				got, err := os.ReadFile(tasks[0].LocalPath)
				if err != nil {
					t.Fatalf("read downloaded file failed: %v", err)
				}
				if len(got) != len(payload) {
					t.Fatalf("size mismatch: got %d want %d", len(got), len(payload))
				}
				if sha256.Sum256(got) != expectedSum {
					t.Fatalf("sha256 mismatch!")
				}
				return
			}
			if tasks[0].Status == StatusFailed {
				t.Fatalf("task failed: %s", tasks[0].Error)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("download timed out")
}

func TestExtractBaiduCredentials(t *testing.T) {
	b, s := extractBaiduCredentials("BAIDUID=abc; BDUSS=my_bduss_123; STOKEN=my_stoken_456; foo=bar", "")
	if b != "my_bduss_123" || s != "my_stoken_456" {
		t.Fatalf("unexpected credentials: bduss=%q stoken=%q", b, s)
	}
}
