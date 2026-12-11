import datetime
import io
import os
import tarfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ISTORE_SRC = os.path.join(ROOT, "istoreos")
OUT_DIR = os.path.join(ROOT, "output")

PKG_NAME = "baiduwebdl"
PKG_VER = "1.2.1"

BIN_AMD64 = os.path.join(ROOT, "baidu-web-dl-amd64")
BIN_ARM64 = os.path.join(ROOT, "baidu-web-dl-arm64")


def read_lf(path: str) -> bytes:
    with open(path, "rb") as f:
        return f.read().replace(b"\r\n", b"\n")


def add_bytes(tf: tarfile.TarFile, arcname: str, data: bytes, mode: int = 0o644):
    ti = tarfile.TarInfo(name=arcname)
    ti.size = len(data)
    ti.mode = mode
    ti.uid = 0
    ti.gid = 0
    ti.uname = "root"
    ti.gname = "root"
    ti.mtime = int(datetime.datetime.now().timestamp())
    tf.addfile(ti, io.BytesIO(data))


def add_dir(tf: tarfile.TarFile, arcname: str, mode: int = 0o755):
    ti = tarfile.TarInfo(name=arcname)
    ti.type = tarfile.DIRTYPE
    ti.mode = mode
    ti.uid = 0
    ti.gid = 0
    ti.uname = "root"
    ti.gname = "root"
    ti.mtime = int(datetime.datetime.now().timestamp())
    tf.addfile(ti)


def collect_common_files():
    return [
        ("./etc/config/baiduwebdl", os.path.join(ISTORE_SRC, "etc", "config", "baiduwebdl"), 0o644, True),
        ("./etc/init.d/baiduwebdl", os.path.join(ISTORE_SRC, "etc", "init.d", "baiduwebdl"), 0o755, True),
        (
            "./usr/share/luci/menu.d/luci-app-baiduwebdl.json",
            os.path.join(ISTORE_SRC, "usr", "share", "luci", "menu.d", "luci-app-baiduwebdl.json"),
            0o644,
            True,
        ),
        (
            "./usr/share/rpcd/acl.d/luci-app-baiduwebdl.json",
            os.path.join(ISTORE_SRC, "usr", "share", "rpcd", "acl.d", "luci-app-baiduwebdl.json"),
            0o644,
            True,
        ),
        (
            "./www/luci-static/resources/view/baiduwebdl/config.js",
            os.path.join(ISTORE_SRC, "www", "luci-static", "resources", "view", "baiduwebdl", "config.js"),
            0o644,
            True,
        ),
    ]


def build_ipk(opkg_arch: str, bin_path: str) -> str:
    # 1. 构建 data.tar.gz
    data_buf = io.BytesIO()
    with tarfile.open(fileobj=data_buf, mode="w:gz", compresslevel=6, format=tarfile.GNU_FORMAT) as tf:
        for d in [
            ".",
            "./etc",
            "./etc/config",
            "./etc/init.d",
            "./usr",
            "./usr/bin",
            "./usr/share",
            "./usr/share/luci",
            "./usr/share/luci/menu.d",
            "./usr/share/rpcd",
            "./usr/share/rpcd/acl.d",
            "./www",
            "./www/luci-static",
            "./www/luci-static/resources",
            "./www/luci-static/resources/view",
            "./www/luci-static/resources/view/baiduwebdl",
        ]:
            add_dir(tf, d, 0o755)

        with open(bin_path, "rb") as bf:
            bin_bytes = bf.read()
        add_bytes(tf, "./usr/bin/baidu-web-dl", bin_bytes, 0o755)

        installed_size = len(bin_bytes)
        for arcname, src, mode, lf in collect_common_files():
            raw = read_lf(src) if lf else open(src, "rb").read()
            add_bytes(tf, arcname, raw, mode)
            installed_size += len(raw)

    data_gz = data_buf.getvalue()

    # 2. 构建 control.tar.gz
    control_txt = (
        f"Package: {PKG_NAME}\n"
        f"Version: {PKG_VER}-1\n"
        f"Section: net\n"
        f"Priority: optional\n"
        f"Architecture: {opkg_arch}\n"
        f"Maintainer: qqq1942 <qqq1942@users.noreply.github.com>\n"
        f"Installed-Size: {installed_size}\n"
        f"Description: Native Web Baidu Netdisk multi-threaded downloader for OpenWrt/iStoreOS (Zero Docker, Zero VNC, QR Login, LuCI integrated)\n"
    ).encode("utf-8")

    conffiles_txt = b"/etc/config/baiduwebdl\n"

    postinst_sh = (
        "#!/bin/sh\n"
        '[ -n "${IPKG_INSTROOT}" ] && exit 0\n'
        "chmod 755 /usr/bin/baidu-web-dl /etc/init.d/baiduwebdl 2>/dev/null\n"
        "rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache 2>/dev/null\n"
        "/etc/init.d/rpcd reload 2>/dev/null || /etc/init.d/rpcd restart 2>/dev/null\n"
        "/etc/init.d/baiduwebdl enable 2>/dev/null\n"
        "/etc/init.d/baiduwebdl restart 2>/dev/null\n"
        "exit 0\n"
    ).encode("utf-8")

    prerm_sh = (
        "#!/bin/sh\n"
        '[ -n "${IPKG_INSTROOT}" ] && exit 0\n'
        "/etc/init.d/baiduwebdl stop 2>/dev/null\n"
        "/etc/init.d/baiduwebdl disable 2>/dev/null\n"
        "exit 0\n"
    ).encode("utf-8")

    ctrl_buf = io.BytesIO()
    with tarfile.open(fileobj=ctrl_buf, mode="w:gz", compresslevel=6, format=tarfile.GNU_FORMAT) as tf:
        add_bytes(tf, "./control", control_txt, 0o644)
        add_bytes(tf, "./conffiles", conffiles_txt, 0o644)
        add_bytes(tf, "./postinst", postinst_sh, 0o755)
        add_bytes(tf, "./prerm", prerm_sh, 0o755)
    ctrl_gz = ctrl_buf.getvalue()

    # 3. 外层 OpenWrt .ipk (tar.gz 包含 ./debian-binary, ./control.tar.gz, ./data.tar.gz)
    out_ipk = os.path.join(OUT_DIR, f"{PKG_NAME}_{PKG_VER}_{opkg_arch}.ipk")
    with tarfile.open(out_ipk, mode="w:gz", compresslevel=6, format=tarfile.GNU_FORMAT) as tf:
        add_bytes(tf, "./debian-binary", b"2.0\n", 0o644)
        add_bytes(tf, "./control.tar.gz", ctrl_gz, 0o644)
        add_bytes(tf, "./data.tar.gz", data_gz, 0o644)

    sz = os.path.getsize(out_ipk)
    print(f"IPK OK: {out_ipk} ({sz / (1024 * 1024):.2f} MB)")
    return out_ipk


def build_universal_run() -> str:
    # 将双架构二进制与全部 LuCI/procd/UCI 文件压成一个 payload.tar.gz，拼接到标准自解压 .run 头部后
    payload_buf = io.BytesIO()
    with tarfile.open(fileobj=payload_buf, mode="w:gz", compresslevel=6, format=tarfile.GNU_FORMAT) as tf:
        with open(BIN_AMD64, "rb") as f:
            add_bytes(tf, "bin/baidu-web-dl-amd64", f.read(), 0o755)
        with open(BIN_ARM64, "rb") as f:
            add_bytes(tf, "bin/baidu-web-dl-arm64", f.read(), 0o755)
        for arcname, src, mode, lf in collect_common_files():
            rel = "root/" + arcname.lstrip("./")
            raw = read_lf(src) if lf else open(src, "rb").read()
            add_bytes(tf, rel, raw, mode)

    payload_bytes = payload_buf.getvalue()

    installer_header = f"""#!/bin/sh
# BaiduWebDL v{PKG_VER} Universal Self-Extracting Installer for iStoreOS / OpenWrt (x86_64 & arm64)
set -e

ACTION="${{1:-install}}"

do_uninstall() {{
    echo "[BaiduWebDL] 正在卸载百度网盘极速Web..."
    [ -x /etc/init.d/baiduwebdl ] && /etc/init.d/baiduwebdl stop 2>/dev/null || true
    [ -x /etc/init.d/baiduwebdl ] && /etc/init.d/baiduwebdl disable 2>/dev/null || true
    rm -f /usr/bin/baidu-web-dl
    rm -f /usr/bin/baidu-web-dl-uninstall
    rm -f /etc/init.d/baiduwebdl
    rm -f /usr/share/luci/menu.d/luci-app-baiduwebdl.json
    rm -f /usr/share/rpcd/acl.d/luci-app-baiduwebdl.json
    rm -rf /www/luci-static/resources/view/baiduwebdl
    rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache 2>/dev/null || true
    /etc/init.d/rpcd reload 2>/dev/null || /etc/init.d/rpcd restart 2>/dev/null || true
    echo "[BaiduWebDL] 卸载完成（保留数据目录 /etc/baiduwebdl 与配置 /etc/config/baiduwebdl）。"
    exit 0
}}

if [ "$ACTION" = "uninstall" ] || [ "$ACTION" = "remove" ]; then
    do_uninstall
fi

ARCH=$(uname -m)
case "$ARCH" in
    x86_64|amd64)
        BIN_KEY="bin/baidu-web-dl-amd64"
        ;;
    aarch64|arm64)
        BIN_KEY="bin/baidu-web-dl-arm64"
        ;;
    *)
        echo "[BaiduWebDL] 错误：暂不支持当前 CPU 架构 ($ARCH)，目前支持 x86_64 与 aarch64/arm64。" >&2
        exit 1
        ;;
esac

echo "[BaiduWebDL] 检测到架构: $ARCH，开始安装 BaiduWebDL v{PKG_VER}..."

TMP_DIR="/tmp/baiduwebdl_install_$$"
mkdir -p "$TMP_DIR"
trap 'rm -rf "$TMP_DIR"' EXIT

ARCHIVE_LINE=$(awk '/^__ARCHIVE_BELOW__$/ {{print NR + 1; exit 0;}}' "$0")
if [ -z "$ARCHIVE_LINE" ]; then
    echo "[BaiduWebDL] 错误：安装包载荷损坏。" >&2
    exit 1
fi

tail -n +"$ARCHIVE_LINE" "$0" | tar -xz -C "$TMP_DIR"

# 覆盖升级前先安全停止旧进程
[ -x /etc/init.d/baiduwebdl ] && /etc/init.d/baiduwebdl stop 2>/dev/null || true

mkdir -p /usr/bin /etc/config /etc/init.d /etc/baiduwebdl
mkdir -p /usr/share/luci/menu.d /usr/share/rpcd/acl.d /www/luci-static/resources/view/baiduwebdl

cp -f "$TMP_DIR/$BIN_KEY" /usr/bin/baidu-web-dl
chmod 755 /usr/bin/baidu-web-dl

# 仅在首次安装时写入默认 UCI 配置，升级保留原有端口和目录配置
if [ ! -f /etc/config/baiduwebdl ]; then
    cp -f "$TMP_DIR/root/etc/config/baiduwebdl" /etc/config/baiduwebdl
fi

cp -f "$TMP_DIR/root/etc/init.d/baiduwebdl" /etc/init.d/baiduwebdl
chmod 755 /etc/init.d/baiduwebdl

cp -f "$TMP_DIR/root/usr/share/luci/menu.d/luci-app-baiduwebdl.json" /usr/share/luci/menu.d/luci-app-baiduwebdl.json
cp -f "$TMP_DIR/root/usr/share/rpcd/acl.d/luci-app-baiduwebdl.json" /usr/share/rpcd/acl.d/luci-app-baiduwebdl.json
cp -f "$TMP_DIR/root/www/luci-static/resources/view/baiduwebdl/config.js" /www/luci-static/resources/view/baiduwebdl/config.js

# 写入便捷卸载脚本
cat > /usr/bin/baidu-web-dl-uninstall <<'UNINST'
#!/bin/sh
[ -x /etc/init.d/baiduwebdl ] && /etc/init.d/baiduwebdl stop 2>/dev/null || true
[ -x /etc/init.d/baiduwebdl ] && /etc/init.d/baiduwebdl disable 2>/dev/null || true
rm -f /usr/bin/baidu-web-dl /etc/init.d/baiduwebdl /usr/bin/baidu-web-dl-uninstall
rm -f /usr/share/luci/menu.d/luci-app-baiduwebdl.json /usr/share/rpcd/acl.d/luci-app-baiduwebdl.json
rm -rf /www/luci-static/resources/view/baiduwebdl /tmp/luci-indexcache* /tmp/luci-modulecache
/etc/init.d/rpcd reload 2>/dev/null || /etc/init.d/rpcd restart 2>/dev/null || true
echo "BaiduWebDL 已卸载完成。"
UNINST
chmod 755 /usr/bin/baidu-web-dl-uninstall

rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache 2>/dev/null || true
/etc/init.d/rpcd reload 2>/dev/null || /etc/init.d/rpcd restart 2>/dev/null || true
/etc/init.d/baiduwebdl enable
/etc/init.d/baiduwebdl start

PORT=$(uci -q get baiduwebdl.main.port || echo 8095)
echo "=================================================="
echo "[BaiduWebDL] 安装成功！"
echo "  LuCI 菜单：服务 -> 百度网盘极速Web（请刷新浏览器页面）"
echo "  Web 控制台：http://<你的iStoreOS_IP>:$PORT/"
echo "  如需卸载：执行 /usr/bin/baidu-web-dl-uninstall"
echo "=================================================="
exit 0
__ARCHIVE_BELOW__
""".replace("\r\n", "\n").encode("utf-8")

    out_run = os.path.join(OUT_DIR, f"BaiduWebDL_{PKG_VER}_iStoreOS_all.run")
    with open(out_run, "wb") as f:
        f.write(installer_header)
        f.write(payload_bytes)

    sz = os.path.getsize(out_run)
    print(f"RUN OK: {out_run} ({sz / (1024 * 1024):.2f} MB)")
    return out_run


def main():
    os.makedirs(OUT_DIR, exist_ok=True)
    for p in (BIN_AMD64, BIN_ARM64):
        if not os.path.isfile(p):
            raise SystemExit(f"缺少交叉编译二进制: {p}")
    build_ipk("x86_64", BIN_AMD64)
    build_ipk("aarch64_generic", BIN_ARM64)
    build_universal_run()


if __name__ == "__main__":
    main()
