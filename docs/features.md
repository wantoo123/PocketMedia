# PocketMedia 功能规格

> 这是当前版本的行为规格与验收依据。技术实现见 [architecture.md](architecture.md)，打包/媒体处理见 [build.md](build.md)。

## 1. 范围与角色

PocketMedia 是“移动硬盘里的私人视频站”：

- 主人：Windows 电脑 + 移动硬盘，负责启动、扫码、放视频；
- 观看者：同一 Wi-Fi 下的手机，扫码后浏览、播放、拖动、续播；
- 其他人：没有二维码/令牌进不来。

```text
解压 zip → 运行 exe → 扫描 videos/ → 显示二维码
手机扫码 → 换会话 Cookie → React 列表 → ArtPlayer 播放
```

## 2. V1 功能总表

| 模块 | V1 必须 |
|---|---|
| 桌面 | 启动/初始化、扫描/刷新、服务状态、二维码、复制带令牌链接、令牌重置、网卡选择、设置、日志、工具状态、缓存占用、关闭即退出 |
| 手机 | 扫码进入、分层文件夹浏览（面包屑/上一级）、列表、搜索、排序、缩略图、ArtPlayer、拖动/手势、前进/后退 15 秒、全屏/锁屏/快进/倍速、续播、上一个/下一个、错误态 |
| 服务 | 令牌/Cookie、私有来源、SPA、库 API、Range/HEAD、并发流限制、安全头、日志脱敏 |
| 媒体 | 直接播、MKV/TS remux、缩略图、10GB LRU 缓存、磁盘不足处理 |
| 库 | 递归扫描、文件夹、扩展名白名单、自然排序、稳定 ID、三态播放标记 |
| 打包 | full/lite zip、解压即用、配置/日志/缓存只写自身目录 |

## 3. 桌面端规格（MyGo 原生 UI）

单窗口、保留系统标题栏、无托盘；窗口内分概览 / 设置 / 日志三页。默认窗口 1200×800（`state.go`），最小 880×620。

### 3.1 启动与初始化

- 以 `os.Executable()` 所在目录为根；
- 创建 `videos/`、`data/`、`data/cache/{meta,thumbs,subs,remux}`、`logs/`；
- 加载/创建 `data/config.json`；损坏则备份为 `config.json.corrupt-<时间>` 并用默认值；
- 检测 `tools/ffmpeg.exe`、`tools/ffprobe.exe`，显示版本/缺失；
- 后台扫描视频库，显示进度；
- 绑定端口（默认 7788，冲突顺延 10 个）；
- 生成访问令牌，选择局域网 IPv4，显示二维码和地址。

### 3.2 主窗口

窗口保留 Windows 系统标题栏，默认 1200×800，最小 880×620；界面固定浅色“放映票根”视觉（冷灰墙面 `#e4e8ec` + 白色票根 `#ffffff`、墨色文字 `#111a22`、票根红 `#c2372a`），由 MyGo 原生控件与自绘 SVG/绘制实现，不使用 WebView。顶部 56px 顶栏包含 28px 应用图标、产品名、tagline、概览/设置/日志纯文字导航（激活项 2px 红色下划线）、状态圆点与版本号；顶栏状态只显示“运行中 / 正在启动… / 启动失败 / 已停止”，实际监听端口显示在概览页。

**概览**：
- 左侧 336px 白色票根：顶部 8px 红条、`手机入场券` 与 `No. <当前监听端口>`、248px 二维码（服务未启动时显示“服务未启动 / 暂无二维码”占位）、虚线撕口与两侧圆形缺口、等宽可换行访问地址、复制访问链接与重新生成令牌按钮（服务未运行时禁用）；
- 右侧标题随服务状态切换为“手机已可扫码观看 / 正在启动服务 / 服务启动失败 / 网络服务未运行”，并保留配置损坏恢复、视频库不可用提示；
- 2×2 分区：服务（访问网卡下拉、回环/虚拟网卡/链路本地 warning、监听端口/并发/会话读数或启动状态文案、“重试启动”按钮）、视频库（目录、视频数量与总大小、最近扫描时间、扫描进度与计数、扫描失败与绝对路径提示、重新扫描/打开视频文件夹）、媒体工具（ffmpeg/ffprobe 状态圆点与版本或“缺失”、重新检测与检测中提示）、缓存（已用/上限、进度条与 ≥90% 警告）；
- 网卡切换即时刷新二维码与地址；复制链接写剪贴板并 toast；重新生成令牌清空旧二维码并刷新；扫描中禁用重新扫描。

**设置**：两栏（视频库/服务、媒体/日志与外观）+ 固定 64px 底栏。字段包含视频库目录（含“解析为”绝对路径预览与绝对路径 warning）、端口、最大并发流、MKV / TS remux 开关、缩略图开关、缓存上限 (GB)、日志级别、主题；另显示安全说明、语言与数据目录；保留错误/需重启提示与“立即重启”、保存设置 / 放弃修改。

**日志**：最近 100 行三列表格（时间 / 级别 / 消息），每 2 秒刷新并跟随末尾；解析 slog 文本行为三列，INFO / WARN / ERROR 级别胶囊，字段部分 muted、长消息折行，解析失败原样显示在消息列；支持选中文本与打开日志文件夹。

**关闭行为**：关闭窗口 = 停止 HTTP、取消扫描/remux/缩略图任务、关闭日志并退出；手机正在播放会中断，不加确认；端口释放，无托盘残留。

### 3.3 设置

| 设置 | 默认 | 说明 |
|---|---|---|
| 视频库目录 | `videos` | 相对 exe；可填 `.`；绝对路径标注非便携 |
| 端口 | 7788 | 1024–65535；冲突顺延 |
| 最大并发流 | 6 | 超出 503 |
| MKV remux | 开 | 关闭后 MKV/TS 只提示在电脑打开 |
| 缩略图 | 开 | 关闭/无 ffmpeg 时渐变封面 |
| 缓存上限 | 10 GB | 5–50GB；LRU |
| 日志级别 | info | debug 记录访问日志 |
| 主题 | 跟随系统 | 写入 `data/config.json` 并调用 `mygo.Theme.SetSource`；当前桌面界面固定浅色，深色变体待后续 |
| 语言 | zh-CN | V1 仅中文 |

V1 不提供：PIN、下载、关闭到托盘、启动最小化、自定义缓存目录。

### 3.4 关闭行为

- 点关闭：停止 HTTP、取消扫描/remux/缩略图、关闭日志、退出；
- 手机正在播放会中断；V1 不加确认；
- 端口释放，无托盘残留。

## 4. 手机端规格（React + ArtPlayer）

### 4.1 扫码进入

- 二维码内容：`http://<ip>:<port>/?t=<token>`；
- 服务端校验令牌 → 设置 HttpOnly 会话 Cookie → 302 到 `/`；
- 无令牌/过期：页面提示“访问已失效，请在电脑上重新扫码”；
- 用系统相机/浏览器扫码；微信内置浏览器可能限制全屏。

### 4.2 视频列表

- 分层文件夹浏览：根目录显示文件夹卡片（含递归视频数）与根目录视频；
- 进入文件夹后显示子文件夹、当前文件夹的直接视频；面包屑可逐级返回，另有“上一级”返回箭头；
- 当前文件夹没有直接视频、但有子文件夹时，提示进入子文件夹；
- 视频项：名称、所在文件夹、大小、格式角标；
- 有缩略图显示缩略图，否则渐变封面 + 扩展名角标；
- 搜索：限定当前文件夹及其子文件夹，匹配文件名/文件夹，即时过滤，不区分大小写；无结果时可清除搜索或改为全库搜索；
- 排序：名称（自然排序）、修改时间、大小；文件夹始终按名称自然排序；
- 数量几十到几百，普通列表，不做虚拟滚动。

### 4.3 播放页

- ArtPlayer 5.4.0，容器 16:9；
- 显式 `type`（mp4/webm）；
- `poster` 使用缩略图；
- 原生进度条 + 手势 seek；
- 播放器左右提供前进/后退 15 秒按钮；按钮位于 ArtPlayer 图层内，原生全屏与网页全屏下仍可见；按钮随底部控制栏一起自动显示/隐藏，不常驻悬浮；
- `playsInline`、全屏/网页全屏、锁屏、长按快进、倍速；
- 上一个/下一个按当前文件夹的可见列表/搜索结果与排序；
- 续播：`localStorage`，提示“已从 xx:xx 继续”/“从头”；
- 结束/关闭时更新进度；
- 错误：`video:error` 显示“无法播放/请在电脑打开”。

V1 不显示下载按钮，不启用 PiP/AirPlay（P1 开启）。

### 4.4 兼容性提示

- `direct`：直接播；
- `remux`：显示“正在准备，画质不变”，轮询进度，完成后播放；
- `unsupported`：显示“此格式无法在手机浏览器播放，请在电脑上打开”，显示文件名/文件夹。

### 4.5 主题与适配

- 默认深色，支持跟随系统；
- 安全区、`100dvh`、44px 点击区、横竖屏、刘海屏；
- 顶部刷新按钮。

## 5. 服务与安全规格

- 媒体 API 只读：GET/HEAD；唯一写缓存的 POST 是 `/prepare`；
- 会话：HttpOnly、SameSite=Lax、Path=/、24h 滑动；
- 来源：只接受私有 IPv4；
- 无 PIN、无账号、无下载；
- 安全头：nosniff、no-referrer、CSP、frame-ancestors；
- CSP 允许 `style-src 'unsafe-inline'`（ArtPlayer）和 `media-src blob:`（字幕 Blob）；
- 并发流 6；超出 503 + `Retry-After`；
- 日志不记录令牌/会话 ID。

## 6. 视频库与媒体规格

- 根目录 `videos/`（可配置）；
- 递归子目录；跳过隐藏/系统/回收站/符号链接；
- 扩展名：mp4/m4v/mov/webm/mkv/avi/wmv/flv/ts/m2ts；
- 排序：自然排序；
- 层级：前端按 `folder` 路径构建文件夹树并分层浏览；文件夹卡片显示递归视频数；
- 播放标记：`direct`/`remux`/`unsupported`；
- 缩略图：V1 必须，懒生成，480px JPEG，缓存，失败回退；
- remux：MKV/TS H.264/AAC → MP4 缓存，V1 必须；
- 删除/改名：请求 404，提示刷新；
- 元数据/字幕：P1，不在 V1。

## 7. 用户流程

### 7.1 首次运行

```text
解压 zip → 双击 exe
  → 检测 tools（full/lite）
  → 创建 videos/data/logs
  → 扫描（可能 0 个）
  → 启动服务、选端口、生成令牌
  → 显示二维码
  → 放视频 → 点“重新扫描”
```

### 7.2 手机扫码播放

```text
扫码 → 换 Cookie → 列表
  → 点视频 → /watch/{id}
  → GET /playback
      ├─ direct → ArtPlayer
      └─ remux → POST /prepare → 轮询 → ArtPlayer
  → 拖动/暂停 → localStorage
```

### 7.3 remux

```text
列表标记“需要准备”
  → GET /playback mode=remux
  → POST /prepare（幂等）
  → 显示进度（首次可能几十秒到几分钟）
  → ready → ArtPlayer { url, type:mp4 }
  → 再次播放命中缓存
```

### 7.4 不支持

```text
/playback mode=unsupported
  → 显示文件名/文件夹
  → “请在电脑上打开原文件”
  → 无下载按钮
```

### 7.5 令牌失效/重启

```text
API/视频返回 401
  → 前端显示“请重新扫码”
  → 回电脑看二维码
```

### 7.6 关闭

```text
关闭窗口
  → 停服、释放端口、退出
  → 手机播放中断
```

## 8. API 规格

所有 API 默认要求会话 Cookie；只有 `/`、`/assets/*`、`/api/auth/status` 公共。

### 8.1 认证

| 方法 | 路径 | 行为 |
|---|---|---|
| GET | `/?t=<token>` | 有效：建会话、Set-Cookie、302 `/`；无效：401/提示重扫 |
| GET | `/api/auth/status` | `{authorized, version}`；公共 |
| POST | `/api/auth/logout` | 清除当前会话，204 |

Cookie：

```http
Set-Cookie: pm_session=<random>; HttpOnly; SameSite=Lax; Path=/; Max-Age=86400
```

### 8.2 状态/健康

`GET /api/health`（auth）：

```json
{
  "ok": true,
  "version": "0.1.0",
  "library": {"ready": true, "count": 128},
  "tools": {"ffmpeg": true, "ffprobe": true}
}
```

### 8.3 视频库

`GET /api/library`（auth；ETag/304）：

```json
{
  "scanId": 12,
  "scannedAt": "2026-12-12T10:00:02+08:00",
  "rootName": "videos",
  "count": 128,
  "totalBytes": 356000000000,
  "folders": [
    {"path": "电影", "count": 40},
    {"path": "剧集/第一季", "count": 12}
  ],
  "items": [
    {
      "id": "3f2a9c1d8b7e6f5a4c3d2e1f0a9b8c7d",
      "name": "星际穿越.mp4",
      "folder": "电影",
      "size": 3200000000,
      "mtime": "2026-11-30T21:14:05+08:00",
      "ext": "mp4",
      "playable": "direct",
      "hasThumb": true
    }
  ]
}
```

- `playable`：`direct`/`remux`/`unsupported`；
- `durationMs/width/height` 属于 P1，V1 不返回；
- 无真实路径；`folder` 仅展示；
- 不支持分页；几百个一次下发。

### 8.4 播放

`GET /api/media/{id}/playback`（auth）：

```json
{
  "mode": "direct | remux | unsupported",
  "status": "ready | idle | preparing | failed",
  "progress": 0.42,
  "etaSeconds": 12,
  "url": "/api/media/<id>/stream",
  "type": "mp4",
  "reason": "codec_unsupported"
}
```

- `direct`：`url=/stream`；
- `remux` ready：`url=/stream?rendition=remux`，`type=mp4`；
- `remux` idle：前端调 `POST /prepare`；
- `unsupported`：无 `url`，`reason` 说明。

`POST /api/media/{id}/prepare`（auth，幂等）：

- 缓存就绪：200 `{status:"ready"}`；
- 入队：202 `{status:"preparing"}`；
- 不可 remux：409 `{error:"unsupported", reason:...}`。

### 8.5 视频流

`GET/HEAD /api/media/{id}/stream`（auth）：

```http
HTTP/1.1 206 Partial Content
Accept-Ranges: bytes
Content-Range: bytes 1048576-2097151/3200000000
Content-Length: 1048576
Content-Type: video/mp4
ETag: "3f2a-3200000000-1764518045"
Cache-Control: private, max-age=0, must-revalidate
```

- 原文件或 `?rendition=remux`；
- Range/If-Range/HEAD 走 `ServeContent`；
- 416 由标准库处理；
- 并发超限 503 + `Retry-After`。

### 8.6 缩略图

`GET /api/media/{id}/thumb?v=<mtime>-<size>`（auth）：

- 命中：`image/jpeg`；
- 未命中：同步生成（最长 10 秒）或返回占位；
- 失败：404/占位，前端渐变；
- 缓存头：`private, max-age=31536000, immutable`（`v` 破缓存）。

### 8.7 错误格式

```json
{"error":"unauthorized","code":"session_expired"}
```

| 状态 | 场景 |
|---|---|
| 401 | 无/过期会话 |
| 403 | 非私有来源 |
| 404 | 文件不存在/ID 无效 |
| 405 | 非 GET/HEAD（媒体内容） |
| 409 | prepare 不可执行 |
| 429 | 认证失败限速（P1） |
| 503 | 并发流超限/服务未就绪 |

### 8.8 SPA 回退

- `/`、`/watch/*` 返回 `index.html`；
- `/assets/*` 直接静态文件；
- API 路径未命中返回 JSON 404，不回退 HTML。

## 9. 配置规格

```json
{
  "schema": 1,
  "library": {
    "dir": "videos",
    "extensions": ["mp4", "m4v", "mov", "webm", "mkv", "avi", "wmv", "flv", "ts", "m2ts"]
  },
  "server": {
    "port": 7788,
    "portFallback": 10,
    "maxConcurrentStreams": 6
  },
  "media": {
    "remux": true,
    "thumbnails": true,
    "cacheMaxGB": 10
  },
  "access": {
    "sessionHours": 24,
    "allowOnlyPrivate": true
  },
  "ui": {
    "theme": "system",
    "language": "zh-CN"
  },
  "logging": {
    "level": "info",
    "maxSizeMB": 10,
    "maxBackups": 7
  }
}
```

- 缓存目录 V1 固定 `data/cache`；
- 无 PIN/下载/托盘/服务端进度字段；
- 原子写；损坏备份；令牌不进配置。

## 10. 手机本地进度

`localStorage` 键：`pm.progress.v1`

```json
{
  "3f2a9c1d8b7e6f5a4c3d2e1f0a9b8c7d": {
    "position": 7833.2,
    "duration": 10140,
    "updatedAt": 1765500000
  }
}
```

- 每 5 秒（节流）、暂停、`pagehide`、结束更新；
- 结束删除；
- 位置 <10s 或 >95% 不提示续播；
- 按 origin（IP:port）隔离，换地址会丢进度；
- 不做跨设备/服务端同步。

## 11. V1 验收标准

### 11.1 功能

- [ ] full zip 解压后识别 tools；lite zip 自动降级；
- [ ] 空目录创建 `videos/`、`data/config.json`、`data/cache/`、`logs/`；
- [ ] 放视频 → 重新扫描 → 手机列表出现；
- [ ] 多级文件夹按层级展示；面包屑/上一级可逐级返回；文件夹内搜索只匹配当前子树；
- [ ] 扫码一次成功，无需输入地址；
- [ ] MP4 直接播，进度条/手势拖动可 seek；
- [ ] MKV(H.264/AAC) 首次显示准备进度，完成后可播/拖动；再次命中缓存；
- [ ] AVI/RMVB/HEVC 不支持时提示“请在电脑打开”，无下载按钮；
- [ ] 缩略图懒加载，删除 tools 后回退渐变；
- [ ] 续播生效；上一个/下一个在当前文件夹/搜索结果内正常；
- [ ] 播放页前进/后退 15 秒按钮生效，网页全屏/原生全屏下仍可用；
- [ ] 中文/空格/#/%/emoji 文件名正常；
- [ ] 3GB MP4 Range 播放正常；
- [ ] 缓存超过 10GB 时按 LRU 淘汰；正在播放的缓存不被删除；
- [ ] 两台手机可同时访问（受并发流限制）；
- [ ] 关闭窗口即停服退出，端口释放；
- [ ] 重启后旧 Cookie 失效，二维码更新。

### 11.2 安全

- [ ] 无令牌/Cookie 访问库 API 返回 401；
- [ ] 伪造/过期令牌 401；
- [ ] 非私有来源被拒绝；
- [ ] `../`、编码、反斜杠、ADS、目录联接无法越出 `videos/`；
- [ ] 安全头齐全；CSP 允许 ArtPlayer inline style/Blob，不放开脚本/连接；
- [ ] 日志无令牌/会话 ID；
- [ ] 媒体内容只接受 GET/HEAD；`/prepare` 只写 `data/cache/`；
- [ ] 不存在 `/download` 与 PIN 相关端点；
- [ ] ffmpeg 不经过 shell，文件名不能注入参数。

### 11.3 便携

- [ ] zip 只含 exe、tools、说明/许可证；无 data/logs/videos/.mygo-files/测试视频；
- [ ] full/lite 可在另一台电脑/盘符运行；
- [ ] 解压覆盖旧版本保留 data/logs/videos；
- [ ] 程序自身不写 AppData/注册表；
- [ ] 删除目录即卸载；
- [ ] 只读介质明确报错。

### 11.4 体验/性能

- [ ] 几百个视频列表首屏 <1 秒（局域网）；
- [ ] 搜索/滚动不卡；
- [ ] 缩略图不阻塞视频流；remux 期间其他视频可播；
- [ ] ArtPlayer 切视频无双重实例/泄漏；StrictMode 正常；
- [ ] 手机横竖屏/全屏/锁屏恢复；
- [ ] 扫描几百个文件 UI 不冻结；
- [ ] 端口顺延显示正确。

## 12. P1（V1 之后）

- ffprobe 列表元数据（时长/分辨率/编码）；
- 侧挂 + 内嵌文本字幕（WebVTT，GBK 检测）；
- 网格视图、最近播放；
- 设备列表、认证失败限速；
- 缓存管理 UI、任务队列 UI、手动清理；
- 关窗时“有设备在播”提醒；
- 本机 SSD 缓存（`media.cacheDir`）；
- 播放器内上一个/下一个快捷入口；
- PiP/AirPlay 真机验收；
- 库索引缓存/定时重扫。

## 13. P2（后续方向）

- 实时转码/HLS；
- 多根视频库；
- mDNS 稳定主机名；
- 投屏/DLNA/Chromecast；
- 多用户/分享链接；
- HTTPS/自签证书；
- PWA；
- macOS/Linux。

## 14. 明确不做（V1 及产品边界）

- 下载原文件（按钮/API；浏览器自身保存视频流不可控，不做 DRM）；
- PIN、账号密码、多用户；
- 托盘/关窗后台运行；
- 服务端观看进度；
- 上传、删除、重命名、移动视频；
- 公网访问、DDNS、UPnP；
- 遥测、CDN/在线字体与脚本等外部资源、广告。
