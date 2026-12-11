# BaiduWebDL · 百度网盘极速 Web 版（威联通 QPKG / iStoreOS）

一个轻量、零 VNC、零 Docker 依赖的纯原生 Web 百度网盘 NAS / 软路由下载客户端，使用纯 Go 标准库编写（单文件静态二进制，约 6 MB，安装包仅 ~2.5 MB），原生支持 **威联通（QNAP QTS / QuTS hero x86_64）** 与 **iStoreOS / OpenWrt（x86_64 & ARM64）**。

## 核心特性

- **公网安全防护**：
  - 首次访问自主初始化管理员账号与密码（PBKDF2-HMAC-SHA256 120,000 次迭代加盐存储）；
  - 全路由与全接口鉴权，未登录不暴露任何网盘信息或扫码界面；
  - 内置 IP 防暴力破解限流（连续错误 5 次自动锁定 10 分钟，支持反代 `X-Forwarded-For` / `X-Real-IP`）；
  - `HttpOnly` + `SameSite=Lax` 加密会话 Cookie，支持在线改密与一键注销全部设备。
- **官方手机 App 扫码登录**：
  - 支持直接通过手机「百度网盘 App」扫码登录，自动换取并持久化完整网盘会话 Cookie（同时保留手动粘贴 `BDUSS` / Cookie 的备用方式）。
- **多线程分片高速下载引擎**：
  - 单文件 1 ~ 16 并发分片（4 MB/片），原位 `WriteAt` 直接落盘，不占额外合并空间；
  - 多 CDN 节点自动切换重试、链接失效自动刷新、精确分片断点续传；
  - 支持单文件下载、多选批量下载、以及**整个文件夹递归下载**（自动保留目录结构）；
  - 网页内可随时调整线程数、同时下载任务数、`app_id` 与 `User-Agent` 预设。
- **可视化 NAS 目录浏览与下载选址**：
  - 内置图形化 NAS 文件夹浏览器（支持共享目录、远程装载 `.nd` 目录快捷入口、新建文件夹、实时检测可写状态）；
  - 每次点击下载可确认或临时更改保存位置，也可一键更新全局默认目录。
- **零依赖极致轻量**：
  - 不需要 Docker / Container Station，不需要 VNC，内存占用极低，手机与电脑浏览器均丝滑适配。

## iStoreOS / OpenWrt 安装步骤（支持 x86_64 & ARM64）

### 方式 A：使用通用 `.run` 自解压安装器（最推荐，兼容 opkg 与新版 apk）
1. 从 [Releases](https://github.com/qqq1942/BaiduWebDL/releases) 下载 `BaiduWebDL_*_iStoreOS_all.run`（内置 x86_64 与 ARM64 双架构，自动识别）。
2. 打开 iStoreOS 后台 → **iStore 应用商店 → 手动安装**，上传该 `.run` 文件安装（或在 SSH 中执行 `sh BaiduWebDL_*_iStoreOS_all.run`）。
3. 刷新 iStoreOS 后台页面，在左侧菜单 **「服务 → 百度网盘极速Web」** 即可开关服务、调整端口或一键打开 Web 控制台（默认 `http://<路由器IP>:8095/`）。
4. 如需卸载，执行 `/usr/bin/baidu-web-dl-uninstall` 即可。

### 方式 B：使用标准 `.ipk` 包（opkg 系统）
1. 按设备架构下载 `baiduwebdl_*_x86_64.ipk` 或 `baiduwebdl_*_aarch64_generic.ipk`。
2. 在 iStoreOS 商店「手动安装」上传，或通过 SSH 执行 `opkg install baiduwebdl_*.ipk`。

## 威联通（QNAP）安装步骤

1. 从本仓库的 [Releases](https://github.com/qqq1942/BaiduWebDL/releases) 下载最新的 `BaiduWebDL_*_x86_64.qpkg`。
2. 在威联通 `App Center -> 设置 -> 常规` 中勾选 **「允许在没有有效数字签名的情况下安装应用程序」**。
3. 在 App Center 右上角点击 **「手动安装」**，选择下载的 `.qpkg` 文件安装。
4. 先在局域网内访问 `http://<你的NAS内网IP>:8095/`（或点击 QTS 桌面图标），**完成首次管理员账号与密码初始化**，随后再按需映射到公网使用。
5. 登录后进入「百度账号」页，使用手机百度网盘 App 扫码绑定即可开始浏览与下载。

> 如忘记管理员密码：通过 SSH 删除套件安装目录下 `data/config.json` 中的认证字段（或移除该文件）后重启套件，即可重新初始化密码。

## 从源码编译与打包

### 环境要求
- Go 1.23+
- Python 3.8+（用于生成标准 QNAP QPKG）

### 交叉编译 Linux x86_64 静态二进制
```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o baidu-web-dl .
```

### 运行单元测试
```bash
go test -v ./...
```

### 打包威联通 QPKG
```bash
python scripts/build_qpkg.py
```
打包产物将输出到 `output/BaiduWebDL_<version>_x86_64.qpkg`。

## 直接在任意 Linux 服务器运行
```bash
./baidu-web-dl -listen ":8095" -data "./data" -download-dir "/path/to/downloads"
```

## 免责声明
本项目仅供个人学习研究与 NAS 个人数据备份使用，请遵守相关法律法规及百度网盘服务条款。
