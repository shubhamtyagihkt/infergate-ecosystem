# infergate-ecosystem

One command that runs the whole of infergate on macOS, Linux or Windows. It
downloads prebuilt releases, so you need no Go, Node or other toolchain.

```
chat page -> infergate-chat :3000 -> infergate-orchestrator :8090 -> infergate-lite :8080 -> Ollama
```

## Run

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/shubhamtyagihkt/infergate-ecosystem/main/scripts/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/shubhamtyagihkt/infergate-ecosystem/main/scripts/install.ps1 | iex
```

Then open http://127.0.0.1:3000. Press Ctrl+C to stop everything. Run it again
with `./infergate` (`.\infergate.exe` on Windows).

The first run downloads the services, [Ollama](https://ollama.com) if it is not
installed (0.2 GB on macOS, about 1.7 GB on Linux and Windows) and the chat
model (`qwen3:4b`, 2.5 GB). Releases and downloads are checked against their
SHA-256 sums.

## Options

| Flag | Default | |
| --- | --- | --- |
| `-model` | `qwen3:4b` | chat model, pulled if missing; needs tool support |
| `-port` | `3000` | chat page |
| `-gateway-port`, `-orchestrator-port` | `8080`, `8090` | change if taken |
| `-ollama` | `http://127.0.0.1:11434` | an Ollama already running there is used |
| `-sd-url` | | a running `sd-server`, to enable images |
| `-dir` | user cache directory | downloads and logs |

- **Weather:** set `OPENWEATHER_API_KEY` before starting.
- **Images:** not installed automatically. Run
  [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp)'s
  `sd-server` (see the infergate-lite README) and pass `-sd-url`.
- **Phones:** the page listens on this computer only and has no login.

## Releasing

Push a `v*` tag in a component repo to publish it. Then set its version in
`internal/stack/stack.go`, so only combinations that CI has run are shipped.
