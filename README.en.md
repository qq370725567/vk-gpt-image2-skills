<p align="center"><img src="./data/images/banner.svg" alt="vk-gpt-image2-skills: GPT Image image generation and editing skill for AI agents" width="800" /></p>

<h3 align="center">GPT Image Image Generation and Editing Skill for AI Agents</h3>

<p align="center">
  <a href="https://github.com/qq370725567/vk-gpt-image2-skills"><img src="https://img.shields.io/github/stars/qq370725567/vk-gpt-image2-skills?style=flat-square&color=0969da" alt="Stars"></a>
  <a href="https://github.com/qq370725567/vk-gpt-image2-skills/forks"><img src="https://img.shields.io/github/forks/qq370725567/vk-gpt-image2-skills?style=flat-square&color=2da44e" alt="Forks"></a>
  <a href="./skills/vk-gpt-image2/SKILL.md"><img src="https://img.shields.io/badge/Model-gpt--image-0e7490?style=flat-square" alt="Model: gpt-image"></a>
  <a href="./skills/vk-gpt-image2/bin"><img src="https://img.shields.io/badge/Platforms-Windows%20%7C%20macOS-7c3aed?style=flat-square" alt="Platforms: Windows and macOS"></a>
  <a href="./skills/vk-gpt-image2/cmd/vk-gpt-image2"><img src="https://img.shields.io/badge/Runtime-Standalone%20Go%20CLI-f59e0b?style=flat-square" alt="Runtime: standalone Go CLI"></a>
</p>

<p align="center">
  <a href="./README.md">简体中文</a> | <strong>English</strong>
</p>

> Image generation, reference-image editing, and localized repainting workflows are continuously updated. Stars are welcome.

Includes a standalone Go CLI and binaries for four Windows and macOS platforms. It is not tied to any particular agent product: any agent that can read `SKILL.md` and run local commands can use it. You can also bypass the agent and run the CLI directly.

## Features

- Generate images from text
- Generate images from one or more reference images
- Read images from the system clipboard
- Perform localized edits using an existing mask, an automatically generated mask, or a browser-based hand-drawn mask
- Automatically preprocess large images, normalize masks, and generate edit-region previews
- Support `b64_json` and URL responses while saving only image artifacts to the output directory
- Configure an image output root and automatically partition runs by local year, month, and day
- Show local absolute paths in the generation report, followed by clickable image preview links and a fallback notice, without attaching or rendering images inline
- Include a fixed-field plain-text generation report with mode, dimensions, elapsed time, and file details
- Let the CLI return one verified JSON report so agents need no separate preflight or post-generation metadata command
- In Codex, wait 60 seconds initially and then every 20 seconds to balance responsiveness with long-task scroll stability
- Support multiple image outputs, post-generation crop and resize, and retries for recoverable errors
- Validate `API_HOST`, `API_KEY`, and access to the default image model
- Include the runtime environment, with no additional Python, Node.js, Go, or third-party runtime installation required

## Supported Platforms

The repository includes the following standalone binaries:

| OS | Architecture | File |
| --- | --- | --- |
| Windows | x64 | `vk-gpt-image2-windows-amd64.exe` |
| Windows | ARM64 | `vk-gpt-image2-windows-arm64.exe` |
| macOS | Intel | `vk-gpt-image2-macos-amd64` |
| macOS | Apple Silicon | `vk-gpt-image2-macos-arm64` |

The binaries are located in [`skills/vk-gpt-image2/bin`](skills/vk-gpt-image2/bin). If executable permissions are not preserved after checking out the repository on macOS, run the following command before the first launch:

```bash
chmod +x skills/vk-gpt-image2/bin/vk-gpt-image2-macos-*
```

## Install for an Agent

### Automatic Installation with AI (Recommended)

Send the following prompt and the AI will install the skill automatically:

```text
Install the vk-gpt-image2 skill from this Git repository: https://github.com/qq370725567/vk-gpt-image2-skills.git
Then configure my image service with API_HOST set to (replace this with your API address) and API_KEY set to (replace this with your API key).
After installation succeeds, you must remind me to restart the corresponding AI agent.
```

After replacing the placeholders with your configuration, a complete installation prompt looks like this:

```text
Install the vk-gpt-image2 skill from this Git repository: https://github.com/qq370725567/vk-gpt-image2-skills.git
Then configure my image service with API_HOST set to https://api.domain.com and API_KEY set to sk-xxxxxxxxxxxxxxxxxxxxx.
After installation succeeds, you must remind me to restart the corresponding AI agent.
```

### Manual Installation

Clone the repository:

```bash
git clone https://github.com/qq370725567/vk-gpt-image2-skills.git
cd vk-gpt-image2-skills
```

Copy the entire [`skills/vk-gpt-image2`](skills/vk-gpt-image2) directory into your agent's skills directory, then have the agent load its `SKILL.md`. Skill discovery paths and invocation syntax vary by agent product, so refer to the relevant product documentation. At runtime, the agent must be allowed to execute the bundled binary for the current platform.

#### Codex Installation Example

The default Codex installation directories are:

- Windows: `%USERPROFILE%/.codex/skills/vk-gpt-image2`
- macOS: `$HOME/.codex/skills/vk-gpt-image2`
- When `CODEX_HOME` is set: `$CODEX_HOME/skills/vk-gpt-image2`

Windows PowerShell example:

```powershell
$codexRoot = if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $env:USERPROFILE ".codex" }
$target = Join-Path $codexRoot "skills\vk-gpt-image2"
New-Item -ItemType Directory -Force (Split-Path $target) | Out-Null
Copy-Item -Recurse -Force ".\skills\vk-gpt-image2" $target
```

macOS example:

```bash
CODEX_ROOT="${CODEX_HOME:-$HOME/.codex}"
mkdir -p "$CODEX_ROOT/skills"
cp -R ./skills/vk-gpt-image2 "$CODEX_ROOT/skills/"
```

After installation, reopen the Codex session so the skill can be discovered again. Other agents use the same `vk-gpt-image2` directory contents; only the destination skills path needs to be changed.

## Initial Configuration

Image requests read API settings only from a fixed configuration file in the user directory:

| OS | Configuration File |
| --- | --- |
| Windows | `%USERPROFILE%/.vk-gpt-image2-skills/.env` |
| macOS | `$HOME/.vk-gpt-image2-skills/.env` |

The configuration contains:

```dotenv
API_HOST=your API address
API_KEY=your API key
OUTPUT_DIR=image output root (optional)
```

The recommended approach is to ask the agent currently in use to configure the skill and provide the actual `API_HOST` and `API_KEY`. The skill invokes `configure` through standard input, validates the credentials and access to the default model, and then writes the user-level `.env` file.

To upgrade the default model, replace the single model ID in [bin/default-model.txt](skills/vk-gpt-image2/bin/default-model.txt). The bundled CLI reads it on the next run. Use `--model` to select a model for a single generation or edit.

```text
Use the vk-gpt-image2 skill to configure the image service. API_HOST is https://api.openai.com (replace this with your API address), and API_KEY is sk-xxxx (replace this with your API key).
```

Configuration behavior:

- `API_HOST` may include or omit `/v1`; it is normalized automatically when saved.
- `OUTPUT_DIR` is optional; missing or empty values use the `.env` directory, and relative paths resolve from that directory.
- First-time configuration writes the `.env` directory as the default root; reconfiguring API credentials preserves an existing custom value.
- The `.env` file is created or replaced only after successful validation.
- Failed validation does not modify an existing configuration.
- System environment variables, repository-local `.env` files, command-line keys, and legacy variable names are not read.

## Use in an Agent

Explicit skill invocation syntax varies by agent. The examples below use generic natural-language instructions. If your agent supports `/skill-name` syntax, you can replace `vk-gpt-image2 skill` with `/vk-gpt-image2`.

Text-to-image generation:

```text
Use the vk-gpt-image2 skill to generate a cinematic 16:9 desktop wallpaper: golden lightning over green hills at sunset, with no text or watermark.
```

Reference-image generation:

```text
Use the vk-gpt-image2 skill with D:\images\reference.png as a reference to generate a photorealistic 3:2 travel poster, with no text or watermark.
```

Clipboard image editing:

```text
Use the vk-gpt-image2 skill to edit the image in my clipboard. Change the background to a rainy nighttime street while preserving the person's appearance.
```

Localized repainting:

```text
Use the vk-gpt-image2 skill to open the hand-drawn mask tool. I want to mark the area to replace, then change that area into a bouquet of white flowers.
```

The agent selects the correct platform binary according to `SKILL.md`, converts the request into an English image prompt, and calls the API. After generation, it writes each local absolute path in the generation report. Below the report, it shows ordinary clickable text preview links without displaying the paths again, followed by a reminder to copy the file path into File Explorer if the preview button has no effect. It does not use attachment-style image blocks or Markdown image syntax to render the result inline.

Normal generation uses one direct CLI call with `--report-format json`. The result includes verified paths, dimensions, formats, MIME types, byte sizes, and saved times. No separate `.env`, executable, or output-directory preflight is needed, and the agent does not read image metadata again after generation; the CLI performs those checks and reports failures directly.

After a successful generation or edit, the final response uses the following report format and group spacing. The Model field shows the `model` value from the CLI JSON for that request.

```text
Generation report

Status             success
Generation mode    text-to-image
Model              <model from CLI JSON>
Request size       1254x1254
Output size        1254x1254
Image count        1

Generation time    3m 46s
File name          cute-kitten_20260803.png
File path          D:\images\cute-kitten_20260803.png
File format        PNG
MIME type          image/png
File size          2.8 MB

Saved at           2026-08-03 20:14:19
```

Below the report, the `Preview image N` link buttons are followed by a reminder to copy the file path into File Explorer if previewing has no effect; the file paths are not repeated.

In Codex, image requests wait 60 seconds initially and then every 20 seconds while still running. They do not use 1-second or 10-second polling or another consecutive 60-second wait. This rule applies to both the desktop app and VS Code extension. It returns completed results promptly while reducing the number of tool events collapsed after long tasks, working around client versions that retain a stale scroll position after the content height shrinks.

## Default Size Rules

When the user provides `WIDTHxHEIGHT` directly, the skill gives that pixel size priority. When the user specifies only a supported aspect ratio, the skill maps it to the size below and passes it explicitly to `--size`:

| Aspect Ratio | Request Size |
| --- | --- |
| 1:1 | `1254x1254` |
| 3:2 | `1536x1024` |
| 2:3 | `1024x1536` |
| 16:9 | `1672x940` |
| 9:16 | `940x1672` |
| 4:3 | `1451x1084` |
| 3:4 | `1084x1451` |
| 21:9 | `1922x818` |

Size selection order:

1. If the user specifies `WIDTHxHEIGHT`, use that value exactly.
2. If the user specifies only a supported aspect ratio, use the mapped size from the table.
3. If neither a size nor an aspect ratio is specified, use `1254x1254`.
4. If only an unlisted aspect ratio is specified, ask for a pixel size or a supported ratio instead of silently approximating it.

The CLI does not provide an `--aspect-ratio` option. When calling the CLI directly, use `--size WIDTHxHEIGHT`. The CLI default when `--size` is omitted is also `1254x1254`.

## Use the CLI Directly

The examples below use macOS/Linux-style commands. In Windows PowerShell, set `$EXE` to the path of the corresponding `.exe` file.

```bash
EXE="./skills/vk-gpt-image2/bin/vk-gpt-image2-macos-arm64"
```

Text-to-image generation:

```bash
"$EXE" \
  --prompt "A cinematic desktop wallpaper of golden lightning over green hills at sunset, no text, no watermark." \
  --size 1672x940
```

Reference-image generation:

```bash
"$EXE" \
  --image "/absolute/path/to/reference.png" \
  --prompt "Create a new photorealistic image inspired by the reference, no text, no watermark." \
  --size 1536x1024
```

Automatic rectangular mask:

```bash
"$EXE" \
  --image "/absolute/path/to/source.png" \
  --mask-auto rect \
  --mask-rect 120,80,640,360 \
  --prompt "Replace only the masked area with white flowers. Preserve everything else."
```

Browser-based hand-drawn mask:

```bash
"$EXE" \
  --image "/absolute/path/to/source.png" \
  --mask-draw \
  --prompt "Replace only the painted area. Preserve everything else."
```

Offline self-test:

```bash
"$EXE" --self-test
```

Common options:

| Option | Description | Default |
| --- | --- | --- |
| `--prompt TEXT` | English image prompt | None |
| `--prompt-file PATH` | UTF-8 prompt file | None |
| `--image PATH` | Input or reference image; repeatable | None |
| `--clipboard-image` | Use an image from the clipboard | Off |
| `--size WIDTHxHEIGHT` | API request size | `1254x1254` |
| `--n N` | Number of images to generate | `1` |
| `--response-format` | `b64_json` or `url` | `b64_json` |
| `--report-format` | Successful result as `text` or `json` | `text` |
| `--timeout SECONDS` | Per-request timeout | `600` |
| `--output-dir PATH` | Override the output root; date directories are still appended | `OUTPUT_DIR` or the `.env` directory |
| `--target-size WIDTHxHEIGHT` | Crop and resize after generation | None |
| `--dry-run` | Validate and print the request without calling the image API | Off |

See the [CLI reference](skills/vk-gpt-image2/references/cli.md) for all options and the [mask editing reference](skills/vk-gpt-image2/references/mask.md) for mask details.

## Output Files

The default output root comes from `OUTPUT_DIR`; when it is not configured, the user-level `.env` directory is used. Each run enters unpadded `<year>/<month>/<day>` directories based on the local command-start date. `--output-dir` overrides the root but still appends the date. A normal generation request writes only final images. Mask edits may additionally write PNG masks and previews:

```text
<output-root>/
`-- 2026/8/3/
    |-- image2_<timestamp>.png
    |-- generated-masks/
    |-- drawn-masks/
    `-- mask-overlays/
```

- `*.png`: The generated or edited images.
- `generated-masks/`, `drawn-masks/`, and `mask-overlays/`: Masks and edit-region previews.
- Input images are still auto-oriented, resized, and transcoded as needed, but processed copies live in the system temporary directory and are deleted when the command finishes. The CLI does not create `processed-inputs/` in the dated output directory.
- Raw API responses and run summaries remain in memory and are not saved as JSON files; `--report-format json` writes only the final report to standard output.

## Retries and Error Handling

The CLI retries network errors, timeouts, HTTP `408`, `429`, and `5xx` responses, plus one empty `data` response. It does not retry `401`, `403`, `insufficient_quota`, or `content_policy_violation` errors.

When a request fails, the CLI prints the final error to standard error and does not write the response into the output directory. See [Troubleshooting](skills/vk-gpt-image2/references/troubleshooting.md) for detailed diagnostic steps.

## Verify the Bundled Binaries

SHA-256 checksums are listed in [`SHA256SUMS`](skills/vk-gpt-image2/bin/SHA256SUMS). On macOS, run the following command from the `bin` directory:

```bash
shasum -a 256 -c SHA256SUMS
```

On Windows PowerShell, use `Get-FileHash -Algorithm SHA256 <file-path>` and compare the result with the corresponding entry in `SHA256SUMS`.

## Build from Source

The development environment requires Go 1.24 or later. Enter the skill directory and run:

```bash
cd skills/vk-gpt-image2
go build ./cmd/vk-gpt-image2
go test ./...
```

For cross-platform builds, set `CGO_ENABLED=0`, `GOOS`, and `GOARCH`. See the [build instructions in the CLI reference](skills/vk-gpt-image2/references/cli.md#build-from-source) for complete examples.

The project test suite covers configuration validation, request construction, text and JSON reports, multi-image metadata, image-editing workflows, mask tools, retry policies, and the target architecture, build metadata, and macOS ARM64 signatures of all four platform binaries.

## Project Structure

```text
skills/vk-gpt-image2/
|-- SKILL.md                 # Agent workflow and size rules
|-- agents/openai.yaml       # OpenAI Agent display metadata
|-- bin/                     # Four platform binaries and SHA256SUMS
|-- cmd/vk-gpt-image2/       # Go CLI source code and tests
`-- references/              # CLI, mask, and troubleshooting documentation
```

The primary entry point is [`SKILL.md`](skills/vk-gpt-image2/SKILL.md).
