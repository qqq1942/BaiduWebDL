import datetime
import io
import os
import re
import struct
import tarfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
QPKG_SRC = os.path.join(ROOT, "qpkg_src")
TEMPLATE_DIR = os.path.join(QPKG_SRC, "template")
ICON_DIR = os.path.join(QPKG_SRC, "icons")
OUT_DIR = os.path.join(ROOT, "output")
BIN_PATH = os.path.join(ROOT, "baidu-web-dl")


def read_lf(path: str) -> bytes:
    with open(path, "rb") as f:
        return f.read().replace(b"\r\n", b"\n")


def parse_qpkg_cfg(cfg_path: str) -> dict:
    cfg = {}
    for line in read_lf(cfg_path).decode("utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        cfg[k.strip()] = v.strip().strip('"').strip("'")
    return cfg


def add_bytes(tf: tarfile.TarFile, name: str, data: bytes, mode: int = 0o644):
    ti = tarfile.TarInfo(name=name)
    ti.size = len(data)
    ti.mode = mode
    ti.uid = 0
    ti.gid = 0
    ti.uname = "root"
    ti.gname = "root"
    ti.mtime = int(datetime.datetime.now().timestamp())
    tf.addfile(ti, io.BytesIO(data))


def add_dir(tf: tarfile.TarFile, name: str, mode: int = 0o755):
    ti = tarfile.TarInfo(name=name)
    ti.type = tarfile.DIRTYPE
    ti.mode = mode
    ti.uid = 0
    ti.gid = 0
    ti.uname = "root"
    ti.gname = "root"
    ti.mtime = int(datetime.datetime.now().timestamp())
    tf.addfile(ti)


def main():
    if not os.path.isfile(BIN_PATH):
        raise SystemExit(
            "找不到 Linux 二进制 ./baidu-web-dl，请先执行：\n"
            "  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags=\"-s -w\" -o baidu-web-dl ."
        )

    os.makedirs(OUT_DIR, exist_ok=True)
    cfg = parse_qpkg_cfg(os.path.join(QPKG_SRC, "qpkg.cfg"))
    qpkg_name = cfg["QPKG_NAME"]
    qpkg_display = cfg["QPKG_DISPLAY_NAME"]
    qpkg_ver = cfg["QPKG_VER"]

    out_qpkg = os.path.join(OUT_DIR, f"{qpkg_name}_{qpkg_ver}_x86_64.qpkg")
    data_gz_tmp = os.path.join(OUT_DIR, "_build_data.tar.gz")

    # 1. 构建 control_outer.tar（1024 字节对齐）
    ctrl_gz_buf = io.BytesIO()
    with tarfile.open(fileobj=ctrl_gz_buf, mode="w:gz", format=tarfile.GNU_FORMAT) as tf:
        add_bytes(tf, "built_info", f"time = {datetime.datetime.now().strftime('%Y%m%d')}\n".encode("utf-8"), 0o644)
        add_bytes(tf, "package_routines", read_lf(os.path.join(QPKG_SRC, "package_routines")), 0o644)
        add_bytes(tf, "qinstall.sh", read_lf(os.path.join(TEMPLATE_DIR, "qinstall.sh")), 0o755)
        add_bytes(tf, "qpkg.cfg", read_lf(os.path.join(QPKG_SRC, "qpkg.cfg")), 0o644)

    outer_buf = io.BytesIO()
    with tarfile.open(fileobj=outer_buf, mode="w", format=tarfile.GNU_FORMAT) as tf:
        add_bytes(tf, "control.tar.gz", ctrl_gz_buf.getvalue(), 0o644)
    ctrl_outer = outer_buf.getvalue()
    ctrl_len = len(ctrl_outer)
    assert ctrl_len % 1024 == 0, f"control_outer.tar size {ctrl_len} not 1024-aligned"

    # 2. 构建 1024 字节对齐的 data.tar.gz
    with tarfile.open(data_gz_tmp, mode="w:gz", compresslevel=6, format=tarfile.GNU_FORMAT) as tf:
        add_dir(tf, ".", 0o755)
        add_dir(tf, "./data", 0o755)
        for icon in (".qpkg_icon.gif", ".qpkg_icon_80.gif", ".qpkg_icon_gray.gif"):
            with open(os.path.join(ICON_DIR, icon), "rb") as icf:
                add_bytes(tf, f"./{icon}", icf.read(), 0o644)
        add_bytes(tf, "./baidu-web-dl.sh", read_lf(os.path.join(QPKG_SRC, "baidu-web-dl.sh")), 0o755)
        with open(BIN_PATH, "rb") as bf:
            add_bytes(tf, "./baidu-web-dl", bf.read(), 0o755)

    # 通过合法 RFC 1952 空 GZIP 成员（FEXTRA）将 data.tar.gz 精确对齐到 1024 字节整数倍
    raw_data_len = os.path.getsize(data_gz_tmp)
    target_data_len = ((raw_data_len + 22 + 1023) // 1024) * 1024
    xlen = target_data_len - raw_data_len - 22
    empty_gz_member = (
        b"\x1f\x8b\x08\x04\x00\x00\x00\x00\x00\xff"
        + struct.pack("<H", xlen)
        + (b"\x00" * xlen)
        + b"\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00"
    )
    with open(data_gz_tmp, "ab") as df:
        df.write(empty_gz_member)
    assert os.path.getsize(data_gz_tmp) == target_data_len

    # 3. 构建精确 5120 字节 header.sh（无管道直读 dd）
    header_len = 5120
    tpl_header = read_lf(os.path.join(TEMPLATE_DIR, "header.sh")).decode("utf-8")
    head_body = (
        tpl_header
        .replace("__QPKG_DISPLAY_NAME__", qpkg_display)
        .replace("__QPKG_NAME__", qpkg_name)
        .replace("__QPKG_VER__", qpkg_ver)
    )

    ctrl_blocks = ctrl_len // 1024
    data_skip_blocks = (header_len + ctrl_len) // 1024
    data_blocks = target_data_len // 1024

    tail_core = (
        f"script_len={header_len}\n"
        f'/bin/dd if="${{0}}" bs=1024 skip={header_len // 1024} count={ctrl_blocks} 2>/dev/null | /bin/tar -xO | /bin/tar -xzv -C $_EXTRACT_DIR || exit 1\n'
        f"offset=$(/bin/expr $script_len + {ctrl_len})\n"
        f'/bin/dd if="${{0}}" bs=1024 skip={data_skip_blocks} count={data_blocks} of=$_EXTRACT_DIR/data.tar.gz 2>/dev/null || exit 1\n'
        f"offset=$(/bin/expr $offset + {target_data_len})\n"
        f'( cd $_EXTRACT_DIR && /bin/sh qinstall.sh || echo "Installation Abort." )\n'
        f"/bin/rm -fr $_EXTRACT_DIR && exit 10\n"
        f"exit 1\n"
    )
    raw_hdr = (head_body + tail_core).encode("utf-8")
    assert len(raw_hdr) < header_len, f"header too long: {len(raw_hdr)}"
    new_hdr = raw_hdr + (b"#" * (header_len - len(raw_hdr) - 1)) + b"\n"

    # 4. 构造 QNAP 官方 100 字节 QNAPQPKG 尾块与校验码
    final_total = header_len + ctrl_len + target_data_len + 100
    encrypt_val = str(final_total * 3589 + 1000000000)[:10]
    tail_100 = (
        (" " * 10)
        + (" " * 30)
        + encrypt_val.ljust(10)[:10]
        + (" " * 10)
        + qpkg_name.ljust(20)[:20]
        + qpkg_ver.ljust(10)[:10]
        + "QNAPQPKG  "
    ).encode("ascii")
    assert len(tail_100) == 100

    with open(out_qpkg, "wb") as out:
        out.write(new_hdr)
        out.write(ctrl_outer)
        with open(data_gz_tmp, "rb") as df:
            out.write(df.read())
        out.write(tail_100)

    os.remove(data_gz_tmp)
    assert os.path.getsize(out_qpkg) == final_total
    print(f"BUILT OK: {out_qpkg} ({final_total / (1024 * 1024):.2f} MB, encrypt={encrypt_val})")


if __name__ == "__main__":
    main()
