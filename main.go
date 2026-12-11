package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Server struct {
	store *ConfigStore
	auth  *AuthManager
	baidu *BaiduClient
	dl    *DownloadManager
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *Server) requireAuthAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.store.Get().Initialized {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先完成管理员密码初始化"})
			return
		}
		if _, ok := s.auth.validateSession(r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "登录已失效，请重新登录"})
			return
		}
		next(w, r)
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/setup", s.auth.handleSetup)
	mux.HandleFunc("/login", s.auth.handleLogin)
	mux.HandleFunc("/logout", func(w http.ResponseWriter, r *http.Request) {
		clearAuthCookie(w, r)
		http.Redirect(w, r, "/login", http.StatusFound)
	})

	// 受保护主页面
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if !s.store.Get().Initialized {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		if _, ok := s.auth.validateSession(r); !ok {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, appIndexHTML)
	})

	// 受保护 API
	mux.HandleFunc("/api/account", s.requireAuthAPI(s.handleAccount))
	mux.HandleFunc("/api/account/bind", s.requireAuthAPI(s.handleBindBaidu))
	mux.HandleFunc("/api/qr/create", s.requireAuthAPI(s.handleQRCreate))
	mux.HandleFunc("/api/qr/status", s.requireAuthAPI(s.handleQRStatus))
	mux.HandleFunc("/api/files", s.requireAuthAPI(s.handleFiles))
	mux.HandleFunc("/api/search", s.requireAuthAPI(s.handleSearch))
	mux.HandleFunc("/api/tasks", s.requireAuthAPI(s.handleTasks))
	mux.HandleFunc("/api/tasks/add", s.requireAuthAPI(s.handleAddTasks))
	mux.HandleFunc("/api/tasks/action", s.requireAuthAPI(s.handleTaskAction))
	mux.HandleFunc("/api/settings", s.requireAuthAPI(s.handleSettings))
	mux.HandleFunc("/api/security", s.requireAuthAPI(s.handleSecurity))
	mux.HandleFunc("/api/local/dirs", s.requireAuthAPI(s.handleLocalDirs))
	mux.HandleFunc("/api/local/mkdir", s.requireAuthAPI(s.handleLocalMkdir))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	info := s.baidu.GetAccountInfo(r.Context())
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleBindBaidu(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		BDUSS  string `json:"bduss"`
		STOKEN string `json:"stoken"`
		Clear  bool   `json:"clear"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式无效"})
		return
	}

	if req.Clear {
		_ = s.store.Update(func(c *AppConfig) error {
			c.BDUSS = ""
			c.STOKEN = ""
			c.RawCookie = ""
			return nil
		})
		writeJSON(w, http.StatusOK, BaiduAccountInfo{Bound: false})
		return
	}

	// 支持用户直接粘贴整段 Cookie 字符串，并自动通过 pan.baidu.com 补全 STOKEN
	bduss, stoken := extractBaiduCredentials(req.BDUSS, req.STOKEN)
	if bduss == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "BDUSS 不能为空"})
		return
	}

	if err := s.baidu.bootstrapPanSessionFromBDUSS(r.Context(), nil, bduss, stoken); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.baidu.GetAccountInfo(r.Context()))
}

func (s *Server) handleQRCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	sess, err := s.baidu.CreateQRSession(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleQRStatus(w http.ResponseWriter, r *http.Request) {
	sign := strings.TrimSpace(r.URL.Query().Get("sign"))
	if sign == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing sign"})
		return
	}
	writeJSON(w, http.StatusOK, s.baidu.GetQRStatus(sign))
}

func extractBaiduCredentials(rawBDUSS, rawSTOKEN string) (string, string) {
	bduss := strings.TrimSpace(rawBDUSS)
	stoken := strings.TrimSpace(rawSTOKEN)

	// 如果用户把整个 Cookie 字符串粘贴进了 BDUSS 输入框，自动解析
	if strings.Contains(bduss, "BDUSS=") {
		for _, part := range strings.Split(bduss, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) != 2 {
				continue
			}
			k := strings.TrimSpace(kv[0])
			v := strings.TrimSpace(kv[1])
			if k == "BDUSS" && v != "" {
				bduss = v
			} else if k == "STOKEN" && v != "" && stoken == "" {
				stoken = v
			}
		}
	}
	bduss = strings.TrimPrefix(bduss, "BDUSS=")
	stoken = strings.TrimPrefix(stoken, "STOKEN=")
	return strings.TrimSpace(bduss), strings.TrimSpace(stoken)
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = "/"
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	files, hasMore, err := s.baidu.ListDir(r.Context(), dir, page, 200)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":      dir,
		"page":     page,
		"has_more": hasMore,
		"files":    files,
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请输入搜索关键词"})
		return
	}
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = "/"
	}
	files, err := s.baidu.Search(r.Context(), key, dir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	tasks, totalSpeed := s.dl.ListTasks()
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks":        tasks,
		"total_speed":  totalSpeed,
		"download_dir": s.store.Get().DownloadDir,
	})
}

func (s *Server) handleAddTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		SaveDir    string `json:"save_dir"`
		SetDefault bool   `json:"set_default"`
		Items      []struct {
			Path  string `json:"path"`
			Name  string `json:"name"`
			Size  int64  `json:"size"`
			IsDir int    `json:"isdir"`
		} `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请选择要下载的文件或文件夹"})
		return
	}

	targetSaveDir := strings.TrimSpace(req.SaveDir)
	if targetSaveDir != "" {
		if err := os.MkdirAll(targetSaveDir, 0755); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "目标保存目录无法创建: " + err.Error()})
			return
		}
		if !checkDirWritable(targetSaveDir) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "目标保存目录不可写，请检查路径或权限"})
			return
		}
		if req.SetDefault {
			_ = s.store.Update(func(c *AppConfig) error {
				c.DownloadDir = targetSaveDir
				return nil
			})
		}
	}

	added := 0
	for _, item := range req.Items {
		if item.IsDir == 1 {
			// 递归收集文件夹下所有文件（单次最多 500 个，防止误点根目录刷爆队列）
			files, err := s.baidu.CollectDirFiles(r.Context(), item.Path, 500)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "展开文件夹失败: " + err.Error()})
				return
			}
			baseParent := path.Dir(strings.TrimSuffix(item.Path, "/"))
			for _, f := range files {
				relDir := path.Dir(f.Path)
				if baseParent != "/" && strings.HasPrefix(relDir, baseParent) {
					relDir = strings.TrimPrefix(relDir, baseParent)
				}
				if _, err := s.dl.AddTask(f.Path, f.ServerFilename, f.Size, relDir, targetSaveDir); err == nil {
					added++
				}
			}
		} else {
			if _, err := s.dl.AddTask(item.Path, item.Name, item.Size, "", targetSaveDir); err == nil {
				added++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

func (s *Server) handleTaskAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Action      string `json:"action"`
		ID          string `json:"id"`
		RemoveFiles bool   `json:"remove_files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	var err error
	switch req.Action {
	case "pause":
		err = s.dl.PauseTask(req.ID)
	case "resume":
		err = s.dl.ResumeTask(req.ID)
	case "delete":
		err = s.dl.DeleteTask(req.ID, req.RemoveFiles)
	case "clear_completed":
		n := s.dl.ClearCompleted()
		writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
		return
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "未知操作"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		cfg := s.store.Get()
		dirWritable := checkDirWritable(cfg.DownloadDir)
		writeJSON(w, http.StatusOK, map[string]any{
			"username":          cfg.Username,
			"session_days":      cfg.SessionDays,
			"download_dir":      cfg.DownloadDir,
			"dir_writable":      dirWritable,
			"threads_per_task":  cfg.ThreadsPerTask,
			"max_parallel_task": cfg.MaxParallelTask,
			"app_id":            cfg.AppID,
			"user_agent":        cfg.UserAgent,
		})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		DownloadDir     string `json:"download_dir"`
		ThreadsPerTask  int    `json:"threads_per_task"`
		MaxParallelTask int    `json:"max_parallel_task"`
		AppID           string `json:"app_id"`
		UserAgent       string `json:"user_agent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	dir := strings.TrimSpace(req.DownloadDir)
	if dir == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "下载目录不能为空"})
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "下载目录无法创建或不可访问: " + err.Error()})
		return
	}
	if !checkDirWritable(dir) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "该下载目录当前不可写入，请检查路径或挂载权限"})
		return
	}

	err := s.store.Update(func(c *AppConfig) error {
		c.DownloadDir = dir
		if req.ThreadsPerTask >= 1 && req.ThreadsPerTask <= 16 {
			c.ThreadsPerTask = req.ThreadsPerTask
		}
		if req.MaxParallelTask >= 1 && req.MaxParallelTask <= 5 {
			c.MaxParallelTask = req.MaxParallelTask
		}
		if strings.TrimSpace(req.AppID) != "" {
			c.AppID = strings.TrimSpace(req.AppID)
		}
		if strings.TrimSpace(req.UserAgent) != "" {
			c.UserAgent = strings.TrimSpace(req.UserAgent)
		}
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func checkDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return false
	}
	testFile := filepath.Join(dir, ".bdwebdl_write_test_"+randomHex(4))
	f, err := os.OpenFile(testFile, os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(testFile)
	return true
}

func (s *Server) handleSecurity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Action      string `json:"action"`
		OldPassword string `json:"old_password"`
		NewUsername string `json:"new_username"`
		NewPassword string `json:"new_password"`
		SessionDays int    `json:"session_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	if req.Action == "revoke_all" {
		_ = s.store.Update(func(c *AppConfig) error {
			c.SessionSecret = randomHex(32)
			return nil
		})
		clearAuthCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "relogin": true})
		return
	}

	cfg := s.store.Get()
	if !verifyPassword(req.OldPassword, cfg.PasswordSalt, cfg.PasswordHash) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "当前密码不正确"})
		return
	}
	newUser := strings.TrimSpace(req.NewUsername)
	if newUser == "" {
		newUser = cfg.Username
	}
	if len(newUser) < 2 || len(newUser) > 32 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "用户名长度需在 2 到 32 之间"})
		return
	}
	if req.NewPassword != "" && (len(req.NewPassword) < 6 || len(req.NewPassword) > 128) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "新密码至少 6 位"})
		return
	}

	_ = s.store.Update(func(c *AppConfig) error {
		c.Username = newUser
		if req.NewPassword != "" {
			salt, hash := hashPassword(req.NewPassword)
			c.PasswordSalt = salt
			c.PasswordHash = hash
		}
		if req.SessionDays >= 1 && req.SessionDays <= 90 {
			c.SessionDays = req.SessionDays
		}
		c.SessionSecret = randomHex(32)
		return nil
	})
	token, exp, err := s.auth.createSessionToken(newUser)
	if err == nil {
		setAuthCookie(w, r, token, exp)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type localDirItem struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Hidden bool   `json:"hidden"`
}

type dirShortcut struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func (s *Server) handleLocalDirs(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	reqPath := strings.TrimSpace(r.URL.Query().Get("path"))
	showHidden := r.URL.Query().Get("show_hidden") == "1"

	if reqPath == "" {
		if st, err := os.Stat(cfg.DownloadDir); err == nil && st.IsDir() {
			reqPath = cfg.DownloadDir
		} else if st, err := os.Stat("/share"); err == nil && st.IsDir() {
			reqPath = "/share"
		} else if st, err := os.Stat("/mnt"); err == nil && st.IsDir() {
			reqPath = "/mnt"
		} else {
			reqPath = "/"
		}
	}
	cleanPath := filepath.Clean(reqPath)

	entries, err := os.ReadDir(cleanPath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无法打开目录: " + err.Error()})
		return
	}

	dirs := make([]localDirItem, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		isHidden := strings.HasPrefix(name, ".")
		// 在 /share/external 下始终展示 .nd 远程装载目录，方便直达远程盘
		if isHidden && !showHidden && !(cleanPath == "/share/external" && name == ".nd") {
			continue
		}
		fullPath := filepath.Join(cleanPath, name)
		// 必须使用 os.Stat 跟随威联通 /share/* 符号链接，判断目标是否为目录
		st, statErr := os.Stat(fullPath)
		if statErr != nil || !st.IsDir() {
			continue
		}
		dirs = append(dirs, localDirItem{
			Name:   name,
			Path:   fullPath,
			Hidden: isHidden,
		})
	}

	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})

	parent := filepath.Dir(cleanPath)
	if parent == cleanPath {
		parent = ""
	}

	shortcuts := make([]dirShortcut, 0, 6)
	seen := make(map[string]bool)
	addShortcut := func(label, p string) {
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			seen[p] = true
			shortcuts = append(shortcuts, dirShortcut{Label: label, Path: p})
		}
	}
	if cfg.DownloadDir != "" {
		addShortcut("⭐ 默认目录", cfg.DownloadDir)
	}
	addShortcut("📂 共享根目录 (/share)", "/share")
	addShortcut("🌐 远程装载 (.nd)", "/share/external/.nd/0")
	addShortcut("⬇️ Download", "/share/Download")
	addShortcut("📁 Public", "/share/Public")
	// OpenWrt / iStoreOS 常见硬盘挂载根目录与子盘自动快捷入口
	addShortcut("💾 挂载磁盘 (/mnt)", "/mnt")
	if mntEntries, merr := os.ReadDir("/mnt"); merr == nil {
		count := 0
		for _, me := range mntEntries {
			if strings.HasPrefix(me.Name(), ".") {
				continue
			}
			mp := filepath.Join("/mnt", me.Name())
			if st, err := os.Stat(mp); err == nil && st.IsDir() {
				addShortcut("💽 "+me.Name(), mp)
				count++
				if count >= 4 {
					break
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"current":   cleanPath,
		"parent":    parent,
		"writable":  checkDirWritable(cleanPath),
		"dirs":      dirs,
		"shortcuts": shortcuts,
	})
}

func (s *Server) handleLocalMkdir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式无效"})
		return
	}
	parent := filepath.Clean(strings.TrimSpace(req.Parent))
	name := strings.TrimSpace(req.Name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:*?"<>|`) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "文件夹名称包含非法字符"})
		return
	}
	newPath := filepath.Join(parent, name)
	if err := os.MkdirAll(newPath, 0777); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "新建文件夹失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": newPath})
}

func main() {
	listenAddr := flag.String("listen", ":8095", "Web 监听地址")
	dataDir := flag.String("data", "./data", "配置与任务存储目录")
	defaultDL := flag.String("download-dir", "/share/Download/BaiduNetdisk", "默认下载保存目录")
	flag.Parse()

	signal.Ignore(syscall.SIGHUP)

	store, err := newConfigStore(filepath.Join(*dataDir, "config.json"), *defaultDL)
	if err != nil {
		log.Fatalf("初始化配置失败: %v", err)
	}

	auth := newAuthManager(store)
	baidu := newBaiduClient(store)
	dl := newDownloadManager(filepath.Join(*dataDir, "tasks.json"), store, baidu.GetDownloadURLs)

	srv := &Server{
		store: store,
		auth:  auth,
		baidu: baidu,
		dl:    dl,
	}

	httpServer := &http.Server{
		Addr:              *listenAddr,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	log.Printf("BaiduWebDL 原生 Web 客户端已启动: listen=%s data=%s default_dl=%s", *listenAddr, *dataDir, store.Get().DownloadDir)
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatalf("HTTP 服务异常退出: %v", err)
	}
}
