# PocketMedia 文档

PocketMedia 是一个面向 Windows 10/11 x64 的便携式局域网媒体服务器：解压即用，手机扫码访问只读视频库。当前版本 **0.1.0** 已实现桌面客户端（MyGo 原生 UI）、手机端（React 19 + ArtPlayer 5.4.0）、HTTP 服务与媒体处理、full/lite 发布包。

> 项目首页、截图、快速开始与开发说明见根目录 [README.md](../README.md)。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [architecture.md](architecture.md) | 总体架构、技术栈、进程模型、HTTP/鉴权、播放链路、扫描、数据布局、安全、性能与当前实现状态 |
| [features.md](features.md) | V1 功能规格与验收依据：桌面三页界面、手机端浏览/播放、API、配置、验收清单与 P1/P2 边界 |
| [build.md](build.md) | 发布包结构、构建流程、ffmpeg/ffprobe 集成、remux、缩略图、缓存与子进程安全 |

其他项目文档：

- [CONTRIBUTING.md](../CONTRIBUTING.md)：贡献流程与本地开发约定
- [SECURITY.md](../SECURITY.md)：安全模型、报告漏洞方式与加固建议
- [server/README.md](../server/README.md)：服务端开发说明
- [server/packaging/THIRD-PARTY-NOTICES.txt](../server/packaging/THIRD-PARTY-NOTICES.txt)：发布包内第三方组件与许可证

## 按角色阅读

- **第一次使用**：从 [README.md](../README.md) 的“快速开始”开始，按 full/lite 包说明下载解压并扫码。
- **产品/验收**：阅读 [features.md](features.md)，按第 11 节验收清单核对桌面端、手机端与安全边界。
- **开发/架构**：阅读 [architecture.md](architecture.md)，再按 [build.md](build.md) 搭建环境、运行测试和构建发布包。
- **贡献代码**：先看 [CONTRIBUTING.md](../CONTRIBUTING.md)，注意本项目只面向私有局域网、只读库，不做下载/PIN/公网暴露/遥测。

## 核心决策

| 决策 | 结论 |
| --- | --- |
| 平台 | **Windows 10/11 x64**；当前不提供 macOS/Linux |
| 发布形态 | **full zip**（exe + `tools/ffmpeg.exe`、`ffprobe.exe` + 许可证）与 **lite zip**（无 tools，自动降级） |
| 桌面 | MyGo 原生 UI，**不做 WebView、不做托盘**；默认窗口 1200×800，保留系统标题栏；关闭窗口即停服退出 |
| 桌面界面 | “放映票根”视觉：冷灰墙面 + 白色票根，概览/设置/日志三页；当前固定浅色主题（保留 `ui.theme` 配置项与 `mygo.Theme.SetSource`） |
| 字体 | 嵌入 Newsreader / Libre Franklin 静态 Latin 子集（SIL OFL 1.1）；中文回退系统 `SimSun` / `Microsoft YaHei` |
| HTTP | Go 标准库 `net/http` + `http.ServeContent` |
| 手机端 | React 19 + TypeScript + Vite，构建产物 `go:embed` 进 exe；ArtPlayer 5.4.0（MIT） |
| 视频格式 | MP4/MOV/WebM 直接播；MKV/TS（H.264/AAC 等）remux 成 MP4 后播；其他提示“请在电脑上打开” |
| 元数据/字幕 | P1，不在 V1 范围；remux 前的 ffprobe 探测属于 V1 内部逻辑 |
| 访问校验 | 二维码令牌 + HttpOnly 会话 Cookie；**不做 PIN**、不做账号 |
| 来源限制 | 默认只接受私有 IPv4 来源 |
| 观看进度 | **只存手机 `localStorage`**；服务器不存 |
| 下载 | **不提供**下载按钮/API |
| 视频库 | 单个 `videos/` 根目录，多级子目录；只读 |
| 缓存 | 固定 `<exe>/data/cache/`（移动硬盘上），默认上限 **10 GB**，LRU 自动清理 |
| 转码/HLS | P2，不在 V1 范围 |

## 架构总览

```text
┌──────────────── PocketMedia.exe（Windows x64，便携 zip） ────────────────┐
│                                                                        │
│  MyGo 原生 UI（主窗口）                 Go net/http（局域网服务）       │
│  ├─ 概览：票根/二维码/服务/库/工具/缓存  ├─ 令牌/会话鉴权                │
│  ├─ 设置 / 日志                         ├─ 内嵌 React SPA               │
│  └─ 关闭窗口 → 停服退出                 ├─ /api/library、/api/playback  │
│                                         ├─ /api/stream（Range）         │
│                                         └─ ffmpeg/ffprobe 子进程        │
│                                                                        │
│  tools/ffmpeg.exe、tools/ffprobe.exe（full 包）                         │
└────────────────────────────────────────────────────────────────────────┘
                │ Wi-Fi / 局域网 HTTP              │ 只读
        ┌───────┴────────┐              ┌────────┴────────┐
        │ 手机浏览器       │              │ PocketMedia/     │
        │ React + ArtPlayer│              │ videos/          │
        └─────────────────┘              │ data/ logs/      │
                                         └──────────────────┘
```

## 文档维护

- 新增/修改功能时，同时更新 [features.md](features.md) 与 [architecture.md](architecture.md) 的对应章节；
- 打包脚本、ffmpeg 版本或缓存/remux 行为变化时，更新 [build.md](build.md)；
- 文档统一使用相对链接，截图放在 `docs/images/`，文件名使用小写英文与连字符。
