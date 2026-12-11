# GPT Image CLI Reference

Run:

```bash
EXE="<skill-directory>/bin/<platform-executable>"
"$EXE" [options]
```

Choose `<platform-executable>` from `vk-gpt-image2-windows-amd64.exe`, `vk-gpt-image2-windows-arm64.exe`, `vk-gpt-image2-macos-amd64`, or `vk-gpt-image2-macos-arm64`. The executable is self-contained and requires no installed language runtime or third-party library.

## Build From Source

Run these PowerShell commands from the skill directory. Go requires `GOOS=darwin` for macOS, while `-o` writes the final user-facing filename directly with `macos`; no rename step is needed.

```powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w -X main.version=1.1.0" -o "bin/vk-gpt-image2-windows-amd64.exe" ./cmd/vk-gpt-image2

$env:GOARCH = "arm64"
go build -trimpath -ldflags "-s -w -X main.version=1.1.0" -o "bin/vk-gpt-image2-windows-arm64.exe" ./cmd/vk-gpt-image2

$env:GOOS = "darwin"
$env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w -X main.version=1.1.0" -o "bin/vk-gpt-image2-macos-amd64" ./cmd/vk-gpt-image2

$env:GOARCH = "arm64"
go build -trimpath -ldflags "-s -w -X main.version=1.1.0" -o "bin/vk-gpt-image2-macos-arm64" ./cmd/vk-gpt-image2
```

## Core Inputs

- `--prompt TEXT`: prompt text. Mutually exclusive with `--prompt-file`.
- `--prompt-file PATH`: UTF-8 prompt file.
- `--model MODEL` overrides the default for one request. The CLI reads the default from [default-model.txt](../bin/default-model.txt) beside the executable. When the executable is distributed alone, it uses the model embedded at build time.
- `--size WIDTHxHEIGHT`: API request size. Default `1254x1254`.
- `--n N`: number of variants. Default `1`.
- `--response-format b64_json|url`: default `b64_json`.
- `--report-format text|json`: successful result format. Default `text`; agents should use `json`.
- `--timeout SECONDS`: request timeout. Default `600` seconds (10 minutes).

## API Configuration

The executable loads exactly the user-level configuration file: `%USERPROFILE%/.vk-gpt-image2-skills/.env` on Windows and `$HOME/.vk-gpt-image2-skills/.env` on macOS:

```dotenv
API_HOST=https://api.openai.com/v1
API_KEY=your_api_key
OUTPUT_DIR=
```

This exact user-level file and both API settings are required. `OUTPUT_DIR` is optional and defaults to the directory containing the `.env`. Relative output roots are resolved from the `.env` directory; absolute paths are used directly. Environment variables and `~` are not expanded. System environment variables used as API settings, repository-local `.env` files, command-line API credentials, legacy variable names, `.env.example`, and built-in API defaults are not used. `API_HOST` may include or omit `/v1`; the executable removes trailing slashes and appends `/v1` when needed before adding `/images/generations` or `/images/edits`.

When the user-level `.env` is missing or needs replacement, provide `API_HOST` and `API_KEY` to the AI assistant. The assistant passes them as one JSON object to `"$EXE" configure` through standard input. This subcommand accepts no credential arguments, normalizes `API_HOST`, and validates access to the default model. It queries `GET <normalized API_HOST>/models/{model}` first and, when the gateway does not implement the single-model endpoint (a common difference on AI-router proxies), falls back to `GET <normalized API_HOST>/models` and requires the default model ID in the returned model list. Network-level failures (unreachable host or timeout) stop immediately without the list fallback. It creates or replaces the user-level `.env` only after successful authentication and model confirmation. The saved host includes `/v1`; first-time configuration writes the `.env` directory as `OUTPUT_DIR`, while reconfiguration preserves an existing custom root. Failed validation never creates a missing file or changes an existing one.

## Image-To-Image

- `--image PATH`: input/reference image. Repeat for multiple images.
- `--clipboard-image`: save OS clipboard image to a temporary PNG and use it as `--image`.
- `--clipboard-dir PATH`: exact directory for clipboard snapshots. By default they use `<dated-output-directory>/clipboard-inputs`.

## Mask Editing

- `--mask PATH`: user-provided mask image.
- `--mask-draw`: open a manual painter to brush, rectangle, or circle the edit area.
- `--mask-auto full|center|border|rect|circle|alpha`: generate a mask.
- `--mask-rect X,Y,W,H`: rectangle for `--mask-auto rect`.
- `--mask-circle X,Y,R`: circle for `--mask-auto circle`.
- `--mask-invert`: invert edit/preserve areas.
- `--mask-feather PX`: blur mask edge by this many pixels.
- `--no-mask-overlay`: do not create overlay preview.

Manual painter standalone usage:

```bash
SKILL_DIR="<skill-directory>"
"$EXE" mask-painter \
  --image /absolute/source.png \
  --output /absolute/mask.png
```

## Preprocessing

Preprocessing is enabled by default for input images.

- `--no-preprocess`: upload original input image files.
- `--max-input-side N`: default `2048`.
- `--max-input-megapixels N`: default `8`.
- `--jpeg-quality N`: default `92`.

Processed copies are created in the system temporary directory and deleted when the command finishes. They are not written under the dated output directory.

## Output

- `--output-dir PATH`: override the configured output root; the date directories are still appended.
- `--basename NAME`: default `image2`.
- `--target-size WIDTHxHEIGHT`: crop/resize each result after generation.
- `--dry-run`: validate and print request details without calling the API.
- `--self-test`: run offline environment checks and exit.

Successful normal runs write only the final report to standard output. Text reports retain
`Image N saved to: <absolute-path>` lines for compatibility. JSON reports contain `status`, `mode`,
`model`, `request_size`, `elapsed_ms`, `attempts`, and an `outputs` array. Each output contains
`file_name`, `path`, `width`, `height`, `format`, `mime_type`, `bytes`, and `saved_at`. API URLs,
revised prompts, HTTP status diagnostics, and raw API payloads are not included. Errors and the
interactive mask-painter URL use standard error.

When `--target-size` is present, the report lists the final resized images. Otherwise it lists the
images decoded from the API response. The CLI verifies every reported path and reads its metadata
before returning success, so callers do not need a second metadata command.

Every run uses `<root>/<year>/<month>/<day>` based on the local command-start date, with unpadded month and day values. For example, a root of `/images` on August 3, 2026 writes to `/images/2026/8/3`. The dated output directory contains image artifacts only. Raw API responses and run summaries are kept in memory and are not persisted as JSON files.
