# PocketMedia 技术方案

> 本文描述当前 0.1.0 版本的实现架构。功能行为见 [features.md](features.md)，打包与媒体处理细节见 [build.md](build.md)。

## 1. 目标与约束

V1 是一个 Windows 10/11 x64 的便携式局域网媒体服务器：

- 发布为**一个 zip**，解压到移动硬盘任意目录即可运行；
- 同目录 `videos/` 为只读视频库，支持多级文件夹；
- 手机浏览器通过二维码访问，浏览、播放、拖动进度；
- 配置、日志、缓存只写程序自身目录；
- 不安装、不依赖注册表、不写 `%AppData%`/`%LocalAppData%`；
- 不做转码、不做下载、不做 PIN/账号、不做托盘；
- 关闭窗口即停止服务并退出；
- 桌面客户端采用 MyGo 原生 UI，默认窗口 1200×800，概览 / 设置 / 日志三页“放映票根”浅色界面；界面字体嵌入 Newsreader / Libre Franklin（SIL OFL 1.1），中文回退系统 `SimSun` / `Microsoft YaHei`。

技术基线：Go `1.27.4`、MyGo `v0.10.0`、React 19、TypeScript、Vite、ArtPlayer `5.4.0`。实际开发以 lockfile 固定依赖。

## 2. 系统架构

```text
┌─────────────── PocketMedia.exe（单进程） ───────────────┐
│                                                        │
│  MyGo 主窗口（UI 线程）        Go HTTP Server（goroutine）│
│  ├─ 状态 / 二维码              ├─ auth middleware        │
│  ├─ 地址 / 网卡                ├─ SPA / assets           │
│  ├─ 库 / 扫描 / 设置           ├─ /api/library           │
│  ├─ 工具 / 缓存 / 日志          ├─ /api/playback          │
│  └─ 关闭 = 退出                └─ /api/stream (Range)     │
│                                                        │
│  Library（内存索引）   Media Jobs（remux/thumbnail 队列） │
│  Config/Log/Cache（自身目录）  ffmpeg/ffprobe 子进程     │
└────────────────────────────────────────────────────────┘
```

同一进程内：

- MyGo 原生 UI 负责桌面窗口和二维码；
- `net/http` 对局域网提供 React SPA、API 和视频流；
- ffmpeg/ffprobe 以独立子进程运行，不链接进 Go 二进制；
- 视频索引在内存，配置用 JSON，无数据库。

## 3. 技术栈

| 层 | 技术 | 版本/约束 | 用途 |
|---|---|---|---|
| 语言 | Go | 1.27.4 | 服务、扫描、媒体任务 |
| 桌面 UI | MyGo 原生 UI | v0.10.0 | 三页窗口（概览 / 设置 / 日志）、二维码、设置、日志 |
| 桌面字体 | Newsreader / Libre Franklin（静态 Latin 子集） | SIL OFL 1.1 | 标题、缓存大数字、正文与等宽/胶囊标签 |
| HTTP | `net/http` | 标准库 | 路由、鉴权、Range、SPA |
| 视频流 | `http.ServeContent` | 标准库 | Range/HEAD/条件请求 |
| 配置 | JSON + 原子写 | 标准库 | `data/config.json` |
| 日志 | `log/slog` + 滚动 | 标准库 + 轻量 writer | `logs/` |
| 路径安全 | `os.Root` | Go 1.24+ | 视频库不越界 |
| 扫码库 | `rsc.io/qr` | 固定版本 | 生成二维码图片 |
| 媒体工具 | ffmpeg/ffprobe | LGPL 构建，锁定版本+SHA-256 | remux/缩略图/探测/字幕 |
| 前端 | React + TypeScript + Vite | React 19，lockfile | 手机页面 |
| 路由 | `react-router-dom` | 锁定 | `/`、`/watch/:id` |
| 播放器 | ArtPlayer | **5.4.0** | 移动端播放 UI |
| 静态资源 | `go:embed all:web/dist` | 编译期嵌入 | 单 exe 携带前端 |
| 打包 | `mygo build -skip-installer` + zip | 脚本 | full/lite 发布包 |

不引入：数据库、Gin/Echo、WebView2、Electron、HLS/DASH、CDN/在线字体与脚本等外部资源、遥测。桌面端仅嵌入 SIL OFL 许可的本地字体文件。

直接依赖：

- Go：`github.com/egoist/mygo v0.10.0`、`rsc.io/qr`；构建工具 `github.com/egoist/mygo/cmd/mygo`；其余用标准库。
- npm：`react`/`react-dom` 19、`react-router-dom`、`artplayer@5.4.0`；开发依赖 `@types/react`、`@types/react-dom`、`@vitejs/plugin-react`、`typescript`、`vite`、`vitest`（锁 lockfile）。

## 4. 进程模型与生命周期

### 4.1 线程/协程

- MyGo 主线程：窗口、事件、二维码刷新；
- HTTP server：独立 goroutine，`http.Server`；
- 扫描：独立 goroutine，构建新索引后原子替换；
- remux 队列：并发 1；
- 缩略图/ffprobe 队列：并发 2；
- ffmpeg/ffprobe：`exec.CommandContext` 子进程。

UI 状态通过加锁/原子快照传递；不要在 MyGo 事件回调里做扫描或 ffmpeg 阻塞操作。

### 4.2 启动顺序

1. `os.Executable()` → `base`；
2. 在 `mygo.Run` 前调用 `App.SetPath`：
   - `PathUserData` → `<base>/data`
   - `PathCache` → `<base>/data/cache`
   - `PathLogs` → `<base>/logs`
   - `PathTemp` → `<base>/data/tmp`
3. 不使用 `WindowOptions.StateKey`；窗口位置/大小自己写 `data/state.json`，避免 MyGo 写 `window-state.json`；
4. 不使用 `App.RequestSingleInstanceLock`（按应用名加锁会干扰不同目录的便携副本）；用 `data/app.lock` 防止同一目录重复启动；
5. 不配置开机启动、自动更新、托盘；
6. 创建 `videos/`、`data/`、`data/cache/{meta,thumbs,subs,remux}`、`logs/`；
7. 加载配置（损坏则备份并用默认值）；
8. 检测 `tools/ffmpeg.exe`、`tools/ffprobe.exe`（带超时的 `-version`）；
9. 打开 `os.Root(videos)`，后台扫描；
10. 绑定端口（7788，冲突顺延 10 个）；
11. 生成访问令牌，枚举私有 IPv4，显示二维码；
12. 手机扫码 → 会话 Cookie → 播放。

### 4.3 关闭顺序

关闭窗口 = 退出：

1. 停止接受新请求；
2. 关闭 HTTP listener；
3. 取消扫描/remux/缩略图任务；
4. 关闭 `os.Root`、日志、配置文件；
5. 退出 MyGo 事件循环。

手机正在播放会中断；V1 不加确认对话框。

## 5. HTTP 服务与鉴权

### 5.1 监听与来源

- 监听 `0.0.0.0:<port>`（IPv4）；
- 只接受私有来源：`10/8`、`172.16/12`、`192.168/16`、`127/8`、`169.254/16`；
- 不做 `100.64/10`（Tailscale/CGNAT）默认放行；需要时 P1 加。
- 检查 `RemoteAddr`，不信任 `X-Forwarded-For`。

### 5.2 二维码令牌

- 令牌：16 字节 `crypto/rand`，Base32 无填充（约 26 字符）；
- 只存在内存，每次启动重新生成；
- 二维码内容：`http://<ip>:<port>/?t=<token>`；
- 桌面可“重新生成令牌”：清空会话、换令牌、刷新二维码；
- 同一令牌可多设备使用，直到重启/重置；不是一次性令牌；
- 桌面用 `rsc.io/qr` 生成 `image.Image`，再交给 MyGo `ui.NewBitmap` 绘制；白底黑码、留静区、240–320px。

### 5.3 会话

- 校验 `t` 成功后生成 32 字节会话 ID；
- `Set-Cookie: pm_session=<id>; HttpOnly; SameSite=Lax; Path=/; Max-Age=86400`；
- Cookie 不设 `Secure`（局域网 HTTP）；
- 会话存内存 map，24 小时滑动过期，服务重启全部失效；
- 页面/媒体请求都要求会话；API 未授权返回 401 JSON。

流程：

```text
GET /?t=token
  → 常数时间比较
  → 有效：建会话、Set-Cookie、302 到 /
  → 无效：401/SPA 提示“请重新扫码”（无 PIN 解锁页）
```

### 5.4 路由

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/` | SPA；带 `t` 时换 Cookie 并 302 |
| GET | `/assets/*` | 内嵌静态资源 |
| GET | `/api/auth/status` | 公共；`{authorized, version}` |
| POST | `/api/auth/logout` | 清除会话 |
| GET | `/api/health` | 运行状态/工具状态 |
| GET | `/api/library` | 视频库 JSON；ETag/304 |
| GET | `/api/media/{id}/playback` | `direct/remux/unsupported` + 状态/URL/type |
| POST | `/api/media/{id}/prepare` | 幂等入队 remux |
| GET/HEAD | `/api/media/{id}/stream` | Range 流；`?rendition=remux` |
| GET | `/api/media/{id}/thumb?v=...` | 缩略图 JPEG |
| GET | `/api/media/{id}/subtitles` | P1，不在 V1 |

响应格式、错误码见 [features.md](features.md) 第 8 节。

### 5.5 安全头

```text
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
X-Frame-Options: DENY
Content-Security-Policy: default-src 'self'; script-src 'self';
  style-src 'self' 'unsafe-inline'; img-src 'self' data:;
  media-src 'self' blob:; object-src 'none'; base-uri 'none';
  form-action 'none'; frame-ancestors 'none'
```

- `style-src 'unsafe-inline'`：ArtPlayer 注入样式；
- `media-src blob:`：ArtPlayer 字幕 Blob；
- 不开 CORS；
- 静态资源：hash 文件长期缓存，`index.html` no-cache。

### 5.6 服务器超时

- `ReadHeaderTimeout` 5s；
- `IdleTimeout` 60s；
- `WriteTimeout` 0（视频流不截断）；
- 媒体流用信号量限 6 路，超出 503 + `Retry-After`。

## 6. 播放链路

### 6.1 三种状态

| 状态 | 条件 | 行为 |
|---|---|---|
| `direct` | MP4/MOV/WebM + 浏览器支持的编码 | 原文件 Range 播放 |
| `remux` | MKV/TS 等容器不兼容，但 H.264 + AAC/MP3 等编码兼容 | ffmpeg `-c copy` 转 MP4 缓存后 Range 播放 |
| `unsupported` | 无 ffmpeg、remux 失败、编码不支持 | 提示“请在电脑上打开”，不下载、不转码 |

`GET /playback` 返回：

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

- `remux` 未开始：`status=idle`；前端 `POST /prepare` 后轮询；
- `remux` 就绪：`url` 带 `?rendition=remux`，`type=mp4`；
- `unsupported`：无 `url`，前端显示错误页。

### 6.2 Range 流

- `GET/HEAD /api/media/{id}/stream`；
- 用 `os.Root.Open(relPath)` + `http.ServeContent`；
- 显式 MIME 映射，不依赖 Windows 注册表：

| 扩展名 | Content-Type |
|---|---|
| mp4/m4v | video/mp4 |
| mov | video/quicktime |
| webm | video/webm |
| mkv | video/x-matroska（仅供 remux 探测） |
| ts/m2ts | video/mp2t |

- `Accept-Ranges: bytes`、`Content-Length`、`Last-Modified`；
- ETag = `size-mtime` 的强 ETag；
- 支持 `If-Range`/`If-None-Match`/多段 Range；
- 不目录列出、不暴露真实路径、URL 只用 32 位 hex ID。

### 6.3 ArtPlayer 集成

依赖固定 `artplayer@5.4.0`。V1 不做第二套播放器 UI；初始化失败直接显示错误/不支持。

React 封装规则：

- `useEffect` 创建一次，`art.destroy(false)` 清理；
- 视频/URL 变化用 `key={mediaId + playbackUrl}` 重新挂载；
- 流地址无扩展名，必须显式传 `type`（`mp4`/`webm`）；
- ±15 秒按钮：通过 `art.layers` 在播放器左右居中放入自定义按钮，点击设置 `art.backward/forward = 15`；图层位于 ArtPlayer 容器内，原生全屏与网页全屏均可见；按钮与底部控制栏同步自动显示/隐藏（`art-control-show`/`art-hover`）；
- 进度自管：`autoPlayback: false`，监听 `video:timeupdate`/`video:pause`/`video:ended`；
- 错误：监听 `video:error`，切到“无法播放”状态；
- 字幕 P1 才接入；V1 不加载字幕。

V1 配置：

```ts
const art = new Artplayer({
  container,
  url,
  type,                    // 必填：mp4/webm
  poster: thumbUrl,        // 缩略图
  lang: 'zh-cn',
  theme: '#4D6BFE',
  playsInline: true,
  fullscreen: true,
  fullscreenWeb: true,
  setting: true,
  playbackRate: true,
  subtitleOffset: false,   // P1
  miniProgressBar: true,
  gesture: true,
  lock: true,
  fastForward: true,
  autoOrientation: true,
  airplay: false,          // P1
  pip: false,              // P1
  mutex: true,
  autoPlayback: false,
  autoMini: false,
  hotkey: true,
  volume: 1,
  moreVideoAttr: { preload: 'metadata' },
})
```

已知约束：

- iOS 原生全屏走 `webkitEnterFullscreen`，会切系统控件；`fullscreenWeb` 保留自定义控件；
- `FULLSCREEN_WEB_IN_BODY` 默认 true，React 下需实测，异常时设 false；
- 移动端识别不完美；用真机验收；
- `MOBILE_CLICK_PLAY` 默认 false；V1 不改，保持默认；
- 标准构建按 last 1 Chrome；iOS 不通过时换 `artplayer/legacy`；
- 无障碍弱于原生，V1 接受；
- 5.4.0 无独立 CSS，样式由 JS 注入；不要额外 import CSS。

## 7. 视频库扫描与索引

- 根目录：`<base>/videos`（可配置相对路径，默认 `videos`）；
- `os.OpenRoot` 后用 `Root.FS()` + `fs.WalkDir`；
- 不跟随符号链接/目录联接；跳过以点开头的条目、`$RECYCLE.BIN`、`System Volume Information`、`.Trash`、`@eaDir`、`#recycle`；
- 扩展名白名单：mp4/m4v/mov/webm/mkv/avi/wmv/flv/ts/m2ts；
- 条目：`id`（相对路径 SHA-256 前 16 字节，hex 32 字符）、name、folder、size、mtime、ext；
- 排序：自然排序（数字按数值），前端可切换名称/时间/大小；
- 层级：前端根据条目的 `folder` 路径构建文件夹树；当前层显示子文件夹（递归视频数）与直接视频，搜索限定当前文件夹子树；API 不新增字段；
- 扫描不跑 ffprobe；
- 重扫：后台构建新索引，完成后原子替换；旧索引继续服务；
- 手动“重新扫描”；V1 不做文件监听；
- 规模：几十到几百个，JSON 不到 100KB；不做分页/虚拟滚动。

## 8. 媒体处理

详细规格见 [build.md](build.md)。

- **remux（V1）**：MKV/TS H.264/AAC → MP4，`-c copy -movflags +faststart`；
- 缓存：`data/cache/remux/<key>.mp4`，key 含 mediaID/size/mtime/ffmpeg 版本/参数；
- 队列并发 1；`-progress pipe:1` 解析进度；`.part` 原子 rename；超时 30 分钟；
- 缩略图（V1）：`ffmpeg -ss 1 -i ... -frames:v 1 -vf scale=480:-2 -q:v 3`；缓存 `data/cache/thumbs`；并发 2；超时 10 秒；失败回退渐变；
- 元数据（P1）：ffprobe 按需探测；V1 只在 remux 前内部探测编码；
- 字幕（P1）：侧挂/内嵌文本字幕转 WebVTT；
- ffmpeg/ffprobe 缺失或损坏：按工具分别降级，不阻止启动。

## 9. 数据、配置与日志

### 9.1 目录

```text
PocketMedia/
├─ PocketMedia.exe
├─ tools/
│  ├─ ffmpeg.exe
│  ├─ ffprobe.exe
│  ├─ avcodec-*.dll 等        # 仅共享构建
│  └─ LICENSE.ffmpeg.txt
├─ README.txt
├─ THIRD-PARTY-NOTICES.txt
├─ videos/                    # 运行时创建，只读
├─ data/
│  ├─ config.json
│  ├─ config.json.bak
│  ├─ state.json              # 窗口位置/上次端口等
│  ├─ app.lock
│  ├─ tmp/
│  └─ cache/
│     ├─ meta/
│     ├─ thumbs/
│     ├─ subs/
│     └─ remux/
└─ logs/
   └─ pocketmedia-YYYYMMDD.log
```

### 9.2 配置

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

- 缓存目录 V1 固定 `data/cache`，不提供设置；本机 SSD 缓存 P1；
- 配置原子写；损坏备份为 `config.json.corrupt-<时间>`；
- 令牌不进配置；PIN/下载/托盘配置不存在。

### 9.3 日志

- `log/slog`，默认 info；
- 按天或 10MB 滚动，保留 7 份；
- 访问日志默认只记错误/启动/停止；debug 可记 IP/状态码/字节数/耗时；
- 不记录令牌/会话 ID；
- 桌面可打开日志目录、查看最近 100 行。

## 10. 安全设计

- 只读：媒体 API 只有 GET/HEAD；唯一写缓存的 POST 是 `/prepare`，只写 `data/cache/`；
- 路径：`os.Root`，索引 ID 映射，不接受客户端路径；拒绝 `..`、符号链接越界、Windows ADS；
- 鉴权：128-bit 启动令牌 + HttpOnly 会话 Cookie；无 PIN；
- 来源：私有 IPv4 allowlist；拒绝公网来源；
- 头：nosniff/no-referrer/CSP/frame-ancestors；无 CORS；
- 限流：认证失败按 IP 限速（P1）；并发流 6 路；
- ffmpeg：不经过 shell、固定参数、绝对路径、超时、隐藏窗口、`TMP/TEMP` 指到 `data/tmp`、只处理索引内文件；
- 日志脱敏；
- 无遥测、无外链资源；
- 边界：二维码/URL 是 bearer 凭证；局域网 HTTP 不防抓包；“无下载”不等于 DRM。

## 11. 性能与容量

- 库：几十到几百个，单文件约 3GB；JSON <100KB；
- 视频：Range 直读；USB 2.0 约 30–40MB/s，3GB 高码率可能只够 1 路；
- remux：同盘读+写，3GB 约 USB 3.0 几十秒–1 分钟、USB 2.0 3–4 分钟；只一次；
- 缩略图：懒生成，列表只请求可见卡片；并发 2；
- 缓存：10GB LRU；3GB remux 约 3GB，约放 3 个；
- 并发流 6；超出 503；
- 直接播放 CPU 接近 0；remux 以 I/O 为主；缩略图短时解码。

## 12. 错误处理与降级

| 场景 | 行为 |
|---|---|
| 端口被占 | 顺延 10 个；全失败显示错误 |
| 库不存在/不可读 | 提示并允许重试；服务仍启动，列表空 |
| 配置损坏 | 备份、默认值启动、UI 提示 |
| tools 缺失/损坏 | lite 模式；缩略图/remux 关闭；直接播 |
| remux 失败/超时 | 删除 `.part`，返回 unsupported，提示在电脑打开 |
| 磁盘不足 | 不启动 remux，提示清理缓存 |
| 缓存超限 | LRU 清理；不删除正在读取的文件 |
| 文件删除/改名 | 404 + 触发重扫；手机提示刷新 |
| 手机 401 | 显示“请重新扫码” |
| 关闭窗口 | 停服、取消任务、退出；手机中断 |

## 13. 构建与发布

- 前端：`npm ci && npm run build` → `web/dist`；
- Go/MyGo：`go tool mygo build -skip-installer` → `build/windows-amd64/PocketMedia.exe`；
- 图标 `assets/icon.png`（`mygo.json` 指定）；另有 `assets/icon-128.png`（桌面标题图标）、`assets/icon.ico`、`assets/icon.svg`；界面字体位于 `assets/fonts/`，由 `fonts.go` 用 `go:embed` 嵌入并调用 `ui.RegisterFont`；不做托盘，不需要 `assets/tray.png`；
- `mygo.json`：name/identifier/version/out/icon；
- `go:embed all:web/dist`；测试可注入 `fstest.MapFS`；
- 组装 zip：
  - full：exe + `tools/ffmpeg.exe` + `ffprobe.exe`（+ 共享 DLL）+ 许可证 + README；
  - lite：exe + 许可证 + README；
  - 排除 `.mygo-files`、`data/`、`logs/`、`videos/`、测试视频；
- 详细见 [build.md](build.md)。

模块划分（以下路径相对于 `server/`）：

```text
main.go, runtime.go     应用入口、生命周期与运行时
state.go                默认窗口 1200×800 与窗口状态持久化
desktop.go, view*.go    MyGo 原生桌面窗口、主题 token、概览/设置/日志页面
fonts.go                Newsreader / Libre Franklin 注册与中文回退
internal/config         配置加载/原子写
internal/logging        slog + 滚动
internal/library        扫描/索引/ID
internal/server         路由/鉴权/SPA/媒体流
internal/media          ffmpeg/ffprobe/remux/thumb
internal/netinfo        网卡/IP 选择
internal/qr             QR 生成
internal/webassets      embed 的 web/dist
web/                    React 源码
third_party/ffmpeg/     ffmpeg/ffprobe 构建
scripts/build.ps1       zip 组装
```

## 14. 实现状态与验证

当前 0.1.0 已实现第 1–13 节描述的 V1 主体能力，并已通过：

- `go vet ./...`、`go test ./...`、`cd web && npm test`、`npm run build`；
- `scripts/build.ps1` 生成 full / lite 两个发布包，脚本白名单校验通过；
- 桌面端实机截图核对概览 / 设置 / 日志三页，以及 0 视频、工具缺失、服务启动失败与“重试启动”、视频库不可用、设置校验与保存/放弃、复制链接、重新生成令牌等状态。

发布前建议在目标 Windows 10/11 设备与真机网络复核：

| # | 验证项 | 通过标准 |
|---|---|---|
| 1 | zip 打包 | full/lite 解压即用；full 识别 tools；lite 降级；zip 无 data/logs/videos/.mygo-files |
| 2 | 便携性 | 程序不写 AppData/注册表；data/logs/cache 在 exe 旁；移动盘符/中文空格路径可运行 |
| 3 | Range + ArtPlayer | iPhone/Android 播 3GB MP4；显式 type；拖动/手势/全屏/锁屏正常 |
| 4 | remux | 3GB MKV(H.264/AAC) 生成 MP4 可拖动；缓存命中；失败清理 |
| 5 | 缩略图 | 几百个列表懒加载；失败回退渐变；不阻塞视频流 |
| 6 | ArtPlayer React/CSP | StrictMode 双挂载正常；字幕 Blob 不被 CSP 拦；`FULLSCREEN_WEB_IN_BODY` 兼容 |
| 7 | 二维码/多网卡 | 选对地址；手机扫码一次成功 |
| 8 | 关窗退出 | 端口释放；手机中断；无托盘残留 |
| 9 | 中文/长路径 | 中文/空格/#/%/emoji/长路径的 JSON、URL、ffmpeg 读写正常 |
| 10 | 防火墙 | 专用/公用网络提示明确 |

## 15. V1 之外

- P1：ffprobe 列表元数据、字幕、网格、最近播放、设备列表、认证限速、缓存管理 UI、任务队列 UI、关窗提醒、本机 SSD 缓存、播放器内上/下一个、PiP/AirPlay 验收、库索引缓存；
- P2：转码/HLS、多根库、mDNS、投屏/DLNA、多用户/分享链接、HTTPS、PWA、macOS/Linux；
- 永久不做：上传/删除/重命名/移动视频、公网暴露、遥测/CDN。
