# NovaForge 星芒锻图

基于 **Wails v2 + Go + Vue 3 + SQLite** 的桌面端图片批量生成工具，调用商汤 SenseNova 生图 API（`sensenova-u1.6-lite`）。

## 功能

- **批量生成**：Prompt 每行一条，一次粘贴整批，自动创建任务记录
- **全部请求参数从列表选择**：尺寸（6 个预设分辨率）、返回格式（b64_json / url）、图片格式（png / jpeg / webp）、并发数（1 / 2 / 3 / 5），水印 / 自修正 / Prompt 润色为开关
- **并发限流**：Go 侧信号量控制并发，防 429 频控
- **实时进度**：`image:update` / `task:update` 事件驱动卡片状态流转（排队 → 生成中 → 成功 / 失败）
- **失败重试**：单张失败可一键重试，参数沿用任务创建时的快照
- **历史记录**：任务列表 + 图片详情页，支持删除任务（含本地文件）
- **中断恢复**：启动时自动把上次中断的"生成中"记录标记为失败，无僵尸卡片
- **本地图片直出**：AssetServer 把 `/downloads/` 映射到本地目录，`<img>` 直接渲染，无 base64 传输开销

## 数据存放

数据库 `novaforge.db` 与图片目录 `downloads/` 固定在可执行文件同级目录。

## 开发

```bash
wails dev      # 热更新开发模式
wails build    # 构建当前平台产物到 build/bin/
go test ./...  # 单元测试（store 层）
```

前置要求见 [Wails 文档](https://wails.io/docs/gettingstarted/installation)：Go 1.18+、Node 16+，以及各平台 WebView 依赖。

## 跨平台构建

各平台包**必须在对应系统上编译**（Wails 绑定系统原生 WebView，走 cgo，不支持从 Windows 交叉编译 macOS）：

```bash
wails build                                   # Windows / 当前平台
wails build -platform darwin/universal        # macOS（Intel + Apple Silicon 通用包，需在 Mac 上）
```

本仓库配有 GitHub Actions（`.github/workflows/build.yml`）：推送到 `main` 或打 `v*` 标签时，自动在 macOS / Windows 云端构建，产物（`.app` zip / `.exe` zip）在 Actions 页面 Artifacts 下载。

> macOS 未签名包首次打开：右键 →「打开」绕过 Gatekeeper。

## API Key

运行时在界面填入商汤 SenseNova API Key，仅存本机 localStorage，不随仓库或数据文件传播。
