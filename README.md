<p align="center"><img src="./data/images/banner.svg" alt="vk-gpt-image2-skills：面向 AI Agent 的 GPT Image 图片生成与编辑 Skill" width="800" /></p>

<h3 align="center">面向任意 AI Agent 的 GPT Image 图片生成与编辑 Skill</h3>

<p align="center">
  <a href="https://github.com/qq370725567/vk-gpt-image2-skills"><img src="https://img.shields.io/github/stars/qq370725567/vk-gpt-image2-skills?style=flat-square&color=0969da" alt="Stars"></a>
  <a href="https://github.com/qq370725567/vk-gpt-image2-skills/forks"><img src="https://img.shields.io/github/forks/qq370725567/vk-gpt-image2-skills?style=flat-square&color=2da44e" alt="Forks"></a>
  <a href="./skills/vk-gpt-image2/SKILL.md"><img src="https://img.shields.io/badge/Model-gpt--image-0e7490?style=flat-square" alt="Model: gpt-image"></a>
  <a href="./skills/vk-gpt-image2/bin"><img src="https://img.shields.io/badge/Platforms-Windows%20%7C%20macOS-7c3aed?style=flat-square" alt="Platforms: Windows and macOS"></a>
  <a href="./skills/vk-gpt-image2/cmd/vk-gpt-image2"><img src="https://img.shields.io/badge/Runtime-Standalone%20Go%20CLI-f59e0b?style=flat-square" alt="Runtime: standalone Go CLI"></a>
</p>

<p align="center">
  <strong>简体中文</strong> | <a href="./README.en.md">English</a>
</p>

> 持续更新图片生成、参考图编辑与局部重绘工作流。欢迎 Star。

内置独立 Go CLI 和 Windows、macOS 四个平台二进制。它不绑定特定 Agent 产品：任何能够读取 `SKILL.md` 并调用本地命令的 Agent 都可以使用，也可以绕过 Agent 直接运行 CLI。

## 功能

- 文本生成图片
- 单张或多张参考图生成图片
- 从系统剪贴板读取图片
- 使用已有蒙版、自动蒙版或浏览器手绘蒙版进行局部编辑
- 自动预处理大图，规范化蒙版并生成编辑区域预览
- 支持 `b64_json` 和 URL 响应，只将图片产物保存到输出目录
- 支持配置图片根目录，并按本地日期自动使用年/月/日子目录
- 生成报告内展示本地绝对路径，报告下方提供图片预览链接及预览无效时复制路径打开的提示，不附加或行内嵌入图片
- 最终回复包含固定字段的纯文本生成报告，展示模式、尺寸、耗时和文件信息
- CLI 可一次返回经过文件核验的 JSON 报告，Agent 无需独立预检或生成后元数据命令
- 在 Codex 中首次等待 60 秒、之后每 20 秒等待一次，兼顾响应速度和长任务滚动稳定性
- 支持多图输出、输出后裁剪缩放和可恢复错误重试
- 验证 `API_HOST`、`API_KEY` 和默认图片模型的可用性
- 内置运行时环境，无需额外安装 Python、Node.js、Go 或第三方运行时

## 平台支持

仓库随附以下独立二进制：

| 系统 | 架构 | 文件 |
| --- | --- | --- |
| Windows | x64 | `vk-gpt-image2-windows-amd64.exe` |
| Windows | ARM64 | `vk-gpt-image2-windows-arm64.exe` |
| macOS | Intel | `vk-gpt-image2-macos-amd64` |
| macOS | Apple Silicon | `vk-gpt-image2-macos-arm64` |

二进制位于 [`skills/vk-gpt-image2/bin`](skills/vk-gpt-image2/bin)。macOS 检出后如果没有保留可执行权限，首次运行前执行：

```bash
chmod +x skills/vk-gpt-image2/bin/vk-gpt-image2-macos-*
```

## 安装到 Agent


### 通过 AI 自动安装（推荐）

发送以下提示，AI 会自动安装此技能

```
帮我安装 vk-gpt-image2 这个 skills，git仓库地址：https://github.com/qq370725567/vk-gpt-image2-skills.git
并配置我的图片服务，API_HOST 是 （这里改成你的 API 地址），API_KEY （这里改成你的 API Key）
安装成功后，必须提醒用户重新启动对应的 AI Agent
```

替换成你的配置后完整安装提示词如下

```
帮我安装 vk-gpt-image2 这个 skills，git仓库地址：https://github.com/qq370725567/vk-gpt-image2-skills.git
并配置我的图片服务，API_HOST 是 https://api.domain.com，API_KEY sk-xxxxxxxxxxxxxxxxxxxxx
安装成功后，必须提醒用户重新启动对应的 AI Agent
```

### 手动安装

克隆仓库：

```bash
git clone https://github.com/qq370725567/vk-gpt-image2-skills.git
cd vk-gpt-image2-skills
```

将完整的 [`skills/vk-gpt-image2`](skills/vk-gpt-image2) 目录复制到所用 Agent 的 skills 目录，并让 Agent 加载其中的 `SKILL.md`。不同 Agent 的 skill 发现路径和调用语法可能不同，请以对应产品的说明为准；运行时需要允许 Agent 调用当前平台的随附二进制。

#### Codex 安装示例

Codex 的默认安装目录为：

- Windows：`%USERPROFILE%/.codex/skills/vk-gpt-image2`
- macOS：`$HOME/.codex/skills/vk-gpt-image2`
- 设置了 `CODEX_HOME` 时：`$CODEX_HOME/skills/vk-gpt-image2`

Windows PowerShell 示例：

```powershell
$codexRoot = if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $env:USERPROFILE ".codex" }
$target = Join-Path $codexRoot "skills\vk-gpt-image2"
New-Item -ItemType Directory -Force (Split-Path $target) | Out-Null
Copy-Item -Recurse -Force ".\skills\vk-gpt-image2" $target
```

macOS 示例：

```bash
CODEX_ROOT="${CODEX_HOME:-$HOME/.codex}"
mkdir -p "$CODEX_ROOT/skills"
cp -R ./skills/vk-gpt-image2 "$CODEX_ROOT/skills/"
```

安装完成后重新打开 Codex 会话，使 skill 被重新发现。其他 Agent 使用相同的 `vk-gpt-image2` 目录内容，只需改为其对应的 skills 路径。

## 首次配置

图片请求只从用户目录中的固定配置文件读取 API 设置：

| 系统 | 配置文件 |
| --- | --- |
| Windows | `%USERPROFILE%/.vk-gpt-image2-skills/.env` |
| macOS | `$HOME/.vk-gpt-image2-skills/.env` |

配置包含：

```dotenv
API_HOST=你的 API 地址
API_KEY=你的 API Key
OUTPUT_DIR=图片保存根目录（可留空）
```

推荐直接让正在使用的 Agent 调用 skill 进行配置，并提供实际的 `API_HOST` 和 `API_KEY`。skill 会通过标准输入调用 `configure`，先验证凭据和默认模型的访问权限，再写入用户级 `.env`。

升级默认模型时，只需将 [bin/default-model.txt](skills/vk-gpt-image2/bin/default-model.txt) 中的一行替换为新的模型 ID。随技能安装的 CLI 在下次运行时读取它。单次生成或编辑可用 `--model` 指定模型。

```text
使用 vk-gpt-image2 skill 配置图片服务。API_HOST 是 https://api.openai.com（这里改成你的 API 地址），API_KEY sk-xxxx（这里改成你的 API Key）。
```

配置行为：

- `API_HOST` 可以包含或省略 `/v1`，保存时会自动规范化。
- `OUTPUT_DIR` 可选；缺失或为空时使用 `.env` 所在目录，相对路径也从该目录解析。
- 首次配置会写入 `.env` 所在目录作为默认根目录；重新配置 API 时保留已有自定义值。
- 只有验证成功才创建或替换 `.env`。
- 验证失败不会修改已有配置。
- 不读取系统环境变量、仓库内 `.env`、命令行密钥或旧变量名。

## 在 Agent 中使用

不同 Agent 的显式 skill 调用语法可能不同。下面使用通用自然语言示例；如果所用 Agent 支持 `/skill-name` 语法，也可以把 `vk-gpt-image2 skill` 写成 `/vk-gpt-image2`。

文生图：

```text
使用 vk-gpt-image2 skill 生成一张 16:9 的电影感桌面壁纸：日落时绿色山丘上空出现金色闪电，不要文字和水印。
```

参考图生成：

```text
使用 vk-gpt-image2 skill，以 D:\images\reference.png 为参考，生成一张 3:2 的写实旅行海报，不要文字和水印。
```

剪贴板图片编辑：

```text
使用 vk-gpt-image2 skill 编辑我剪贴板中的图片，把背景改为雨夜街道，保留人物外观。
```

局部重绘：

```text
使用 vk-gpt-image2 skill 打开手绘蒙版工具，我要圈出需要替换的区域，然后把该区域改成一束白色鲜花。
```

Agent 会根据 `SKILL.md` 选择当前平台的二进制、整理英文图片提示词并调用 API。生成完成后，本地绝对路径会写入生成报告；报告下方仅保留普通的可点击文本预览链接，不再单独显示路径，也不会使用附件式图片块或 Markdown 图片语法将成品行内嵌入。

正常生成会直接执行一次 CLI 调用，并使用 `--report-format json` 返回已核验的路径、尺寸、格式、MIME、文件大小和保存时间。不需要先检查 `.env`、可执行文件或输出目录，也不需要在生成后再次读取图片元数据；CLI 会统一校验并在失败时返回明确错误。

成功生成或编辑后，最终回复使用以下报告格式并保留分组空行。模型字段取自本次 CLI 返回的 JSON `model` 值。

```text
生成报告

状态              success
生成模式          text-to-image
模型              <CLI JSON 中的 model>
请求尺寸          1254x1254
输出尺寸          1254x1254
图片数量          1

生成耗时          3m 46s
文件名            cute-kitten_20260803.png
文件地址          D:\images\cute-kitten_20260803.png
文件格式          PNG
MIME 类型         image/png
文件大小          2.8 MB

保存时间          2026-08-03 20:14:19
```

报告下方输出“预览图片 N”链接按钮，不再重复显示文件地址。预览按钮下方会提示：如果点击预览按钮没有效果，请直接复制文件路径到资源管理器打开。

在 Codex 中，图片请求首次等待 60 秒；如果仍在运行，之后每 20 秒等待一次，不使用 1 秒或 10 秒短轮询，也不会再次连续等待 60 秒。桌面端和 VS Code 扩展均应用此规则。这样既能及时取得生成结果，也能减少长任务完成时被折叠的工具事件数量，规避部分客户端版本在内容高度收缩后保留失效滚动位置的问题。

## 默认尺寸规则

当用户直接给出 `WIDTHxHEIGHT` 时，skill 会优先使用该像素尺寸。只给出支持的图片比例时，skill 会映射为下表尺寸并显式传给 `--size`：

| 图片比例 | 请求尺寸 |
| --- | --- |
| 1:1 | `1254x1254` |
| 3:2 | `1536x1024` |
| 2:3 | `1024x1536` |
| 16:9 | `1672x940` |
| 9:16 | `940x1672` |
| 4:3 | `1451x1084` |
| 3:4 | `1084x1451` |
| 21:9 | `1922x818` |

尺寸选择顺序：

1. 用户指定 `WIDTHxHEIGHT`：严格使用该值。
2. 用户只指定支持的比例：使用表中的映射尺寸。
3. 尺寸和比例均未指定：使用 `1254x1254`。
4. 只指定了未列出的比例：要求补充像素尺寸或选择支持的比例，不静默近似。

CLI 不提供 `--aspect-ratio` 参数；直接调用 CLI 时使用 `--size WIDTHxHEIGHT`。未传 `--size` 的 CLI 默认值同样是 `1254x1254`。

## 直接使用 CLI

下面以 macOS/Linux 风格命令为例，Windows PowerShell 中将 `$EXE` 设置为对应 `.exe` 路径即可。

```bash
EXE="./skills/vk-gpt-image2/bin/vk-gpt-image2-macos-arm64"
```

文生图：

```bash
"$EXE" \
  --prompt "A cinematic desktop wallpaper of golden lightning over green hills at sunset, no text, no watermark." \
  --size 1672x940
```

参考图生成：

```bash
"$EXE" \
  --image "/absolute/path/to/reference.png" \
  --prompt "Create a new photorealistic image inspired by the reference, no text, no watermark." \
  --size 1536x1024
```

自动矩形蒙版：

```bash
"$EXE" \
  --image "/absolute/path/to/source.png" \
  --mask-auto rect \
  --mask-rect 120,80,640,360 \
  --prompt "Replace only the masked area with white flowers. Preserve everything else."
```

浏览器手绘蒙版：

```bash
"$EXE" \
  --image "/absolute/path/to/source.png" \
  --mask-draw \
  --prompt "Replace only the painted area. Preserve everything else."
```

离线自检：

```bash
"$EXE" --self-test
```

常用参数：

| 参数 | 说明 | 默认值 |
| --- | --- | --- |
| `--prompt TEXT` | 英文图片提示词 | 无 |
| `--prompt-file PATH` | UTF-8 提示词文件 | 无 |
| `--image PATH` | 输入或参考图，可重复 | 无 |
| `--clipboard-image` | 使用剪贴板图片 | 关闭 |
| `--size WIDTHxHEIGHT` | API 请求尺寸 | `1254x1254` |
| `--n N` | 生成数量 | `1` |
| `--response-format` | `b64_json` 或 `url` | `b64_json` |
| `--report-format` | 成功结果使用 `text` 或 `json` | `text` |
| `--timeout SECONDS` | 单次请求超时 | `600` |
| `--output-dir PATH` | 覆盖输出根目录，仍追加日期目录 | `OUTPUT_DIR` 或 `.env` 所在目录 |
| `--target-size WIDTHxHEIGHT` | 生成后裁剪缩放 | 无 |
| `--dry-run` | 校验并打印请求，不调用图片 API | 关闭 |

完整参数见 [CLI 参考](skills/vk-gpt-image2/references/cli.md)，蒙版细节见 [蒙版编辑参考](skills/vk-gpt-image2/references/mask.md)。

## 输出文件

默认输出根目录来自 `OUTPUT_DIR`，未配置时使用用户级 `.env` 所在目录。每次运行根据命令启动时的本地日期进入无补零的 `<年>/<月>/<日>` 子目录；`--output-dir` 可以覆盖根目录，但同样会追加日期。普通生成请求只写入最终图片；使用蒙版编辑时，会按需额外写入 PNG 蒙版和预览图：

```text
<输出根目录>/
└── 2026/8/3/
    ├── image2_<timestamp>.png
    ├── generated-masks/
    ├── drawn-masks/
    └── mask-overlays/
```

- `*.png`：生成或编辑后的图片。
- `generated-masks/`、`drawn-masks/`、`mask-overlays/`：蒙版及编辑区域预览。
- 输入图片仍会按需自动旋转、缩放并转码，但处理副本位于系统临时目录，命令结束后自动删除，不会在日期输出目录中创建 `processed-inputs/`。
- API 原始响应和运行摘要只在内存中使用，不会保存为 JSON 文件；`--report-format json` 仅将最终报告写到标准输出。

## 重试与错误处理

CLI 会重试网络错误、超时、HTTP `408`、`429`、`5xx` 和一次空 `data` 响应；不会重试 `401`、`403`、`insufficient_quota` 或 `content_policy_violation`。

请求失败时，CLI 会将最终错误打印到标准错误，不会把响应写入输出目录。详细排查方法见 [故障排查](skills/vk-gpt-image2/references/troubleshooting.md)。

## 校验随附二进制

SHA-256 校验值位于 [`SHA256SUMS`](skills/vk-gpt-image2/bin/SHA256SUMS)。macOS 可在 `bin` 目录运行：

```bash
shasum -a 256 -c SHA256SUMS
```

Windows PowerShell 可以使用 `Get-FileHash -Algorithm SHA256 <文件路径>`，并与 `SHA256SUMS` 中对应条目比较。

## 从源码构建

开发环境需要 Go 1.24 或更高版本。进入 skill 目录后运行：

```bash
cd skills/vk-gpt-image2
go build ./cmd/vk-gpt-image2
go test ./...
```

跨平台构建时设置 `CGO_ENABLED=0`、`GOOS` 和 `GOARCH`。完整示例见 [CLI 参考中的构建说明](skills/vk-gpt-image2/references/cli.md#build-from-source)。

项目测试覆盖配置验证、请求构造、文本与 JSON 报告、多图元数据、图片编辑流程、蒙版工具、重试策略，以及四个平台二进制的目标架构、构建信息和 macOS ARM64 签名。

## 项目结构

```text
skills/vk-gpt-image2/
├── SKILL.md                 # Agent 工作流和尺寸规则
├── agents/openai.yaml       # OpenAI Agent 展示信息
├── bin/                     # 四个平台二进制与 SHA256SUMS
├── cmd/vk-gpt-image2/       # Go CLI 源码和测试
└── references/              # CLI、蒙版和故障排查文档
```

核心入口是 [`SKILL.md`](skills/vk-gpt-image2/SKILL.md)。
