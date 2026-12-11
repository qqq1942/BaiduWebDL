package main

const appIndexHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1">
<title>百度网盘 · 极速Web</title>
<style>
:root{
  --bg:#0b0f17;--panel:#131a27;--card:#192233;--line:#263248;
  --text:#edf2fa;--muted:#8d9cb6;--blue:#3b82f6;--cyan:#38bdf8;
  --gold:#f59e0b;--green:#22c55e;--red:#ef4444;
}
*{box-sizing:border-box;margin:0;padding:0}
body{
  background:var(--bg);color:var(--text);min-height:100vh;
  font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
  line-height:1.45;
}
.topbar{
  position:sticky;top:0;z-index:20;display:flex;align-items:center;justify-content:space-between;
  gap:12px;padding:12px 18px;background:rgba(15,21,34,.92);backdrop-filter:blur(10px);
  border-bottom:1px solid var(--line);flex-wrap:wrap;
}
.brand{display:flex;align-items:center;gap:10px;font-weight:700;font-size:17px}
.brand-ico{
  width:32px;height:32px;border-radius:9px;display:flex;align-items:center;justify-content:center;
  background:linear-gradient(135deg,#2563eb,#38bdf8);font-size:16px;
}
.top-right{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.pill{
  font-size:12px;padding:5px 10px;border-radius:999px;background:var(--card);
  border:1px solid var(--line);color:var(--muted);display:inline-flex;align-items:center;gap:5px;
}
.pill.speed{color:#7dd3fc;border-color:rgba(56,189,248,.4);background:rgba(56,189,248,.1)}
.pill.svip{color:#fcd34d;border-color:rgba(245,158,11,.45);background:rgba(245,158,11,.12);cursor:pointer}
.pill.warn{color:#fca5a5;border-color:rgba(239,68,68,.45);background:rgba(239,68,68,.12);cursor:pointer}
.btn-logout{
  font-size:12px;padding:6px 11px;border-radius:8px;border:1px solid var(--line);
  background:transparent;color:var(--muted);cursor:pointer;text-decoration:none;
}
.btn-logout:hover{color:#fff;border-color:#4b5e82}

.wrap{max-width:1120px;margin:0 auto;padding:16px}
.tabs{
  display:flex;gap:8px;margin-bottom:16px;overflow-x:auto;padding-bottom:4px;
}
.tab{
  padding:9px 16px;border-radius:10px;border:1px solid var(--line);background:var(--panel);
  color:var(--muted);font-size:14px;font-weight:600;cursor:pointer;white-space:nowrap;
  display:inline-flex;align-items:center;gap:6px;transition:all .15s;
}
.tab.active{background:linear-gradient(135deg,#2563eb,#0284c7);color:#fff;border-color:transparent}
.badge{
  font-size:11px;padding:1px 6px;border-radius:999px;background:rgba(255,255,255,.18);color:#fff;
}

.panel{
  background:var(--panel);border:1px solid var(--line);border-radius:14px;padding:16px;
}
.toolbar{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:12px}
.input{
  padding:9px 12px;border-radius:9px;border:1px solid var(--line);background:#0d1320;
  color:var(--text);font-size:14px;outline:none;min-width:0;
}
.input:focus{border-color:var(--cyan)}
.btn{
  padding:8px 14px;border-radius:9px;border:1px solid var(--line);background:var(--card);
  color:var(--text);font-size:13px;font-weight:600;cursor:pointer;white-space:nowrap;
}
.btn:hover{border-color:#4b628c}
.btn-primary{background:linear-gradient(135deg,#2563eb,#0ea5e9);border-color:transparent;color:#fff}
.btn-primary:hover{opacity:.92}
.btn-danger{background:rgba(239,68,68,.15);border-color:rgba(239,68,68,.4);color:#fca5a5}
.btn-sm{padding:5px 10px;font-size:12px;border-radius:7px}

.crumb{
  display:flex;align-items:center;gap:4px;flex-wrap:wrap;padding:8px 10px;
  background:#0e1422;border:1px solid var(--line);border-radius:9px;margin-bottom:12px;font-size:13px;
}
.crumb a{color:#7dd3fc;text-decoration:none;cursor:pointer}
.crumb a:hover{text-decoration:underline}
.crumb span{color:var(--muted)}

.file-list{display:flex;flex-direction:column;gap:6px}
.file-row{
  display:flex;align-items:center;gap:10px;padding:10px 12px;border-radius:10px;
  background:var(--card);border:1px solid transparent;transition:border .12s;
}
.file-row:hover{border-color:#354769}
.file-row input[type=checkbox]{width:16px;height:16px;accent-color:var(--blue);flex-shrink:0}
.f-ico{font-size:20px;width:24px;text-align:center;flex-shrink:0}
.f-main{flex:1;min-width:0;cursor:pointer}
.f-name{font-size:14px;font-weight:500;word-break:break-all}
.f-meta{font-size:12px;color:var(--muted);margin-top:2px}
.f-act{display:flex;gap:6px;flex-shrink:0}

.task-card{
  background:var(--card);border:1px solid var(--line);border-radius:11px;padding:13px 14px;margin-bottom:10px;
}
.task-top{display:flex;align-items:flex-start;justify-content:space-between;gap:10px;flex-wrap:wrap}
.task-name{font-size:14px;font-weight:600;word-break:break-all}
.task-status{font-size:12px;padding:2px 8px;border-radius:999px;font-weight:600;white-space:nowrap}
.st-downloading{background:rgba(56,189,248,.16);color:#7dd3fc}
.st-queued{background:rgba(148,163,184,.16);color:#cbd5e1}
.st-paused{background:rgba(245,158,11,.16);color:#fcd34d}
.st-completed{background:rgba(34,197,94,.16);color:#86efac}
.st-failed{background:rgba(239,68,68,.16);color:#fca5a5}
.prog-bg{height:7px;border-radius:999px;background:#0c111d;overflow:hidden;margin:10px 0 8px}
.prog-fg{height:100%;background:linear-gradient(90deg,#2563eb,#38bdf8);transition:width .35s}
.prog-fg.done{background:linear-gradient(90deg,#16a34a,#4ade80)}
.task-meta{display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap;font-size:12px;color:var(--muted)}
.task-err{margin-top:6px;font-size:12px;color:#fca5a5;word-break:break-all}
.task-path{margin-top:4px;font-size:11px;color:#6f7e99;word-break:break-all}
.task-btns{display:flex;gap:6px;margin-top:10px;flex-wrap:wrap}

.grid-2{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:16px}
.form-group{margin-bottom:13px}
.form-group label{display:block;font-size:13px;color:#b8c6de;margin-bottom:6px}
.form-group .input, .form-group textarea, .form-group select{width:100%}
textarea.input{min-height:84px;resize:vertical;font-family:monospace;font-size:12px}
.hint{font-size:12px;color:var(--muted);margin-top:5px;line-height:1.5}
.empty{text-align:center;padding:44px 16px;color:var(--muted);font-size:14px}
.toast{
  position:fixed;left:50%;bottom:24px;transform:translateX(-50%);z-index:99;
  background:#1f293d;border:1px solid #3e547d;color:#fff;padding:10px 18px;
  border-radius:10px;font-size:13px;box-shadow:0 10px 30px rgba(0,0,0,.5);display:none;
}
.hidden{display:none!important}
.guide-box{
  background:#0e1524;border:1px solid var(--line);border-radius:10px;padding:12px 14px;
  font-size:12px;color:#b4c2db;line-height:1.7;margin-bottom:14px;
}
.guide-box code{background:#1b2538;padding:1px 5px;border-radius:4px;color:#7dd3fc}
.modal-mask{
  position:fixed;inset:0;z-index:60;background:rgba(5,9,16,.72);backdrop-filter:blur(4px);
  display:flex;align-items:center;justify-content:center;padding:16px;
}
.modal-card{
  width:100%;max-width:560px;max-height:86vh;display:flex;flex-direction:column;
  background:var(--panel);border:1px solid #334566;border-radius:15px;
  box-shadow:0 24px 60px rgba(0,0,0,.6);overflow:hidden;
}
.modal-hd{
  display:flex;align-items:center;justify-content:space-between;padding:14px 18px;
  border-bottom:1px solid var(--line);font-weight:700;font-size:15px;
}
.modal-bd{padding:16px 18px;overflow-y:auto;flex:1}
.modal-ft{
  display:flex;align-items:center;justify-content:flex-end;gap:10px;padding:12px 18px;
  border-top:1px solid var(--line);background:#101623;flex-wrap:wrap;
}
.shortcut-bar{display:flex;gap:6px;flex-wrap:wrap;margin-bottom:10px}
.shortcut-chip{
  font-size:12px;padding:4px 10px;border-radius:999px;border:1px solid var(--line);
  background:var(--card);color:#cbd5e1;cursor:pointer;
}
.shortcut-chip:hover{border-color:var(--cyan);color:#fff}
.dir-list{
  border:1px solid var(--line);border-radius:10px;background:#0d1320;
  max-height:280px;overflow-y:auto;padding:6px;
}
.dir-item{
  display:flex;align-items:center;gap:8px;padding:9px 10px;border-radius:8px;
  cursor:pointer;font-size:13px;word-break:break-all;
}
.dir-item:hover{background:#1b263b}
.input-row{display:flex;gap:8px;align-items:center}
.input-row .input{flex:1;min-width:0}
</style>
</head>
<body>

<div class="topbar">
  <div class="brand"><div class="brand-ico">⚡</div><span>百度网盘 · 极速Web</span></div>
  <div class="top-right">
    <span id="topSpeed" class="pill speed hidden">↓ 0 B/s</span>
    <span id="topAccount" class="pill warn" onclick="switchTab('account')">未绑定百度账号</span>
    <a class="btn-logout" href="/logout">退出登录</a>
  </div>
</div>

<div class="wrap">
  <div class="tabs">
    <button class="tab active" data-tab="files" onclick="switchTab('files')">📁 网盘文件</button>
    <button class="tab" data-tab="tasks" onclick="switchTab('tasks')">⬇️ 下载任务 <span id="activeBadge" class="badge hidden">0</span></button>
    <button class="tab" data-tab="account" onclick="switchTab('account')">🔑 百度账号</button>
    <button class="tab" data-tab="settings" onclick="switchTab('settings')">⚙️ 传输与安全设置</button>
  </div>

  <!-- Tab 1: 网盘文件 -->
  <div id="tab-files" class="panel">
    <div class="toolbar">
      <input id="searchInput" class="input" style="flex:1;min-width:180px" placeholder="搜索网盘文件关键词…" onkeydown="if(event.key==='Enter')doSearch()">
      <button class="btn btn-primary" onclick="doSearch()">搜索</button>
      <button id="btnClearSearch" class="btn hidden" onclick="clearSearch()">返回目录</button>
      <button class="btn" onclick="loadDir(currentDir)">刷新</button>
    </div>
    <div id="breadcrumb" class="crumb"></div>
    <div class="toolbar">
      <label style="display:inline-flex;align-items:center;gap:6px;font-size:13px;color:var(--muted);cursor:pointer">
        <input id="checkAll" type="checkbox" onchange="toggleSelectAll(this.checked)"> 全选本页
      </label>
      <button class="btn btn-primary btn-sm" onclick="downloadSelected()">下载已选到 NAS</button>
      <span id="dirStatus" style="font-size:12px;color:var(--muted);margin-left:auto"></span>
    </div>
    <div id="fileList" class="file-list"></div>
  </div>

  <!-- Tab 2: 下载任务 -->
  <div id="tab-tasks" class="panel hidden">
    <div class="toolbar">
      <div style="font-size:13px;color:var(--muted);flex:1;word-break:break-all">
        保存目录：<strong id="taskDirLabel" style="color:var(--text)">-</strong>
      </div>
      <button class="btn btn-sm" onclick="taskAction('clear_completed','')">清理已完成</button>
      <button class="btn btn-sm" onclick="loadTasks()">刷新</button>
    </div>
    <div id="taskList"></div>
  </div>

  <!-- Tab 3: 百度账号 -->
  <div id="tab-account" class="panel hidden">
    <div id="accountSummary" class="task-card" style="margin-bottom:16px"></div>

    <!-- 主流程：官方手机百度网盘 App 扫码登录 -->
    <div class="task-card" style="text-align:center;padding:22px 16px;margin-bottom:16px">
      <div style="font-size:17px;font-weight:700;margin-bottom:6px">📱 手机百度网盘 App 扫码登录</div>
      <div style="font-size:13px;color:var(--muted);margin-bottom:16px">打开手机「百度网盘 App」扫一扫下方二维码并点确认，自动绑定 SVIP 账号，无需手动找 Cookie</div>
      <div id="qrBox" style="width:208px;height:208px;margin:0 auto;border-radius:14px;background:#fff;padding:12px;display:flex;align-items:center;justify-content:center;box-shadow:0 8px 24px rgba(0,0,0,.35)">
        <span style="color:#475569;font-size:13px">点击下方按钮生成二维码</span>
      </div>
      <div id="qrStatusText" style="margin-top:14px;font-size:13px;color:#7dd3fc;min-height:20px"></div>
      <div style="display:flex;gap:10px;justify-content:center;margin-top:14px;flex-wrap:wrap">
        <button class="btn btn-primary" onclick="startQRLogin()">获取 / 刷新登录二维码</button>
        <button class="btn btn-danger" onclick="unbindBaidu()">解绑当前账号</button>
      </div>
    </div>

    <!-- 备用方案：折叠的手动 Cookie 绑定 -->
    <details class="guide-box" style="cursor:pointer">
      <summary style="font-weight:600;color:#cbd5e1;outline:none">🔧 备用方式：手动粘贴 BDUSS / Cookie（一般无需使用）</summary>
      <div style="margin-top:12px;cursor:default">
        <div class="form-group">
          <label>BDUSS（支持直接粘贴整串 Cookie 自动提取）</label>
          <textarea id="inputBduss" class="input" placeholder="粘贴 BDUSS 的值，或整段 Cookie 字符串…"></textarea>
        </div>
        <div class="form-group">
          <label>STOKEN（选填，留空时将自动尝试补全）</label>
          <input id="inputStoken" class="input" placeholder="粘贴 STOKEN 的值（可选）">
        </div>
        <button class="btn btn-primary btn-sm" onclick="bindBaidu()">验证并手动绑定</button>
      </div>
    </details>
  </div>

  <!-- Tab 4: 传输与安全设置 -->
  <div id="tab-settings" class="panel hidden">
    <div class="grid-2">
      <div>
        <h3 style="font-size:16px;margin-bottom:12px">🚀 下载引擎与加速参数</h3>
        <div class="form-group">
          <label>NAS 默认下载保存目录 <span id="dirWritableBadge" style="font-size:12px"></span></label>
          <div class="input-row">
            <input id="setDownloadDir" class="input" placeholder="/share/Download/BaiduNetdisk">
            <button type="button" class="btn btn-primary" onclick="openDirPicker(document.getElementById('setDownloadDir').value, p => { document.getElementById('setDownloadDir').value = p; toast('已选择目录，请点击下方保存生效'); })">📂 浏览选择</button>
          </div>
          <div class="hint">点击「浏览选择」可通过可视化文件浏览器挑选任意共享或远程目录；文件会直接分片原位写入，不占额外空间。</div>
        </div>
        <div class="form-group">
          <label>单文件并发分片线程数（SVIP 推荐 8 ~ 12）</label>
          <select id="setThreads" class="input">
            <option value="1">1 线程（单连接）</option>
            <option value="4">4 线程</option>
            <option value="8">8 线程（推荐）</option>
            <option value="12">12 线程（高速）</option>
            <option value="16">16 线程（极速）</option>
          </select>
        </div>
        <div class="form-group">
          <label>同时下载任务数</label>
          <select id="setMaxParallel" class="input">
            <option value="1">1 个</option>
            <option value="2">2 个（推荐）</option>
            <option value="3">3 个</option>
            <option value="5">5 个</option>
          </select>
        </div>
        <div class="form-group">
          <label>PCS App ID</label>
          <select id="setAppId" class="input">
            <option value="250528">250528（官方默认，推荐）</option>
            <option value="266719">266719（备用兼容）</option>
          </select>
        </div>
        <div class="form-group">
          <label>高速下载 User-Agent 预设</label>
          <select id="uaPreset" class="input" onchange="if(this.value)document.getElementById('setUA').value=this.value">
            <option value="">-- 选择预设快速填充 --</option>
            <option value="netdisk;P2SP;3.0.0.8;netdisk;11.12.3;PC;PC-Windows;android-android;11.0;JSbridge4.4.0">SVIP 推荐 P2SP 高速 UA</option>
            <option value="netdisk;PCLinux;3.0.1;ubuntunfs">Linux PC 客户端 UA</option>
            <option value="netdisk;7.0.3.2;PC;PC-Windows;10.0.17763">Windows PC 经典 UA</option>
            <option value="pan.baidu.com">Web 通用 UA</option>
          </select>
        </div>
        <div class="form-group">
          <label>当前 User-Agent</label>
          <input id="setUA" class="input">
        </div>
        <button class="btn btn-primary" onclick="saveTransferSettings()">保存传输设置</button>
      </div>

      <div>
        <h3 style="font-size:16px;margin-bottom:12px">🛡️ 公网访问安全设置</h3>
        <div class="form-group">
          <label>当前管理员密码（必填）</label>
          <input id="secOldPass" type="password" class="input" autocomplete="current-password">
        </div>
        <div class="form-group">
          <label>管理员用户名</label>
          <input id="secUser" class="input">
        </div>
        <div class="form-group">
          <label>新密码（留空则不修改密码）</label>
          <input id="secNewPass" type="password" class="input" autocomplete="new-password">
        </div>
        <div class="form-group">
          <label>登录有效期</label>
          <select id="secDays" class="input">
            <option value="1">1 天</option>
            <option value="7">7 天（推荐）</option>
            <option value="30">30 天</option>
            <option value="90">90 天</option>
          </select>
        </div>
        <div style="display:flex;gap:10px;flex-wrap:wrap">
          <button class="btn btn-primary" onclick="saveSecurity()">更新安全设置</button>
          <button class="btn btn-danger" onclick="revokeAll()">注销全部已登录设备</button>
        </div>
      </div>
    </div>
  </div>
</div>

<div id="toast" class="toast"></div>

<!-- 弹窗 1：下载保存位置确认弹窗 -->
<div id="dlConfirmModal" class="modal-mask hidden" onclick="if(event.target===this)closeDlModal()">
  <div class="modal-card" style="max-width:480px">
    <div class="modal-hd">
      <span>⬇️ 确认下载到 NAS</span>
      <button class="btn btn-sm" onclick="closeDlModal()">✕</button>
    </div>
    <div class="modal-bd">
      <div id="dlSummaryBox" class="guide-box" style="margin-bottom:14px;font-size:13px;color:var(--text)"></div>
      <div class="form-group">
        <label>本次下载保存目录</label>
        <div class="input-row">
          <input id="dlTargetDir" class="input" placeholder="/share/...">
          <button type="button" class="btn btn-primary" onclick="openDirPicker(document.getElementById('dlTargetDir').value, p => { document.getElementById('dlTargetDir').value = p; })">📂 更改目录</button>
        </div>
      </div>
      <label style="display:inline-flex;align-items:center;gap:7px;font-size:13px;color:var(--muted);cursor:pointer">
        <input id="dlSetDefaultChk" type="checkbox" style="width:15px;height:15px;accent-color:var(--blue)"> 同时将此目录设为全局默认下载目录
      </label>
    </div>
    <div class="modal-ft">
      <button class="btn" onclick="closeDlModal()">取消</button>
      <button class="btn btn-primary" onclick="confirmStartDownload()">立即开始下载</button>
    </div>
  </div>
</div>

<!-- 弹窗 2：NAS 本地文件夹可视化浏览器 -->
<div id="dirPickerModal" class="modal-mask hidden" style="z-index:70" onclick="if(event.target===this)closeDirPicker()">
  <div class="modal-card">
    <div class="modal-hd">
      <span>📂 选择 NAS 保存目录</span>
      <button class="btn btn-sm" onclick="closeDirPicker()">✕</button>
    </div>
    <div class="modal-bd">
      <div id="dpShortcuts" class="shortcut-bar"></div>
      <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px;flex-wrap:wrap">
        <div style="font-size:12px;color:#7dd3fc;word-break:break-all;flex:1" id="dpCurrentPath">/</div>
        <span id="dpWritableBadge" style="font-size:12px;white-space:nowrap"></span>
      </div>
      <div class="toolbar" style="margin-bottom:8px">
        <button id="dpBtnUp" class="btn btn-sm" onclick="dpGoUp()">⬆️ 上一级</button>
        <button class="btn btn-sm" onclick="dpMkdir()">+ 新建文件夹</button>
        <label style="display:inline-flex;align-items:center;gap:5px;font-size:12px;color:var(--muted);margin-left:auto;cursor:pointer">
          <input id="dpShowHidden" type="checkbox" onchange="loadLocalDirs(dpCurrent)"> 显示隐藏目录
        </label>
      </div>
      <div id="dpList" class="dir-list"></div>
    </div>
    <div class="modal-ft">
      <button class="btn" onclick="closeDirPicker()">取消</button>
      <button id="dpConfirmBtn" class="btn btn-primary" onclick="confirmDirPicker()">选择当前目录</button>
    </div>
  </div>
</div>

<script>
let currentDir = '/';
let currentFiles = [];
let inSearchMode = false;
let accountInfo = null;
let defaultDownloadDir = '';
let pendingDownloadItems = [];
let dpCurrent = '';
let dpParent = '';
let dpCallback = null;
let qrSign = '';
let qrTimer = null;

function toast(msg, ms=2800){
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.style.display = 'block';
  clearTimeout(el._t);
  el._t = setTimeout(()=>{ el.style.display='none'; }, ms);
}

function fmtSize(n){
  if(!n || n < 0) return '0 B';
  const u = ['B','KB','MB','GB','TB'];
  let i = 0, v = n;
  while(v >= 1024 && i < u.length-1){ v /= 1024; i++; }
  return (i===0 ? v : v.toFixed(v>=100?1:2)) + ' ' + u[i];
}

function fmtTime(ts){
  if(!ts) return '';
  const d = new Date(ts * 1000);
  const p = n => String(n).padStart(2,'0');
  return d.getFullYear()+'-'+p(d.getMonth()+1)+'-'+p(d.getDate())+' '+p(d.getHours())+':'+p(d.getMinutes());
}

function fmtEta(remBytes, speed){
  if(!speed || speed <= 0 || remBytes <= 0) return '';
  const s = Math.ceil(remBytes / speed);
  if(s < 60) return '剩余 ' + s + ' 秒';
  const m = Math.floor(s / 60), rs = s % 60;
  if(m < 60) return '剩余 ' + m + ' 分 ' + rs + ' 秒';
  return '剩余 ' + Math.floor(m/60) + ' 小时 ' + (m%60) + ' 分';
}

function esc(s){
  return String(s||'').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

async function api(url, opts={}){
  const res = await fetch(url, opts);
  if(res.status === 401){ location.href = '/login'; throw new Error('未登录'); }
  const data = await res.json().catch(()=>({}));
  if(!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
  return data;
}

function switchTab(name){
  document.querySelectorAll('.tab').forEach(b => b.classList.toggle('active', b.dataset.tab === name));
  ['files','tasks','account','settings'].forEach(t => {
    document.getElementById('tab-'+t).classList.toggle('hidden', t !== name);
  });
  if(name === 'tasks') loadTasks();
  if(name === 'account') {
    loadAccount().then(() => {
      if(!accountInfo || !accountInfo.bound || accountInfo.error){
        if(!qrSign) startQRLogin();
      }
    });
  } else {
    stopQRPoll();
  }
  if(name === 'settings') loadSettings();
}

function renderBreadcrumb(dir){
  const el = document.getElementById('breadcrumb');
  if(inSearchMode){
    el.innerHTML = '<span>🔍 搜索结果</span>';
    return;
  }
  const parts = dir.split('/').filter(Boolean);
  let html = '<a onclick="loadDir(\'/\')">根目录</a>';
  let acc = '';
  for(const p of parts){
    acc += '/' + p;
    const target = acc;
    html += ' <span>/</span> <a onclick="loadDir(' + JSON.stringify(target) + ')">' + esc(p) + '</a>';
  }
  el.innerHTML = html;
}

function fileIcon(f){
  if(f.isdir === 1) return '📁';
  const n = (f.server_filename||'').toLowerCase();
  if(/\.(mp4|mkv|avi|mov|flv|wmv|ts|m2ts)$/.test(n)) return '🎬';
  if(/\.(mp3|flac|wav|aac|ogg)$/.test(n)) return '🎵';
  if(/\.(jpg|jpeg|png|webp|gif|bmp)$/.test(n)) return '🖼️';
  if(/\.(zip|rar|7z|tar|gz|xz|iso)$/.test(n)) return '📦';
  if(/\.(pdf|doc|docx|txt|md|epub)$/.test(n)) return '📄';
  return '📎';
}

function renderFiles(files){
  currentFiles = files || [];
  document.getElementById('checkAll').checked = false;
  const box = document.getElementById('fileList');
  if(!currentFiles.length){
    box.innerHTML = '<div class="empty">当前目录为空</div>';
    return;
  }
  box.innerHTML = currentFiles.map((f, idx) => {
    const meta = f.isdir === 1
      ? ('文件夹 · ' + fmtTime(f.server_mtime))
      : (fmtSize(f.size) + ' · ' + fmtTime(f.server_mtime) + (inSearchMode ? ' · ' + f.path : ''));
    const clickAction = f.isdir === 1 ? ('loadDir(' + JSON.stringify(f.path) + ')') : ('toggleRow(' + idx + ')');
    return '<div class="file-row">'
      + '<input type="checkbox" class="f-chk" data-idx="' + idx + '">'
      + '<div class="f-ico">' + fileIcon(f) + '</div>'
      + '<div class="f-main" onclick=\'' + clickAction + '\'>'
        + '<div class="f-name">' + esc(f.server_filename) + '</div>'
        + '<div class="f-meta">' + esc(meta) + '</div>'
      + '</div>'
      + '<div class="f-act">'
        + '<button class="btn btn-primary btn-sm" onclick="downloadOne(' + idx + ')">' + (f.isdir===1?'整目录下载':'下载') + '</button>'
      + '</div>'
      + '</div>';
  }).join('');
}

function toggleRow(idx){
  const cb = document.querySelector('.f-chk[data-idx="'+idx+'"]');
  if(cb) cb.checked = !cb.checked;
}

function toggleSelectAll(checked){
  document.querySelectorAll('.f-chk').forEach(cb => cb.checked = checked);
}

async function loadDir(dir){
  inSearchMode = false;
  currentDir = dir || '/';
  document.getElementById('btnClearSearch').classList.add('hidden');
  renderBreadcrumb(currentDir);
  const box = document.getElementById('fileList');
  box.innerHTML = '<div class="empty">正在读取网盘目录…</div>';
  try{
    const data = await api('/api/files?dir=' + encodeURIComponent(currentDir));
    renderFiles(data.files || []);
    document.getElementById('dirStatus').textContent = '共 ' + (data.files||[]).length + ' 项';
  }catch(e){
    box.innerHTML = '<div class="empty" style="color:#fca5a5">' + esc(e.message)
      + '<br><br><button class="btn btn-primary btn-sm" onclick="switchTab(\'account\')">去绑定百度账号</button></div>';
  }
}

async function doSearch(){
  const key = document.getElementById('searchInput').value.trim();
  if(!key){ toast('请输入搜索关键词'); return; }
  inSearchMode = true;
  document.getElementById('btnClearSearch').classList.remove('hidden');
  renderBreadcrumb(currentDir);
  const box = document.getElementById('fileList');
  box.innerHTML = '<div class="empty">正在全盘搜索…</div>';
  try{
    const data = await api('/api/search?key=' + encodeURIComponent(key));
    renderFiles(data.files || []);
    document.getElementById('dirStatus').textContent = '搜索到 ' + (data.files||[]).length + ' 项';
  }catch(e){
    box.innerHTML = '<div class="empty" style="color:#fca5a5">' + esc(e.message) + '</div>';
  }
}

function clearSearch(){
  document.getElementById('searchInput').value = '';
  loadDir(currentDir);
}

function enqueueItems(items){
  if(!items.length){ toast('请先勾选要下载的文件'); return; }
  pendingDownloadItems = items;
  const box = document.getElementById('dlSummaryBox');
  if(items.length === 1){
    const it = items[0];
    box.innerHTML = (it.isdir === 1 ? '📁 <strong>整目录下载：</strong>' : '📄 <strong>下载文件：</strong>')
      + esc(it.name) + (it.isdir !== 1 ? (' <span style="color:var(--muted)">(' + fmtSize(it.size) + ')</span>') : '');
  } else {
    const dirCnt = items.filter(x => x.isdir === 1).length;
    const fileCnt = items.length - dirCnt;
    box.innerHTML = '📦 <strong>批量下载：</strong>共选中 ' + items.length + ' 项'
      + (fileCnt ? ('（' + fileCnt + ' 个文件') : '（')
      + (dirCnt ? ((fileCnt ? '，' : '') + dirCnt + ' 个文件夹') : '') + '）';
  }
  document.getElementById('dlTargetDir').value = defaultDownloadDir || document.getElementById('setDownloadDir').value || '';
  document.getElementById('dlSetDefaultChk').checked = false;
  document.getElementById('dlConfirmModal').classList.remove('hidden');
}

function closeDlModal(){
  document.getElementById('dlConfirmModal').classList.add('hidden');
  pendingDownloadItems = [];
}

async function confirmStartDownload(){
  if(!pendingDownloadItems.length) return;
  const saveDir = document.getElementById('dlTargetDir').value.trim();
  const setDefault = document.getElementById('dlSetDefaultChk').checked;
  if(!saveDir){ toast('请选择保存目录'); return; }
  const items = pendingDownloadItems.slice();
  closeDlModal();
  toast('正在加入下载队列…');
  try{
    const data = await api('/api/tasks/add', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({items, save_dir: saveDir, set_default: setDefault})
    });
    if(setDefault){
      defaultDownloadDir = saveDir;
      document.getElementById('setDownloadDir').value = saveDir;
    }
    toast('已加入 ' + data.added + ' 个下载任务，正在后台多线程下载！');
    loadTasks();
  }catch(e){
    toast('添加失败：' + e.message, 4500);
  }
}

function openDirPicker(initialPath, onSelect){
  dpCallback = onSelect;
  document.getElementById('dirPickerModal').classList.remove('hidden');
  loadLocalDirs(initialPath || defaultDownloadDir || '/share');
}

function closeDirPicker(){
  document.getElementById('dirPickerModal').classList.add('hidden');
  dpCallback = null;
}

async function loadLocalDirs(targetPath){
  const listEl = document.getElementById('dpList');
  listEl.innerHTML = '<div class="empty" style="padding:24px">正在读取 NAS 目录…</div>';
  const showHidden = document.getElementById('dpShowHidden').checked ? '1' : '0';
  try{
    const data = await api('/api/local/dirs?path=' + encodeURIComponent(targetPath || '') + '&show_hidden=' + showHidden);
    dpCurrent = data.current || '/';
    dpParent = data.parent || '';
    document.getElementById('dpCurrentPath').textContent = dpCurrent;
    document.getElementById('dpBtnUp').disabled = !dpParent;
    document.getElementById('dpWritableBadge').innerHTML = data.writable
      ? '<span style="color:#86efac">✅ 可写</span>'
      : '<span style="color:#fca5a5">⚠️ 不可写</span>';

    const scBox = document.getElementById('dpShortcuts');
    scBox.innerHTML = (data.shortcuts || []).map(sc =>
      '<button type="button" class="shortcut-chip" onclick=\'loadLocalDirs(' + JSON.stringify(sc.path) + ')\'>' + esc(sc.label) + '</button>'
    ).join('');

    const dirs = data.dirs || [];
    if(!dirs.length){
      listEl.innerHTML = '<div class="empty" style="padding:24px">此目录下没有子文件夹（可直接点右下角选择当前目录，或新建文件夹）</div>';
      return;
    }
    listEl.innerHTML = dirs.map(d =>
      '<div class="dir-item" onclick=\'loadLocalDirs(' + JSON.stringify(d.path) + ')\'>'
      + '<span>📁</span><span style="flex:1">' + esc(d.name) + '</span><span style="color:var(--muted);font-size:12px">进入 ›</span></div>'
    ).join('');
  }catch(e){
    listEl.innerHTML = '<div class="empty" style="padding:24px;color:#fca5a5">' + esc(e.message)
      + '<br><br><button class="btn btn-sm" onclick="loadLocalDirs(\'/share\')">返回 /share</button></div>';
  }
}

function dpGoUp(){
  if(dpParent) loadLocalDirs(dpParent);
}

async function dpMkdir(){
  if(!dpCurrent) return;
  const name = prompt('在 ' + dpCurrent + ' 下新建文件夹名称：');
  if(!name || !name.trim()) return;
  try{
    const res = await api('/api/local/mkdir', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({parent: dpCurrent, name: name.trim()})
    });
    toast('已创建文件夹：' + name.trim());
    loadLocalDirs(res.path || dpCurrent);
  }catch(e){
    toast('创建失败：' + e.message, 4000);
  }
}

function confirmDirPicker(){
  if(!dpCurrent) return;
  const cb = dpCallback;
  const chosen = dpCurrent;
  closeDirPicker();
  if(cb) cb(chosen);
}

function downloadOne(idx){
  const f = currentFiles[idx];
  if(!f) return;
  enqueueItems([{path: f.path, name: f.server_filename, size: f.size, isdir: f.isdir}]);
}

function downloadSelected(){
  const items = [];
  document.querySelectorAll('.f-chk:checked').forEach(cb => {
    const f = currentFiles[Number(cb.dataset.idx)];
    if(f) items.push({path: f.path, name: f.server_filename, size: f.size, isdir: f.isdir});
  });
  enqueueItems(items);
}

const statusMap = {
  downloading: ['下载中', 'st-downloading'],
  queued: ['排队中', 'st-queued'],
  paused: ['已暂停', 'st-paused'],
  completed: ['已完成', 'st-completed'],
  failed: ['失败', 'st-failed']
};

async function loadTasks(){
  try{
    const data = await api('/api/tasks');
    const tasks = data.tasks || [];
    const totalSpeed = data.total_speed || 0;
    if(data.download_dir) defaultDownloadDir = data.download_dir;
    document.getElementById('taskDirLabel').textContent = data.download_dir || '-';

    const topSpeed = document.getElementById('topSpeed');
    if(totalSpeed > 0){
      topSpeed.textContent = '↓ ' + fmtSize(totalSpeed) + '/s';
      topSpeed.classList.remove('hidden');
    } else {
      topSpeed.classList.add('hidden');
    }

    const activeCount = tasks.filter(t => t.status === 'downloading' || t.status === 'queued').length;
    const badge = document.getElementById('activeBadge');
    if(activeCount > 0){
      badge.textContent = activeCount;
      badge.classList.remove('hidden');
    } else {
      badge.classList.add('hidden');
    }

    const box = document.getElementById('taskList');
    if(!tasks.length){
      box.innerHTML = '<div class="empty">暂无下载任务，去「网盘文件」挑一个文件测测速吧！</div>';
      return;
    }

    box.innerHTML = tasks.map(t => {
      const [label, cls] = statusMap[t.status] || [t.status, 'st-queued'];
      const pct = t.total_size > 0 ? Math.min(100, (t.downloaded / t.total_size) * 100) : (t.status==='completed'?100:0);
      const speedTxt = t.status === 'downloading'
        ? (fmtSize(t.speed_bps) + '/s · ' + t.threads + ' 线程 ' + fmtEta(t.total_size - t.downloaded, t.speed_bps))
        : (t.status === 'completed' ? '下载完成' : '');
      let btns = '';
      if(t.status === 'downloading' || t.status === 'queued'){
        btns += '<button class="btn btn-sm" onclick="taskAction(\'pause\',\'' + t.id + '\')">暂停</button>';
      }
      if(t.status === 'paused' || t.status === 'failed'){
        btns += '<button class="btn btn-primary btn-sm" onclick="taskAction(\'resume\',\'' + t.id + '\')">' + (t.status==='failed'?'重试':'继续下载') + '</button>';
      }
      btns += '<button class="btn btn-danger btn-sm" onclick="deleteTask(\'' + t.id + '\',false)">移除记录</button>';
      if(t.status === 'completed'){
        btns += '<button class="btn btn-danger btn-sm" onclick="deleteTask(\'' + t.id + '\',true)">删除记录及文件</button>';
      }
      return '<div class="task-card">'
        + '<div class="task-top"><div class="task-name">' + esc(t.file_name) + '</div><span class="task-status ' + cls + '">' + label + '</span></div>'
        + '<div class="prog-bg"><div class="prog-fg ' + (t.status==='completed'?'done':'') + '" style="width:' + pct.toFixed(1) + '%"></div></div>'
        + '<div class="task-meta"><span>' + fmtSize(t.downloaded) + ' / ' + fmtSize(t.total_size) + ' (' + pct.toFixed(1) + '%)</span><span style="color:#7dd3fc">' + esc(speedTxt) + '</span></div>'
        + (t.error ? '<div class="task-err">错误：' + esc(t.error) + '</div>' : '')
        + '<div class="task-path">保存至：' + esc(t.local_path) + '</div>'
        + '<div class="task-btns">' + btns + '</div>'
        + '</div>';
    }).join('');
  }catch(_){}
}

async function taskAction(action, id){
  try{
    await api('/api/tasks/action', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({action, id})
    });
    loadTasks();
  }catch(e){ toast(e.message); }
}

async function deleteTask(id, removeFiles){
  if(removeFiles && !confirm('确定同时删除 NAS 硬盘上已下载的文件吗？')) return;
  try{
    await api('/api/tasks/action', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({action:'delete', id, remove_files: removeFiles})
    });
    loadTasks();
  }catch(e){ toast(e.message); }
}

async function loadAccount(){
  try{
    const info = await api('/api/account');
    accountInfo = info;
    const pill = document.getElementById('topAccount');
    const sum = document.getElementById('accountSummary');
    if(!info.bound){
      pill.className = 'pill warn';
      pill.textContent = '未绑定百度账号';
      sum.innerHTML = '<div style="font-size:15px;font-weight:600;color:#fca5a5">尚未绑定百度网盘账号</div><div class="hint">请直接使用下方手机百度网盘 App 扫码登录即可。</div>';
    } else if(info.error){
      pill.className = 'pill warn';
      pill.textContent = '百度凭据异常';
      sum.innerHTML = '<div style="font-size:15px;font-weight:600;color:#fca5a5">凭据校验失败：' + esc(info.error) + '</div><div class="hint">请重新扫码登录刷新凭据。</div>';
    } else {
      pill.className = 'pill svip';
      pill.textContent = (info.vip_type === 2 ? '👑 ' : '👤 ') + info.username + ' · ' + info.vip_label;
      const pct = info.quota_total > 0 ? Math.min(100, (info.quota_used / info.quota_total) * 100) : 0;
      sum.innerHTML = '<div class="task-top"><div style="font-size:16px;font-weight:700">' + esc(info.username) + '</div><span class="pill svip">' + esc(info.vip_label) + '</span></div>'
        + '<div class="prog-bg"><div class="prog-fg" style="width:' + pct.toFixed(1) + '%"></div></div>'
        + '<div class="task-meta"><span>已用空间：' + fmtSize(info.quota_used) + ' / ' + fmtSize(info.quota_total) + '</span><span>' + pct.toFixed(1) + '%</span></div>';
    }
  }catch(_){}
}

function stopQRPoll(){
  if(qrTimer){ clearInterval(qrTimer); qrTimer = null; }
}

async function startQRLogin(){
  stopQRPoll();
  const box = document.getElementById('qrBox');
  const st = document.getElementById('qrStatusText');
  box.innerHTML = '<span style="color:#475569;font-size:13px">正在获取百度登录二维码…</span>';
  st.style.color = '#7dd3fc';
  st.textContent = '正在向百度服务器请求二维码…';
  try{
    const data = await api('/api/qr/create', {method:'POST'});
    qrSign = data.sign;
    box.innerHTML = '<img src="' + data.image_data + '" alt="百度扫码登录" style="width:184px;height:184px;display:block;image-rendering:pixelated">';
    st.textContent = data.message || '请使用手机「百度网盘 App」扫一扫登录';
    qrTimer = setInterval(pollQRStatus, 1500);
  }catch(e){
    qrSign = '';
    box.innerHTML = '<span style="color:#ef4444;font-size:13px">二维码加载失败</span>';
    st.style.color = '#fca5a5';
    st.textContent = '获取二维码失败：' + e.message;
  }
}

async function pollQRStatus(){
  if(!qrSign) return;
  const st = document.getElementById('qrStatusText');
  try{
    const data = await api('/api/qr/status?sign=' + encodeURIComponent(qrSign));
    st.textContent = data.message || '';
    if(data.status === 'scanned' || data.status === 'confirmed'){
      st.style.color = '#fcd34d';
    } else if(data.status === 'success'){
      stopQRPoll();
      qrSign = '';
      st.style.color = '#86efac';
      toast('扫码登录成功！正在加载你的网盘文件…');
      await loadAccount();
      setTimeout(()=>{ switchTab('files'); loadDir('/'); }, 800);
    } else if(data.status === 'expired' || data.status === 'cancelled' || data.status === 'error'){
      stopQRPoll();
      qrSign = '';
      st.style.color = '#fca5a5';
    }
  }catch(_){}
}

async function bindBaidu(){
  const bduss = document.getElementById('inputBduss').value.trim();
  const stoken = document.getElementById('inputStoken').value.trim();
  if(!bduss){ toast('请粘贴 BDUSS 或 Cookie 字符串'); return; }
  toast('正在向百度验证凭据…');
  try{
    await api('/api/account/bind', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({bduss, stoken})
    });
    document.getElementById('inputBduss').value = '';
    document.getElementById('inputStoken').value = '';
    toast('百度账号绑定成功！');
    await loadAccount();
    switchTab('files');
    loadDir('/');
  }catch(e){
    toast('绑定失败：' + e.message, 4500);
  }
}

async function unbindBaidu(){
  if(!confirm('确定解绑当前百度网盘账号吗？')) return;
  try{
    await api('/api/account/bind', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({clear: true})
    });
    toast('已解绑');
    loadAccount();
  }catch(e){ toast(e.message); }
}

async function loadSettings(){
  try{
    const s = await api('/api/settings');
    defaultDownloadDir = s.download_dir || '';
    document.getElementById('setDownloadDir').value = s.download_dir || '';
    document.getElementById('dirWritableBadge').innerHTML = s.dir_writable
      ? '<span style="color:#86efac">✅ 当前目录可写</span>'
      : '<span style="color:#fca5a5">⚠️ 目录不存在或不可写</span>';
    document.getElementById('setThreads').value = String(s.threads_per_task || 8);
    document.getElementById('setMaxParallel').value = String(s.max_parallel_task || 2);
    document.getElementById('setAppId').value = s.app_id || '250528';
    document.getElementById('setUA').value = s.user_agent || '';
    document.getElementById('secUser').value = s.username || '';
    document.getElementById('secDays').value = String(s.session_days || 7);
  }catch(_){}
}

async function saveTransferSettings(){
  try{
    await api('/api/settings', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({
        download_dir: document.getElementById('setDownloadDir').value.trim(),
        threads_per_task: Number(document.getElementById('setThreads').value),
        max_parallel_task: Number(document.getElementById('setMaxParallel').value),
        app_id: document.getElementById('setAppId').value,
        user_agent: document.getElementById('setUA').value.trim()
      })
    });
    toast('传输设置已保存并生效！');
    loadSettings();
  }catch(e){ toast('保存失败：' + e.message, 4000); }
}

async function saveSecurity(){
  try{
    await api('/api/security', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({
        action: 'update',
        old_password: document.getElementById('secOldPass').value,
        new_username: document.getElementById('secUser').value.trim(),
        new_password: document.getElementById('secNewPass').value,
        session_days: Number(document.getElementById('secDays').value)
      })
    });
    document.getElementById('secOldPass').value = '';
    document.getElementById('secNewPass').value = '';
    toast('安全设置已更新，其他设备会话已自动注销');
  }catch(e){ toast(e.message, 4000); }
}

async function revokeAll(){
  if(!confirm('确定注销全部已登录设备吗？当前浏览器也需要重新登录。')) return;
  try{
    await api('/api/security', {
      method: 'POST',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify({action: 'revoke_all'})
    });
    location.href = '/login';
  }catch(e){ toast(e.message); }
}

// 初始化加载
(async function init(){
  await loadAccount();
  if(accountInfo && accountInfo.bound && !accountInfo.error){
    loadDir('/');
  } else {
    switchTab('account');
  }
  loadTasks();
  setInterval(loadTasks, 1500);
})();
</script>
</body>
</html>
`
