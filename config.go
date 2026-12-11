package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	defaultUA          = "netdisk;P2SP;3.0.0.8;netdisk;11.12.3;PC;PC-Windows;android-android;11.0;JSbridge4.4.0"
	defaultAppID       = "250528"
	defaultThreads     = 8
	defaultMaxParallel = 2
	defaultSessionDays = 7
)

type AppConfig struct {
	// 安全认证配置
	Initialized   bool   `json:"initialized"`
	Username      string `json:"username"`
	PasswordSalt  string `json:"password_salt"`
	PasswordHash  string `json:"password_hash"`
	SessionSecret string `json:"session_secret"`
	SessionDays   int    `json:"session_days"`

	// 百度网盘凭据
	BDUSS     string `json:"bduss"`
	STOKEN    string `json:"stoken"`
	RawCookie string `json:"raw_cookie,omitempty"`

	// 下载引擎与路径配置
	DownloadDir     string `json:"download_dir"`
	ThreadsPerTask  int    `json:"threads_per_task"`
	MaxParallelTask int    `json:"max_parallel_task"`
	AppID           string `json:"app_id"`
	UserAgent       string `json:"user_agent"`
}

type ConfigStore struct {
	mu          sync.RWMutex
	path        string
	defaultDir  string
	cfg         AppConfig
}

func newConfigStore(path, defaultDownloadDir string) (*ConfigStore, error) {
	s := &ConfigStore{
		path:       path,
		defaultDir: defaultDownloadDir,
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ConfigStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.cfg = AppConfig{
				Initialized:     false,
				SessionSecret:   randomHex(32),
				SessionDays:     defaultSessionDays,
				DownloadDir:     s.defaultDir,
				ThreadsPerTask:  defaultThreads,
				MaxParallelTask: defaultMaxParallel,
				AppID:           defaultAppID,
				UserAgent:       defaultUA,
			}
			return s.saveLocked()
		}
		return err
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		cfg = AppConfig{
			Initialized:     false,
			SessionSecret:   randomHex(32),
			SessionDays:     defaultSessionDays,
			DownloadDir:     s.defaultDir,
			ThreadsPerTask:  defaultThreads,
			MaxParallelTask: defaultMaxParallel,
			AppID:           defaultAppID,
			UserAgent:       defaultUA,
		}
	}

	if cfg.SessionSecret == "" {
		cfg.SessionSecret = randomHex(32)
	}
	if cfg.SessionDays <= 0 || cfg.SessionDays > 365 {
		cfg.SessionDays = defaultSessionDays
	}
	if cfg.Username == "" || cfg.PasswordHash == "" || cfg.PasswordSalt == "" {
		cfg.Initialized = false
	}
	if cfg.DownloadDir == "" {
		cfg.DownloadDir = s.defaultDir
	}
	if cfg.ThreadsPerTask < 1 || cfg.ThreadsPerTask > 16 {
		cfg.ThreadsPerTask = defaultThreads
	}
	if cfg.MaxParallelTask < 1 || cfg.MaxParallelTask > 5 {
		cfg.MaxParallelTask = defaultMaxParallel
	}
	if cfg.AppID == "" {
		cfg.AppID = defaultAppID
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = defaultUA
	}

	s.cfg = cfg
	return s.saveLocked()
}

func (s *ConfigStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *ConfigStore) Get() AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *ConfigStore) Update(fn func(*AppConfig) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.cfg); err != nil {
		return err
	}
	return s.saveLocked()
}
