# PocketMedia 构建与媒体处理

> 本文定义 V1 的发布包、构建流程、ffmpeg/ffprobe 集成、remux、缩略图、缓存和子进程安全。功能行为见 [features.md](features.md)，总体方案见 [architecture.md](architecture.md)。

## 1. 发布包结构

### 1.1 full zip（默认）

```text
PocketMedia-<version>-win64/
├─ PocketMedia.exe
├─ tools/
│  ├─ ffmpeg.exe
│  ├─ ffprobe.exe
│  ├─ avcodec-*.dll 等          # 仅 LGPL 共享构建
│  └─ LICENSE.ffmpeg.txt
├─ README.txt
└─ THIRD-PARTY-NOTICES.txt
```

### 1.2 lite zip（可选）

去掉 `tools/`，其余相同。程序检测不到工具时自动进入 lite 模式：缩略图/remux/字幕提取关闭，直接播放照常，播不了提示在电脑打开。

### 1.3 不进 zip 的内容

`data/`、`logs/`、`videos/`、`.mygo-files`、测试视频、开发产物。首次运行由程序创建。

升级：解压覆盖；`data/`、`logs/`、`videos/` 保留。如 ffmpeg 从共享构建换版本，先删除旧 `tools/` 再解压，避免 DLL 混用。

## 2. 构建流程

### 2.1 前端

```sh
cd server/web
npm ci
npm run build          # 输出 server/web/dist，Vite 资源带内容 hash
```

### 2.2 Go + MyGo

```sh
cd server
go tool mygo build -skip-installer
# 产物：server/build/windows-amd64/PocketMedia.exe（另有 .mygo-files 清单）
```

- MyGo 设置 `windowsgui`、嵌入图标/版本、裁剪符号；
- 图标：`assets/icon.png`，在 `mygo.json` 指定；另有 `assets/icon-128.png`（桌面标题图标）、`assets/icon.ico`、`assets/icon.svg`；
- 桌面界面字体：`assets/fonts/` 内嵌静态 Latin 子集（Newsreader Medium、Libre Franklin Regular/Medium/SemiBold，SIL OFL 1.1），由 `fonts.go` 注册；中文回退系统字体；`packaging/THIRD-PARTY-NOTICES.txt` 已登记字体许可；
- 不做托盘，不需要 `assets/tray.png`；
- `go:embed all:web/dist`；测试可注入 `fstest.MapFS`；
- `resources/` 保持为空；tools 由 zip 脚本加入。

`mygo.json`：

```json
{
  "name": "PocketMedia",
  "identifier": "com.pocketmedia.app",
  "version": "0.1.0",
  "out": "build",
  "icon": "assets/icon.png"
}
```

### 2.3 组装 zip

```text
1. 复制 server/build/windows-amd64/PocketMedia.exe
2. full：复制 server/third_party/ffmpeg/windows-amd64/{ffmpeg.exe,ffprobe.exe,...DLL}
3. 复制 server/packaging/README.txt、server/packaging/THIRD-PARTY-NOTICES.txt（含 LICENSE.ffmpeg.txt）
4. 压缩为 server/build/releases/PocketMedia-<version>-win64.zip 与 -lite.zip
5. 排除 .mygo-files、data/、logs/、videos/、测试视频
```

构建脚本必须做包内容白名单校验；不能把 `data/`、测试视频、密钥打进 zip。

### 2.4 签名

- 发布前签名 `PocketMedia.exe` 和 ffmpeg/ffprobe（减少 SmartScreen/杀软误报）；
- ffmpeg 保留原始版权/许可证，不改名；
- 未签名时在 README 写明 SmartScreen/解除锁定处理。

## 3. ffmpeg/ffprobe 选型与许可证

- V1 只需要解码、探测、换容器、抽帧，不需要 H.264 编码器；
- 选 **LGPL 构建**，避免 GPL 编码器（x264 等）分发义务；
- 共享构建（DLL）更容易满足 LGPL 替换要求；静态构建也可，但需完成合规；
- 随包附 `LICENSE.ffmpeg.txt`、版权声明、源码获取方式；
- 固定版本与来源，构建脚本校验 SHA-256；不从随机镜像下载；
- 发布前按所选构建的许可证核对，必要时咨询法务。

体积：ffmpeg/ffprobe 会让 zip 增加约几十 MB 到 100+ MB，以实测为准。杀软误报需签名/可信来源缓解。

## 4. 工具检测与降级

固定路径：

```text
<base>/tools/ffmpeg.exe
<base>/tools/ffprobe.exe
```

启动时执行一次 `ffmpeg -version` / `ffprobe -version`（带超时），记录版本；失败视为不可用。

能力按工具分别降级：

| 状态 | 能力 |
|---|---|
| 两者都有 | 缩略图、remux、字幕提取、编码判断 |
| 只有 ffprobe | 编码判断；无缩略图/remux/字幕 |
| 只有 ffmpeg | 缩略图/remux/字幕；编码判断退回容器启发式 |
| 都没有 | lite：直接播放；播不了提示在电脑打开 |

- 不做自动下载；
- 桌面显示各工具状态/版本，提供“重新检测”；
- 缺失不阻止启动。

## 5. remux 规格（V1 必须）

### 5.1 目的

把 MKV/TS 等容器中的 H.264 + AAC/MP3 轨道装进 MP4，不重编码：

- 画质不变；
- CPU 低；
- 浏览器可 Range 播放/拖动；
- 加 `-movflags +faststart`，修 `moov` 在尾部的拖动慢问题。

不解决：HEVC/AV1/AC-3/DTS、AVI/RMVB/WMV/FLV、图形字幕、DRM。播不了 → `unsupported`，提示在电脑打开。

### 5.2 触发与 API

```text
GET /api/media/{id}/playback
  ├─ direct：{mode:"direct", url:"/stream", type:"mp4"|"webm"}
  ├─ remux ready：{mode:"remux", status:"ready", url:"/stream?rendition=remux", type:"mp4"}
  ├─ remux preparing：{mode:"remux", status:"preparing", progress:0.42, etaSeconds:12, type:"mp4"}
  ├─ remux idle：{mode:"remux", status:"idle", type:"mp4"}
  └─ unsupported：{mode:"unsupported", reason:"codec_unsupported"}

POST /api/media/{id}/prepare
  → 幂等：ready 返回 200；未开始入队返回 202；不可执行 409
```

前端播放页拿到 `remux` 后调用 `prepare`，轮询 `playback`（1s），完成后把 `url/type` 交给 ArtPlayer。

### 5.3 命令

```sh
ffmpeg -hide_banner -nostdin -loglevel error -y \
  -protocol_whitelist file \
  -i "<absolute input>" \
  -map 0:v:0 -map 0:a:0? \
  -c copy -movflags +faststart \
  -progress pipe:1 -nostats \
  -f mp4 "<cache>/<key>.part"
```

- 只处理索引内本地文件；不经过 shell；
- 输入绝对路径；拒绝以 `-` 开头的路径或使用 `file:` 前缀；
- 输出先 `.part`，成功后原子 rename 为 `.mp4`；
- 失败/取消删除 `.part`；
- 记录 ffmpeg stderr 末尾若干行到日志。

### 5.4 是否 remux

- 优先用 ffprobe 判断：视频 H.264、音频 AAC/MP3 → remux；
- 无 ffprobe 时按容器启发式：MKV/TS 尝试 remux；
- remux 后播放失败 → `unsupported`，不再重试。

### 5.5 缓存键

```text
key = sha256(mediaID + fileSize + fileMTime + ffmpegVersion + remuxArgs)
cachePath = data/cache/remux/<key>.mp4
metaPath  = data/cache/remux/<key>.json
```

源文件大小/mtime、ffmpeg 版本或参数变化 → 新 key；旧 key 由 LRU 清理。

### 5.6 队列与进度

- 全局并发 **1**；
- 多手机请求同一视频复用同一 job；
- 每个任务超时 30 分钟；输出大小上限约为源文件 1.1 倍；
- `-progress pipe:1` 解析 `out_time_ms`/`progress=end`，计算百分比/ETA；
- 任务状态存内存 + `<key>.json`（status/size/createdAt/lastUsedAt）；
- 服务重启后重建 job 状态：缓存存在则 ready，否则 idle。

### 5.7 磁盘与失败

- remux 前检查剩余空间；小于源文件 1.2 倍时不启动，提示清理缓存；
- 单个产物超过缓存上限时也不启动；
- 失败/超时/取消：删除 `.part`，返回 `unsupported`/failed；
- 正在被流式读取的缓存文件不删除。

## 6. 缩略图规格（V1 必须）

- 端点：`GET /api/media/{id}/thumb?v=<mtime>-<size>`（auth）；
- 生成：

```sh
ffmpeg -hide_banner -nostdin -loglevel error -y \
  -ss 1 -i "<absolute input>" \
  -frames:v 1 -vf scale=480:-2 -q:v 3 \
  "<cache>/<id>-<mtime>-<size>.jpg"
```

- 1 秒失败回退 0 秒；
- 缓存：`data/cache/thumbs/...jpg`；命中直接返回；
- 响应：`image/jpeg`，`Cache-Control: private, max-age=31536000, immutable`（URL `v` 破缓存）；
- 并发 2；单张超时 10 秒；
- 失败/超时返回占位或 404，前端渐变封面；
- 列表只对可见卡片请求（`loading="lazy"` + IntersectionObserver）；
- 可同时作为 ArtPlayer `poster`；
- 不写 `videos/`，不改源文件。

## 7. 元数据与字幕（P1，不在 V1）

### 7.1 元数据

- ffprobe 按需探测，不在扫描时全量跑；
- 结果缓存 `data/cache/meta/<key>.json`；
- 列表展示时长/分辨率/编码；
- 缓存 key：size + mtime + ffprobe 版本。

### 7.2 字幕

- 侧挂 `.srt`/`.vtt` → WebVTT；
- 内嵌文本字幕（subrip/ass/webvtt/mov_text）用 ffmpeg 提取为 WebVTT；
- 图形字幕（PGS/VobSub）不转换；
- 前端用 ArtPlayer `subtitle` + `art.subtitle.switch()` 多轨切换；
- 端点 `/api/media/{id}/subtitles*` 属 P1。

## 8. 子进程安全

引入 ffmpeg 等于引入一个解析不可信媒体文件的本地进程：

- 只用 `exec.CommandContext`，不经过 shell；
- 参数固定，不把用户输入拼进参数；
- 输入来自服务端索引的绝对路径；拒绝 `-` 开头路径或加 `file:`；
- `-nostdin -hide_banner -loglevel error`；
- 只允许本地文件协议（`-protocol_whitelist file`，按版本支持）；
- 超时和输出大小上限；失败/超时终止进程；
- Windows 设置 `HideWindow`/`CREATE_NO_WINDOW`；
- 子进程环境 `TMP`/`TEMP` 指到 `data/tmp`；
- ffmpeg 只读源文件，输出只写 `data/cache/`；
- 不处理用户提供的任意 URL；
- 保持 ffmpeg 更新，解析漏洞是主要风险。

## 9. 缓存规格

### 9.1 位置

V1 固定：

```text
<exe 目录>/data/cache/
├─ meta/      # P1 ffprobe
├─ thumbs/    # 缩略图
├─ subs/      # P1 字幕
└─ remux/     # remux MP4
```

默认在移动硬盘上，和配置/日志/视频一起；不写 C 盘、不写 `videos/`。本机 SSD 缓存（`media.cacheDir`）是 P1，不进 V1。

### 9.2 上限与清理

- 默认上限 **10GB**（`media.cacheMaxGB`，可调 5–50GB）；
- 3GB 视频 remux 后约 3GB，10GB 约放 3 个；
- 启动时和每次新任务前按 LRU 清理；
- 不删除正在读取的缓存；
- 磁盘不足：不启动 remux，提示清理缓存/在电脑打开；
- 手动清理 UI 属 P1；V1 依赖自动 LRU。

### 9.3 残留清理

- 启动时删除 `*.part`；
- 删除无对应源文件的过期缓存（按 key 元数据）；
- 清理失败只记日志，不阻止启动。

## 10. 构建/发布验证清单

- [ ] full zip 解压到空目录（含中文/空格路径）能启动，tools 被识别；
- [ ] lite zip 不含 tools，能启动，缩略图/remux 自动禁用；
- [ ] zip 无 data/logs/videos/.mygo-files/测试视频；
- [ ] 解压覆盖旧版本，data/logs/videos 保留；
- [ ] 另一台电脑/盘符运行，相对路径有效；
- [ ] 3GB MKV remux 可播放/拖动，缓存命中；
- [ ] 缩略图懒加载、缓存、清理后重建；ArtPlayer poster 正常；
- [ ] 中文/空格/#/%/emoji/长路径 ffmpeg 读写正常；
- [ ] 关闭窗口停服退出，端口释放，无托盘残留；
- [ ] ffmpeg/ffprobe 版本检查、许可证文件齐全；
- [ ] 网络下载 zip 的“来自其他计算机”标记/解除锁定行为；
- [ ] 杀软/SmartScreen 记录（签名前后）。

## 11. V1 之外

- P1：ffprobe 列表元数据、字幕、缓存管理 UI/任务队列 UI、本机 SSD 缓存（`media.cacheDir`）、库索引缓存；
- P2：实时转码/HLS、多根库、mDNS、投屏、多用户、HTTPS、PWA、macOS/Linux；
- 永久不做：上传/删除/重命名/移动视频、公网暴露、遥测/CDN。
