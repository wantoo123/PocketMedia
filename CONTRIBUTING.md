# 贡献指南

感谢你愿意改进 PocketMedia！这是一个小型的 Windows 便携式局域网媒体服务器，欢迎问题反馈、文档修正和 PR。

## 开始之前

- 先阅读 [README.md](README.md) 与 [docs/README.md](docs/README.md)，了解产品边界（只读、无下载、无 PIN、无托盘、只面向 Windows 10/11 x64）。
- 环境：Go 1.27.4、Node.js 22+ / npm 10+、Windows 10/11 x64。
- 不要提交 `server/build/`、`server/data/`、`server/logs/`、`server/videos/`、`server/web/node_modules/` 或个人测试视频；
- 手机端 `server/web/` 的构建产物 `server/web/dist/` 由 `npm run build` 生成，提交源码即可，发布时由构建脚本重新生成。
- 发布包里的 ffmpeg/ffprobe 必须是仓库 `server/third_party/ffmpeg/` 记录的固定版本与许可证，不要从随机来源替换。

## 本地开发

```powershell
cd server/web
npm ci
npm run build
cd ..

cd server
go run .
```

开发时可隔离数据目录：

```powershell
$env:POCKETMEDIA_HOME = "C:\path\to\devhome"
$env:POCKETMEDIA_TOKEN = "devtoken1234567890"
go run .
```

`POCKETMEDIA_TOKEN` 只在开发构建（`mygo.IsDev()`）生效；`mygo build` 生成的发布 exe 始终使用随机令牌。

## 修改约定

- 保持 Go 代码 `gofmt` 格式化；提交前运行 `go vet ./...`。
- 桌面界面在 `server/desktop.go`、`server/view.go`、`server/view_settings.go`、`server/view_logs.go`；设计 token 与组件集中在 `desktop.go`，字体注册在 `fonts.go`。
- 桌面客户端当前固定浅色主题（“放映票根”视觉），但保留 `data/config.json` 的 `ui.theme` 配置项与手机端主题；不要擅自破坏现有配置 schema。
- 新增或修改功能时同步更新 `docs/` 对应章节；涉及发布包内容/白名单的改动同步更新 `server/scripts/build.ps1` 与 `docs/build.md`。
- 界面或行为改动附上验证方式（截图、测试或复现步骤）；不要提交密钥、个人路径或未脱敏日志。

## 提交前检查

```powershell
cd server
go vet ./...
go test ./...

cd web
npm test
npm run build
```

如需生成发布包：

```powershell
cd server
powershell -ExecutionPolicy Bypass -File scripts/fetch-ffmpeg.ps1
powershell -ExecutionPolicy Bypass -File scripts/build.ps1
```

## 提交 PR

- 说明动机、实现摘要、测试结果与界面变化截图（如适用）。
- 一次 PR 聚焦一个主题；避免混入无关格式化或依赖升级。
- 涉及安全相关改动请同时查看 [SECURITY.md](SECURITY.md)。
