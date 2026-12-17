<p align="center">
  <img src="server/assets/icon-128.png" width="96" height="96" alt="PocketMedia 图标">
</p>

<h1 align="center">PocketMedia</h1>

<p align="center">移动硬盘里的私人视频站 · Windows 10/11 x64 便携式局域网媒体服务器</p>

<p align="center">
  <img alt="Platform" src="https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-0078D6?logo=windows&logoColor=white">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=111111">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-green">
</p>

![PocketMedia 桌面客户端 · 概览](docs/images/desktop-overview.png)

PocketMedia 是一个**解压即用、默认只读、局域网访问**的便携式视频服务器：在 Windows 电脑上双击运行，手机扫描窗口里的二维码，就能浏览并播放移动硬盘 `videos/` 目录中的视频。它不安装服务、不写注册表、不依赖 AppData，所有配置、日志、缓存都留在程序目录里，删除目录即完成卸载。

## 功能亮点

- **便携单目录**：一个 zip 解压到移动硬盘任意位置即可运行；`videos/` 只读视频库，`data/`、`logs/` 随程序目录走。
- **扫码即看**：桌面端显示二维码和带令牌访问链接，同一 Wi-Fi 下手机相机扫码进入；HttpOnly 会话 Cookie，支持重新生成令牌。
- **只读私有局域网**：默认只接受私有 IPv4 来源；无 PIN、无账号、无上传/删除/重命名、无下载接口，服务关闭窗口即停止并释放端口。
- **原生桌面客户端**：MyGo v0.10.0 原生 UI，概览 / 设置 / 日志三页；票根布局、协议/端口/工具状态、网卡选择、缓存占用、设置与实时日志一应俱全，不使用 WebView。
- **手机端播放**：React 19 + Vite + ArtPlayer 5.4.0，支持分文件夹浏览、搜索、排序、缩略图、续播（`localStorage`）、±15 秒、手势 seek、全屏/锁屏/倍速。
- **自动准备 MKV / TS**：当 ffmpeg/ffprobe 可用且编码兼容（H.264 + AAC/MP3）时，无重编码 remux 为 MP4 缓存后直接拖动播放；其余格式明确提示在电脑打开。
- **缩略图与 LRU 缓存**：ffmpeg 抽帧缩略图懒生成；缓存默认 10 GB，按 LRU 自动清理，正在播放的缓存不会被删除。
- **内置字体**：桌面端嵌入 Newsreader 与 Libre Franklin（SIL OFL 1.1）并回退系统中文衬线/无衬线字体。

## 界面截图

| 桌面客户端 · 设置 | 桌面客户端 · 日志 |
| --- | --- |
| ![桌面设置](docs/images/desktop-settings.png) | ![桌面日志](docs/images/desktop-logs.png) |

| 手机端 · 视频库 | 手机端 · 播放页 |
| --- | --- |
| <img src="docs/images/mobile-library.png" width="300" alt="手机端视频库"> | <img src="docs/images/mobile-player.png" width="300" alt="手机端播放页"> |

## 快速开始

1. 从 Releases 下载最新发布包：full 包（文件名以 `-win64.zip` 结尾，含 ffmpeg/ffprobe）或 lite 包（文件名以 `-win64-lite.zip` 结尾，无 tools）。
2. 解压整个文件夹到移动硬盘或任意目录；建议先右键 zip → 属性 → 勾选“解除锁定”再解压。
3. 双击 `PocketMedia.exe`。首次运行会在程序目录创建 `videos/`、`data/`、`logs/`。
4. 把视频放进 `videos/`（支持多级子文件夹），回到程序点击“重新扫描”。
5. 手机与电脑连接同一 Wi-Fi，用手机相机扫描窗口二维码；若 Windows 防火墙询问，请允许“专用网络”。

## full 包与 lite 包

| 包 | 内容 | 能力 |
| --- | --- | --- |
| **full** | `PocketMedia.exe` + `tools/ffmpeg.exe`、`ffprobe.exe`、LGPL 共享 DLL 与许可证 | 直接播放 + MKV/TS remux + 缩略图 + 探测 |
| **lite** | 仅 `PocketMedia.exe`（无 `tools/`） | 自动降级：仅直接播放；MKV/TS、缩略图不可用；浏览器播不了的格式提示在电脑打开 |

发布包只包含 exe、`tools/`、`README.txt` 和 `THIRD-PARTY-NOTICES.txt`，不包含 `data/`、`logs/`、`videos/` 或 `.mygo-files`。

## 支持格式

| 场景 | 格式 | 行为 |
| --- | --- | --- |
| 直接播放 | MP4 / M4V / MOV / WebM | 原文件 Range 流直接播放（编码需被手机浏览器支持） |
| 自动准备 | MKV / TS / M2TS | 视频 H.264、音频 AAC/MP3 时 `ffmpeg -c copy` 封装为 MP4 缓存，画质不变；首次需等待准备 |
| 不支持 | HEVC/AV1/AC-3/DTS、AVI/RMVB/WMV/FLV 等 | 提示“请在电脑上打开”，不下载、不转码 |
| 扩展名白名单 | `mp4 m4v mov webm mkv avi wmv flv ts m2ts` | 其他文件不会进入媒体库 |

## 数据与卸载

运行期只写程序目录：

```text
PocketMedia/
├─ PocketMedia.exe
├─ tools/                 # full 包才有
├─ videos/                # 视频库（只读；可配置）
├─ data/
│  ├─ config.json         # 配置（原子写；损坏自动备份恢复）
│  ├─ state.json          # 窗口位置与所选网卡
│  ├─ app.lock            # 同目录单实例锁
│  ├─ tmp/                # 子进程临时目录
│  └─ cache/              # 缩略图 / remux 缓存（默认上限 10 GB，LRU）
└─ logs/                  # 按天/大小滚动的日志
```

- 升级：解压覆盖，保留 `data/`、`logs/`、`videos/`；如 ffmpeg 共享构建换版本，先删除旧 `tools/`。
- 卸载：关闭程序后删除整个目录。
- 所有数据与媒体默认只在本机/局域网内流转；无遥测、无外部 CDN 资源。

## 开发

环境要求：Go 1.27.4、Node.js 22+ / npm 10+、MyGo v0.10.0（Go 模块依赖，`go tool mygo`）。

```powershell
# 运行（开发）
cd server
cd web
npm ci
npm run build
cd ..
go run .

# 测试
go vet ./...
go test ./...
cd web
npm test
cd ..

# 构建 full / lite 发布包
powershell -ExecutionPolicy Bypass -File scripts/fetch-ffmpeg.ps1
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

开发构建可用 `POCKETMEDIA_HOME` 隔离便携目录、用 `POCKETMEDIA_TOKEN` 固定令牌（仅开发构建读取；`mygo build` 的生产 exe 始终随机令牌）。更多见 [server/README.md](server/README.md) 与 [docs/build.md](docs/build.md)。

## 项目结构

```text
PocketMedia/
├─ README.md
├─ LICENSE
├─ CONTRIBUTING.md
├─ SECURITY.md
├─ .gitignore
├─ .github/              # Issue / PR 模板
├─ docs/
│  ├─ README.md           # 文档导航
│  ├─ architecture.md     # 技术方案与架构
│  ├─ features.md         # 功能规格与验收
│  ├─ build.md            # 构建、打包与媒体处理
│  └─ images/             # README 与文档截图
└─ server/
   ├─ main.go, desktop.go, fonts.go, state.go, runtime.go, view*.go
   ├─ assets/             # 应用图标与嵌入字体（OFL 许可）
   ├─ internal/           # config/logging/library/server/media/netinfo/qr/webassets
   ├─ web/                # React 19 + TypeScript + ArtPlayer 手机端
   ├─ third_party/ffmpeg/ # ffmpeg/ffprobe 二进制、许可证与版本记录
   ├─ packaging/          # 发布包内 README.txt / THIRD-PARTY-NOTICES.txt
   └─ scripts/            # 构建、ffmpeg 获取、窗口截图/点击辅助脚本
```

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | 架构、技术栈、进程模型、HTTP/鉴权、播放链路、扫描、数据布局、安全、性能 |
| [docs/features.md](docs/features.md) | 功能规格、桌面/手机界面、API、配置、验收标准与 P1/P2 边界 |
| [docs/build.md](docs/build.md) | 发布包结构、构建流程、ffmpeg/ffprobe 选型、remux、缩略图、缓存与子进程安全 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 贡献流程、开发约定与测试要求 |
| [SECURITY.md](SECURITY.md) | 威胁模型、安全边界与漏洞报告方式 |

## 安全边界

- 二维码/访问链接是 bearer 凭证；查询参数中的令牌只在首次扫码时用于换取 HttpOnly 会话 Cookie。
- 只接受私有 IPv4 来源（`10/8`、`172.16/12`、`192.168/16`、`127/8`、`169.254/16`），不面向公网暴露；局域网内使用 HTTP，不防同网段抓包。
- 视频库只读，媒体 API 只提供 GET/HEAD；唯一写缓存的接口是幂等的 `POST /prepare`，输出仅写 `data/cache/`。
- ffmpeg/ffprobe 使用固定参数、绝对路径、本地文件协议白名单与超时控制，不经过 shell。
- 不提供 PIN、账号、下载按钮、上传/删除/重命名/移动、遥测或广告；详见 [SECURITY.md](SECURITY.md)。

## 许可证与致谢

PocketMedia 自身代码以 [MIT License](LICENSE) 发布。发布包内包含的 ffmpeg/ffprobe（LGPL-3.0-or-later）、MyGo、React、ArtPlayer、rsc.io/qr、Newsreader 与 Libre Franklin 字体（SIL OFL 1.1）等第三方组件及许可证文本见 [server/packaging/THIRD-PARTY-NOTICES.txt](server/packaging/THIRD-PARTY-NOTICES.txt)。
