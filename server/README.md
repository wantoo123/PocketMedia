# PocketMedia 服务端开发说明

Windows 10/11 x64 便携式局域网媒体服务器。项目介绍、截图和快速开始见根目录 [README.md](../README.md)；架构、功能规格与构建细节见 [`../docs`](../docs/README.md)。

## 开发环境

- Go 1.27.4
- Node.js 22+ / npm 10+
- MyGo v0.10.0（Go 模块依赖，`go tool mygo`）
- full 包需要 `third_party/ffmpeg/windows-amd64`（`scripts/fetch-ffmpeg.ps1` 可下载固定版本的 LGPL 共享构建）

## 运行

```powershell
cd web
npm install
npm run build
cd ..
go run .
```

开发时可用环境变量隔离便携目录（仅开发构建生效）：

```powershell
$env:POCKETMEDIA_HOME = "C:\path\to\devhome"   # 代替 exe 目录
$env:POCKETMEDIA_TOKEN = "devtoken1234567890"  # 固定令牌，方便浏览器自动化
go run .
```

`POCKETMEDIA_TOKEN` 只在 `mygo.IsDev()` 为真时读取；`mygo build` 的生产 exe 始终使用随机令牌。

## 测试

```powershell
go test ./...
go vet ./...
cd web
npm test          # vitest：格式化、筛选/排序、续播进度
npm run build     # tsc + vite
```

## 构建发布包

```powershell
powershell -ExecutionPolicy Bypass -File scripts/fetch-ffmpeg.ps1
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

产物：

- `build/windows-amd64/PocketMedia.exe`
- `build/releases/PocketMedia-<version>-win64.zip`（full，带 tools/）
- `build/releases/PocketMedia-<version>-win64-lite.zip`（无 tools/）
- `build/releases/SHA256SUMS.txt`

脚本会做包内容白名单校验：zip 中只有 exe、`tools/`、README 与第三方声明，不含 `data/`、`logs/`、`videos/`、`.mygo-files` 或测试视频。详细流程与媒体处理规格见 [docs/build.md](../docs/build.md)。

## 源码结构

```text
main.go, runtime.go, state.go       应用生命周期、运行时、窗口状态（默认 1200×800）
desktop.go, view.go                 桌面外壳、主题 token、自绘控件与概览页
view_settings.go, view_logs.go      设置页、日志三列解析视图
fonts.go + assets/fonts/            Newsreader / Libre Franklin 嵌入字体与回退
assets/                             应用图标（png/ico/svg/fonts）
internal/config                     配置加载/原子写/损坏恢复
internal/logging                    slog + 按天/大小滚动 + 最近日志环形缓冲
internal/library                    视频库扫描、自然排序、稳定 ID、os.Root 路径隔离
internal/server                     令牌/会话、库 API、Range 流、SPA、安全头
internal/media                      ffmpeg/ffprobe 检测、remux 队列、缩略图、LRU 缓存
internal/netinfo                    私有 IPv4/网卡枚举与分类
internal/qr                         二维码渲染
internal/webassets                  Go 内嵌前端资源的静态服务
web/                                React 19 + ArtPlayer 5.4.0 手机端
third_party/ffmpeg                  ffmpeg/ffprobe 二进制、许可证与版本记录
packaging/                          zip 内的 README.txt / THIRD-PARTY-NOTICES.txt
scripts/                            构建、ffmpeg 获取、窗口截图/点击辅助脚本
```

## 说明

- 桌面端采用 MyGo 原生 UI（非 WebView），概览 / 设置 / 日志三页，默认窗口 1200×800，保留系统标题栏；关闭窗口即停止 HTTP 服务、取消 remux/缩略图任务并退出。
- 桌面客户端当前固定浅色“放映票根”视觉；`data/config.json` 中的 `ui.theme` 保留并继续调用 `mygo.Theme.SetSource`，深色界面变体不在当前范围。
- 运行期只写程序目录下的 `data/`、`logs/`；不写注册表或 AppData。
- 未使用 `WindowOptions.StateKey`；窗口位置与所选网卡保存在 `data/state.json`。
- `tools/` 由发布脚本加入，不在源码仓库中自动生成。
- 发布包内第三方组件与字体许可见 [packaging/THIRD-PARTY-NOTICES.txt](packaging/THIRD-PARTY-NOTICES.txt)；项目自身许可见 [LICENSE](../LICENSE)。
