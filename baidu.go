package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"

type BaiduFile struct {
	FSID           int64  `json:"fs_id"`
	Path           string `json:"path"`
	ServerFilename string `json:"server_filename"`
	Size           int64  `json:"size"`
	IsDir          int    `json:"isdir"`
	ServerMtime    int64  `json:"server_mtime"`
	MD5            string `json:"md5"`
}

type BaiduAccountInfo struct {
	Bound      bool   `json:"bound"`
	Username   string `json:"username"`
	VIPType    int    `json:"vip_type"`
	VIPLabel   string `json:"vip_label"`
	QuotaTotal int64  `json:"quota_total"`
	QuotaUsed  int64  `json:"quota_used"`
	Error      string `json:"error,omitempty"`
}

type QRSessionStatus struct {
	Sign       string `json:"sign"`
	Status     string `json:"status"` // waiting | scanned | confirmed | success | expired | cancelled | error
	Message    string `json:"message"`
	ImageData  string `json:"image_data,omitempty"`
	ExpiresAt  int64  `json:"expires_at"`
}

type qrSessionInternal struct {
	sign      string
	imgData   string
	status    string
	message   string
	expiresAt time.Time
	jar       *cookiejar.Jar
	cancelFn  context.CancelFunc
}

type BaiduClient struct {
	store      *ConfigStore
	httpClient *http.Client

	qrMu       sync.Mutex
	qrSessions map[string]*qrSessionInternal
}

func newBaiduClient(store *ConfigStore) *BaiduClient {
	return &BaiduClient{
		store: store,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
		},
		qrSessions: make(map[string]*qrSessionInternal),
	}
}

func (b *BaiduClient) cookieHeader(cfg AppConfig) string {
	if strings.TrimSpace(cfg.RawCookie) != "" {
		return strings.TrimSpace(cfg.RawCookie)
	}
	bduss := strings.TrimSpace(cfg.BDUSS)
	stoken := strings.TrimSpace(cfg.STOKEN)
	if stoken != "" {
		return fmt.Sprintf("BDUSS=%s; STOKEN=%s", bduss, stoken)
	}
	return fmt.Sprintf("BDUSS=%s", bduss)
}

func (b *BaiduClient) doJSON(ctx context.Context, rawURL string, usePCSUA bool, out any) error {
	cfg := b.store.Get()
	if strings.TrimSpace(cfg.BDUSS) == "" && strings.TrimSpace(cfg.RawCookie) == "" {
		return errors.New("尚未绑定百度网盘账号，请先在「百度账号」页面扫码登录")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Cookie", b.cookieHeader(cfg))
	if usePCSUA {
		req.Header.Set("User-Agent", cfg.UserAgent)
	} else {
		req.Header.Set("User-Agent", browserUA)
		req.Header.Set("Referer", "https://pan.baidu.com/disk/main")
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("百度接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析百度返回数据失败: %w", err)
	}
	return nil
}

// ============================================================
// 百度官方 Passport 手机 App 扫码登录流程
// ============================================================

func (b *BaiduClient) CreateQRSession(ctx context.Context) (*QRSessionStatus, error) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}

	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	qrAPI := fmt.Sprintf("https://passport.baidu.com/v2/api/getqrcode?lp=pc&qrloginfrom=pc&apiver=v3&tt=%s&tpl=netdisk", ts)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qrAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://pan.baidu.com/")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求百度二维码失败: %w", err)
	}
	defer resp.Body.Close()

	var qrResp struct {
		Errno  int    `json:"errno"`
		Sign   string `json:"sign"`
		ImgURL string `json:"imgurl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&qrResp); err != nil {
		return nil, fmt.Errorf("解析二维码响应失败: %w", err)
	}
	if qrResp.Errno != 0 || qrResp.Sign == "" || qrResp.ImgURL == "" {
		return nil, fmt.Errorf("获取二维码失败 (errno=%d)", qrResp.Errno)
	}

	imgURL := qrResp.ImgURL
	if !strings.HasPrefix(imgURL, "http://") && !strings.HasPrefix(imgURL, "https://") {
		imgURL = "https://" + strings.TrimPrefix(imgURL, "//")
	}

	imgReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, err
	}
	imgReq.Header.Set("User-Agent", browserUA)
	imgReq.Header.Set("Referer", "https://pan.baidu.com/")
	imgResp, err := client.Do(imgReq)
	if err != nil {
		return nil, fmt.Errorf("拉取二维码图片失败: %w", err)
	}
	defer imgResp.Body.Close()
	imgBytes, err := io.ReadAll(io.LimitReader(imgResp.Body, 512*1024))
	if err != nil || len(imgBytes) < 32 {
		return nil, errors.New("二维码图片数据无效")
	}

	imgDataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imgBytes)
	pollCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)

	sess := &qrSessionInternal{
		sign:      qrResp.Sign,
		imgData:   imgDataURI,
		status:    "waiting",
		message:   "请使用手机「百度网盘 App」扫一扫登录",
		expiresAt: time.Now().Add(3 * time.Minute),
		jar:       jar,
		cancelFn:  cancel,
	}

	b.qrMu.Lock()
	// 清理旧会话，避免内存堆积
	for k, old := range b.qrSessions {
		if time.Now().After(old.expiresAt) || len(b.qrSessions) >= 5 {
			if old.cancelFn != nil {
				old.cancelFn()
			}
			delete(b.qrSessions, k)
		}
	}
	b.qrSessions[sess.sign] = sess
	b.qrMu.Unlock()

	go b.pollQRSession(pollCtx, sess)

	return &QRSessionStatus{
		Sign:      sess.sign,
		Status:    sess.status,
		Message:   sess.message,
		ImageData: sess.imgData,
		ExpiresAt: sess.expiresAt.Unix(),
	}, nil
}

func (b *BaiduClient) GetQRStatus(sign string) *QRSessionStatus {
	b.qrMu.Lock()
	defer b.qrMu.Unlock()
	sess, ok := b.qrSessions[sign]
	if !ok {
		return &QRSessionStatus{
			Sign:    sign,
			Status:  "expired",
			Message: "二维码已过期，请点击刷新",
		}
	}
	return &QRSessionStatus{
		Sign:      sess.sign,
		Status:    sess.status,
		Message:   sess.message,
		ExpiresAt: sess.expiresAt.Unix(),
	}
}

func (b *BaiduClient) setQRState(sess *qrSessionInternal, status, msg string) {
	b.qrMu.Lock()
	sess.status = status
	sess.message = msg
	b.qrMu.Unlock()
}

func (b *BaiduClient) pollQRSession(ctx context.Context, sess *qrSessionInternal) {
	defer sess.cancelFn()
	pollClient := &http.Client{
		Jar:     sess.jar,
		Timeout: 35 * time.Second,
	}

	for {
		if ctx.Err() != nil {
			b.qrMu.Lock()
			if sess.status == "waiting" || sess.status == "scanned" {
				sess.status = "expired"
				sess.message = "二维码已超时失效，请点击刷新重新生成"
			}
			b.qrMu.Unlock()
			return
		}

		ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
		pollURL := fmt.Sprintf("https://passport.baidu.com/channel/unicast?channel_id=%s&tpl=netdisk&apiver=v3&tt=%s",
			url.QueryEscape(sess.sign), ts)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		if err != nil {
			b.setQRState(sess, "error", err.Error())
			return
		}
		req.Header.Set("User-Agent", browserUA)
		req.Header.Set("Referer", "https://pan.baidu.com/")

		resp, err := pollClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				continue
			}
			// 单次长轮询超时或网络抖动，短暂间隔后重试
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
				continue
			}
		}

		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()

		trimmed := strings.TrimSpace(string(bodyBytes))
		trimmed = strings.TrimSuffix(trimmed, ";")
		if strings.HasPrefix(trimmed, "(") && strings.HasSuffix(trimmed, ")") {
			trimmed = trimmed[1 : len(trimmed)-1]
		}

		var uniResp struct {
			Errno    int    `json:"errno"`
			ChannelV string `json:"channel_v"`
		}
		if err := json.Unmarshal([]byte(trimmed), &uniResp); err != nil {
			time.Sleep(1 * time.Second)
			continue
		}

		if uniResp.Errno == 1 {
			// 长轮询自然超时，无人扫码，继续下一轮
			continue
		}
		if uniResp.Errno != 0 {
			b.setQRState(sess, "expired", fmt.Sprintf("二维码状态失效 (errno=%d)，请刷新重试", uniResp.Errno))
			return
		}

		var chv struct {
			Status int    `json:"status"`
			V      string `json:"v"`
		}
		if err := json.Unmarshal([]byte(uniResp.ChannelV), &chv); err != nil {
			continue
		}

		switch chv.Status {
		case 1:
			b.setQRState(sess, "scanned", "📱 已扫码！请在手机百度网盘 App 中点击「确认登录」")
		case 2:
			b.setQRState(sess, "cancelled", "已在手机端取消登录，请刷新二维码重试")
			return
		case 0:
			if chv.V == "" {
				b.setQRState(sess, "error", "未收到百度登录凭证，请刷新重试")
				return
			}
			b.setQRState(sess, "confirmed", "已确认登录，正在自动换取网盘完整凭据…")
			if err := b.completeQRLogin(sess, chv.V); err != nil {
				log.Printf("扫码换取网盘凭据失败: %v", err)
				b.setQRState(sess, "error", "换取网盘凭据失败："+err.Error())
				return
			}
			b.setQRState(sess, "success", "✅ 百度网盘账号绑定成功！")
			return
		}
	}
}

func (b *BaiduClient) completeQRLogin(sess *qrSessionInternal, tempV string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := &http.Client{
		Jar:     sess.jar,
		Timeout: 25 * time.Second,
	}

	nowMs := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nowSec := strconv.FormatInt(time.Now().Unix(), 10)
	loginURL := fmt.Sprintf(
		"https://passport.baidu.com/v3/login/main/qrbdusslogin?v=%s&bduss=%s&u=%s&loginVersion=v4&qrcode=1&tpl=netdisk&apiver=v3&tt=%s&alg=v3&time=%s",
		nowMs,
		url.QueryEscape(tempV),
		url.QueryEscape("https://pan.baidu.com/disk/main"),
		nowMs,
		nowSec,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://pan.baidu.com/")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("qrbdusslogin 请求失败: %w", err)
	}
	loginBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	resp.Body.Close()

	// 先从 CookieJar 找 BDUSS，若未直接 Set-Cookie 则尝试从响应 JSON 中提取
	bduss := findCookieInJar(sess.jar, "https://passport.baidu.com", "BDUSS")
	if bduss == "" {
		bduss = findCookieInJar(sess.jar, "https://pan.baidu.com", "BDUSS")
	}
	if bduss == "" {
		// 解析响应中的 session.bduss（百度 v3 有时将单引号替换为双引号后返回）
		clean := strings.ReplaceAll(string(loginBody), "'", "\"")
		var parsed struct {
			Data struct {
				Session struct {
					BDUSS  string `json:"bduss"`
					STOKEN string `json:"stoken"`
				} `json:"session"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(clean), &parsed) == nil && parsed.Data.Session.BDUSS != "" {
			bduss = parsed.Data.Session.BDUSS
		}
	}
	if bduss == "" {
		// 部分场景 tempV 本身就是可用 BDUSS
		bduss = tempV
	}

	return b.bootstrapPanSessionFromBDUSS(ctx, sess.jar, bduss, "")
}

// 用 BDUSS 自动经过 pan.baidu.com 认证重定向，换取完整 STOKEN 与全套 pan.baidu.com Cookie
func (b *BaiduClient) bootstrapPanSessionFromBDUSS(ctx context.Context, jar *cookiejar.Jar, bduss, initStoken string) error {
	if jar == nil {
		jar, _ = cookiejar.New(nil)
	}
	bduss = strings.TrimSpace(bduss)
	initStoken = strings.TrimSpace(initStoken)
	if bduss == "" {
		return errors.New("BDUSS 不能为空")
	}

	baiduRoot, _ := url.Parse("https://baidu.com")
	panURL, _ := url.Parse("https://pan.baidu.com")
	seedCookies := []*http.Cookie{
		{Name: "BDUSS", Value: bduss, Domain: ".baidu.com", Path: "/"},
	}
	if initStoken != "" {
		seedCookies = append(seedCookies, &http.Cookie{Name: "STOKEN", Value: initStoken, Domain: ".pan.baidu.com", Path: "/"})
	}
	jar.SetCookies(baiduRoot, seedCookies)
	jar.SetCookies(panURL, seedCookies)

	client := &http.Client{Jar: jar, Timeout: 25 * time.Second}

	// 依次触发 passport -> pan.baidu.com 跳转以自动种下 STOKEN / PANPSC / SCRC
	bootstrapURLs := []string{
		"https://passport.baidu.com/v3/login/api/auth/?return_type=5&tpl=netdisk&u=" + url.QueryEscape("https://pan.baidu.com/disk/main"),
		"https://pan.baidu.com/disk/main",
		"https://pan.baidu.com/api/loginStatus?clienttype=0&app_id=250528&web=1",
	}
	for _, u := range bootstrapURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", browserUA)
		req.Header.Set("Referer", "https://pan.baidu.com/")
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
			resp.Body.Close()
		}
	}

	// 汇总 pan.baidu.com 下的完整 Cookie
	cookieMap := make(map[string]string)
	for _, c := range jar.Cookies(baiduRoot) {
		if c.Value != "" {
			cookieMap[c.Name] = c.Value
		}
	}
	for _, c := range jar.Cookies(panURL) {
		if c.Value != "" {
			cookieMap[c.Name] = c.Value
		}
	}
	cookieMap["BDUSS"] = bduss
	if initStoken != "" && cookieMap["STOKEN"] == "" {
		cookieMap["STOKEN"] = initStoken
	}

	finalStoken := cookieMap["STOKEN"]
	parts := make([]string, 0, len(cookieMap))
	for k, v := range cookieMap {
		parts = append(parts, k+"="+v)
	}
	rawCookie := strings.Join(parts, "; ")

	// 先临时写入验证 quota 接口，失败则回滚
	oldCfg := b.store.Get()
	_ = b.store.Update(func(c *AppConfig) error {
		c.BDUSS = bduss
		c.STOKEN = finalStoken
		c.RawCookie = rawCookie
		return nil
	})

	info := b.GetAccountInfo(ctx)
	if info.Error != "" {
		_ = b.store.Update(func(c *AppConfig) error {
			c.BDUSS = oldCfg.BDUSS
			c.STOKEN = oldCfg.STOKEN
			c.RawCookie = oldCfg.RawCookie
			return nil
		})
		return errors.New(info.Error)
	}
	return nil
}

func findCookieInJar(jar *cookiejar.Jar, rawURL, name string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	for _, c := range jar.Cookies(u) {
		if c.Name == name && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

// ============================================================
// 网盘业务接口
// ============================================================

func (b *BaiduClient) GetAccountInfo(ctx context.Context) BaiduAccountInfo {
	cfg := b.store.Get()
	if strings.TrimSpace(cfg.BDUSS) == "" && strings.TrimSpace(cfg.RawCookie) == "" {
		return BaiduAccountInfo{Bound: false}
	}

	info := BaiduAccountInfo{Bound: true, VIPLabel: "普通用户"}

	var quotaResp struct {
		Errno int   `json:"errno"`
		Total int64 `json:"total"`
		Used  int64 `json:"used"`
	}
	if err := b.doJSON(ctx, "https://pan.baidu.com/api/quota?checkfree=1&checkexpire=1", false, &quotaResp); err != nil {
		info.Error = err.Error()
		return info
	}
	if quotaResp.Errno != 0 {
		info.Error = fmt.Sprintf("登录凭据无效或已过期 (errno=%d)", quotaResp.Errno)
		return info
	}
	info.QuotaTotal = quotaResp.Total
	info.QuotaUsed = quotaResp.Used

	var loginResp struct {
		Errno     int `json:"errno"`
		LoginInfo struct {
			Username string `json:"username"`
			VIPType  int    `json:"vip_type"`
		} `json:"login_info"`
	}
	if err := b.doJSON(ctx, "https://pan.baidu.com/api/loginStatus?clienttype=0&app_id=250528&web=1", false, &loginResp); err == nil && loginResp.Errno == 0 {
		info.Username = loginResp.LoginInfo.Username
		info.VIPType = loginResp.LoginInfo.VIPType
	}

	if info.Username == "" {
		var uinfoResp struct {
			Errno       int    `json:"errno"`
			BaiduName   string `json:"baidu_name"`
			NetdiskName string `json:"netdisk_name"`
			VIPType     int    `json:"vip_type"`
		}
		if err := b.doJSON(ctx, "https://pan.baidu.com/rest/2.0/xpan/nas?method=uinfo", false, &uinfoResp); err == nil && uinfoResp.Errno == 0 {
			if uinfoResp.NetdiskName != "" {
				info.Username = uinfoResp.NetdiskName
			} else {
				info.Username = uinfoResp.BaiduName
			}
			if uinfoResp.VIPType > info.VIPType {
				info.VIPType = uinfoResp.VIPType
			}
		}
	}

	switch info.VIPType {
	case 2:
		info.VIPLabel = "SVIP 超级会员"
	case 1:
		info.VIPLabel = "VIP 会员"
	default:
		info.VIPLabel = "普通用户"
	}
	if info.Username == "" {
		info.Username = "已绑定账号"
	}
	return info
}

func (b *BaiduClient) ListDir(ctx context.Context, dir string, page, num int) ([]BaiduFile, bool, error) {
	if dir == "" {
		dir = "/"
	}
	if page < 1 {
		page = 1
	}
	if num < 1 || num > 500 {
		num = 200
	}
	q := url.Values{}
	q.Set("dir", dir)
	q.Set("order", "time")
	q.Set("desc", "1")
	q.Set("page", strconv.Itoa(page))
	q.Set("num", strconv.Itoa(num))
	q.Set("web", "1")
	q.Set("showempty", "0")

	var resp struct {
		Errno int         `json:"errno"`
		List  []BaiduFile `json:"list"`
	}
	if err := b.doJSON(ctx, "https://pan.baidu.com/api/list?"+q.Encode(), false, &resp); err != nil {
		return nil, false, err
	}
	if resp.Errno != 0 {
		return nil, false, fmt.Errorf("列目录失败 (errno=%d)，请重新扫码绑定账号", resp.Errno)
	}
	hasMore := len(resp.List) >= num
	return resp.List, hasMore, nil
}

func (b *BaiduClient) Search(ctx context.Context, keyword string, dir string) ([]BaiduFile, error) {
	if dir == "" {
		dir = "/"
	}
	q := url.Values{}
	q.Set("key", keyword)
	q.Set("dir", dir)
	q.Set("recursion", "1")
	q.Set("page", "1")
	q.Set("num", "100")
	q.Set("web", "1")

	var resp struct {
		Errno int         `json:"errno"`
		List  []BaiduFile `json:"list"`
	}
	if err := b.doJSON(ctx, "https://pan.baidu.com/api/search?"+q.Encode(), false, &resp); err != nil {
		return nil, err
	}
	if resp.Errno != 0 {
		return nil, fmt.Errorf("搜索失败 (errno=%d)", resp.Errno)
	}
	return resp.List, nil
}

func (b *BaiduClient) CollectDirFiles(ctx context.Context, dir string, maxFiles int) ([]BaiduFile, error) {
	var result []BaiduFile
	var walk func(cur string) error
	walk = func(cur string) error {
		page := 1
		for {
			files, hasMore, err := b.ListDir(ctx, cur, page, 200)
			if err != nil {
				return err
			}
			for _, f := range files {
				if f.IsDir == 1 {
					if err := walk(f.Path); err != nil {
						return err
					}
				} else {
					result = append(result, f)
					if maxFiles > 0 && len(result) >= maxFiles {
						return nil
					}
				}
			}
			if !hasMore || (maxFiles > 0 && len(result) >= maxFiles) {
				break
			}
			page++
		}
		return nil
	}
	err := walk(dir)
	return result, err
}

func (b *BaiduClient) GetDownloadURLs(ctx context.Context, remotePath string) ([]string, error) {
	cfg := b.store.Get()
	q := url.Values{}
	q.Set("method", "locatedownload")
	q.Set("app_id", cfg.AppID)
	q.Set("ver", "4.0")
	q.Set("path", remotePath)

	var locResp struct {
		ErrorCode int    `json:"error_code"`
		ErrorMsg  string `json:"error_msg"`
		URLs      []struct {
			URL string `json:"url"`
		} `json:"urls"`
	}

	locErr := b.doJSON(ctx, "https://d.pcs.baidu.com/rest/2.0/pcs/file?"+q.Encode(), true, &locResp)
	if locErr == nil && locResp.ErrorCode == 0 && len(locResp.URLs) > 0 {
		urls := make([]string, 0, len(locResp.URLs))
		for _, item := range locResp.URLs {
			u := strings.TrimSpace(item.URL)
			if u != "" {
				urls = append(urls, u)
			}
		}
		if len(urls) > 0 {
			return urls, nil
		}
	}

	q2 := url.Values{}
	q2.Set("method", "download")
	q2.Set("app_id", cfg.AppID)
	q2.Set("path", remotePath)
	fallback := "https://d.pcs.baidu.com/rest/2.0/pcs/file?" + q2.Encode()
	return []string{fallback}, nil
}
