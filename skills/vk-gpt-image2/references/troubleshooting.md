# GPT Image Troubleshooting

## Self Test

Run offline checks:

```bash
"$EXE" --self-test
```

Checks include the standalone runtime target, the user-level `.env`, API key, configured host/endpoints, clipboard backend, output directory write access, embedded mask painter, and executable path. No Python, Node.js, Go, npm package, or third-party dynamic library is needed at runtime.

For normal image requests, invoke the CLI directly instead of running `--self-test` or separate
filesystem checks first. The CLI validates configuration, inputs, and output access itself.

## API Configuration

Create the user-level `.env` at `%USERPROFILE%/.vk-gpt-image2-skills/.env` on Windows or `$HOME/.vk-gpt-image2-skills/.env` on macOS:

```dotenv
API_HOST=https://api.openai.com/v1
API_KEY=your_api_key
OUTPUT_DIR=
```

The exact user-level path is the only runtime configuration source. Both `API_HOST` and `API_KEY` must be non-empty. `OUTPUT_DIR` is optional; missing or empty values use the `.env` directory. Relative paths resolve from that directory, while absolute paths are used directly. The executable does not use API settings from system environment variables, repository-local `.env` files, CLI overrides, legacy setting names, `.env.example`, or built-in defaults.

Generated artifacts are saved below `<OUTPUT_DIR>/<year>/<month>/<day>` using the local command-start date, for example `2026/8/3`. `--output-dir` overrides the root but does not disable date partitioning. If output creation fails, check the configured root and the dated path reported by `--self-test` for directory permissions.

`API_HOST` may include or omit `/v1`. The executable removes trailing slashes and appends `/v1` automatically when needed. A successful `configure` call saves the normalized address including `/v1`.

If the user-level `.env` is missing, the executable stops before any image request and tells the user to provide `API_HOST` and `API_KEY` to the AI assistant. The assistant must send those values as JSON to `"$EXE" configure` through standard input. The command performs a no-image validation request to `<normalized API_HOST>/models/{model}` first; when the gateway does not implement the single-model endpoint (a common difference on AI-router proxies), it falls back to `GET <normalized API_HOST>/models` and requires the default model ID in the returned model list. Network-level failures (unreachable host or timeout) stop immediately without the fallback. Only a successful authenticated response confirming the default model ID permits creation or replacement of the user-level `.env`. First-time configuration writes the `.env` directory as `OUTPUT_DIR`, and successful reconfiguration preserves an existing custom value. Invalid credentials, unavailable hosts/models, and malformed input never create a missing file or change an existing one.

## Retry Behavior

Each request uses a 600-second (10-minute) timeout by default. Override it with `--timeout SECONDS` when needed.

The script retries:

- network errors
- timeouts
- HTTP `408`, `429`, and `5xx`
- one empty `data` response

It does not retry:

- `401`
- `403`
- `insufficient_quota`
- `content_policy_violation`

Failed attempt responses remain in memory. After retries are exhausted, the executable prints the final sanitized error to standard error and does not persist response JSON.

## Clipboard Backends

- Windows / WSL: `powershell.exe`
- Linux Wayland: `wl-paste`
- Linux X11: `xclip`

If no backend is available, use `--image PATH` instead.

## Manual Mask Painter

`--mask-draw` starts a localhost server and opens the system browser. If it fails:

- confirm a graphical desktop and default browser are available
- open the localhost URL printed by the executable manually if the browser does not launch
- confirm local firewall policy allows a loopback-only server
- if no GUI is available, create a mask file manually and pass it with `--mask PATH`

On macOS, if the file is not executable after checkout, run `chmod +x <executable>`. If Gatekeeper quarantines a downloaded artifact, use Finder's Open action for the first launch.
