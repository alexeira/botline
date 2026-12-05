# botline

Copy text anywhere on your Mac. Add a note. Press Enter. A bot answers in a panel beside your terminal.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/architecture-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/architecture.png">
  <img alt="Diagram. You copy text. The botline panel in a Rex split catches it and posts it to the bot webhook. The bot answers through the reply server or the botline command. The answer shows in the timeline. Key s pastes a thread into the agent pane beside the panel." src="docs/assets/architecture.png">
</picture>

botline is a terminal app for [Rex](https://www.superlogical.com/rex). It runs in a split. It sends text to a bot webhook, such as a Grok Bot. The bot answers later. Each answer and each step shows in a timeline.

## Requirements

- [Rex](https://www.superlogical.com/rex) with Program Status and Program Resume. Use a current Rex (1.0 or later).
- A Grok Bot with a webhook trigger. See [docs/grok-bot.md](docs/grok-bot.md).
- A way for the bot to answer. Use Tailscale on the bot side and on your machine. Or let the bot run `botline reply` on the same machine.
- macOS or Linux. The clipboard watcher uses `osascript` on macOS. On Linux it uses `wl-paste` on Wayland. On X11 it uses `xclip` or `xsel`.
- Go 1.27 or later, only to build from source.

## Install

On macOS, use Homebrew. The package is a cask:

```sh
brew install --cask alexeira/tap/botline
```

On macOS or Linux, build with Go:

```sh
go install github.com/alexeira/botline/cmd/botline@latest
```

You can also download an archive from the [releases page](https://github.com/alexeira/botline/releases). The binaries are not signed. The Homebrew cask removes the macOS quarantine flag for you. For an archive on macOS, run `xattr -dr com.apple.quarantine botline` once.

To check the install, run `botline --version`.

## Quick start

1. Add your bot:

   ```sh
   botline init
   ```

   The command asks for the bot id, name, webhook URL and key. It writes `~/.config/botline/bots.json` with mode 600. It then asks if the bot runs on another machine. If yes, it lists your Tailscale and private IPs. You pick one. It writes `server.json` with a token.

   The command does not print the token. The token stays in `server.json` (mode 600). Add `--show-token` to print a new token once. If `server.json` exists, botline keeps it and does not change the token.

   To skip the questions, use flags. Read the key from stdin so it stays out of your shell history:

   ```sh
   echo "$KEY" | botline init --id grok --name Grok --url https://example.invalid/hook --key-stdin --listen 100.64.0.10
   ```

   The flags are `--bots`, `--id`, `--name`, `--color`, `--url`, `--key-stdin`, `--listen IP[:port]`, `--show-token` and `--force`. `--force` replaces an existing `bots.json`.

2. Connect botline to Rex:

   ```sh
   botline rex install
   ```

   The command writes `~/.config/rex/botline.lua` with the path of the binary and the resume trust rule. It adds `pcall(require, "botline")` and the key binding `ctrl+a>b` to your Rex `init.lua`, in a block between `-- botline: begin` and `-- botline: end`. Run it again to update the block. To see the changes first, run `botline rex install --print`. The `pcall` keeps the rest of `init.lua` working when `botline.lua` is missing, for example when you sync `init.lua` to another machine.

   In Rex, `ctrl+a>b` means: press `ctrl+a`, then press `b`. To use another key, run `botline rex install --key "ctrl+b>b"`.

   Then reload the Rex config:

   ```sh
   rex config reload
   ```

3. Check the setup:

   ```sh
   botline doctor
   ```

   It checks Rex, the config files and their modes, the reply server, the Rex action and the clipboard backend. Each line starts with `✓` (good), `!` (warning) or `✗` (failure). The command exits with code 1 only when a line shows `✗`. Use `botline doctor --bots PATH` to check another `bots.json`.

4. Open the panel. Press `ctrl+a`, then `b`, in the pane of your agent. The panel opens beside it.

5. Copy some text. The text appears in the message field. Press `tab` to go to the note. Type a note. Press `Enter`. botline sends the message.

You can also start the panel by hand. Pass `--target` so `s` knows the agent pane:

```sh
rex run --split right --label bots-panel -- botline --target "$REX_BLOCK" "optional text"
```

## Commands

| Command | What it does |
|---|---|
| `botline [text...]` | Open the panel. Text comes from the arguments or from stdin. Flags: `--panel`, `--bots`, `--state`, `--target`. |
| `botline init` | Add your bot. Optionally set up the reply server. |
| `botline rex install` | Connect botline to Rex. |
| `botline doctor` | Check the setup. |
| `botline reply`, `botline step` | A bot reports an answer or a step. |
| `botline serve` | Run the reply server without a panel. `botline serve --init --listen HOST:PORT` writes `server.json`. |
| `botline --version`, `botline version` | Print the version. |
| `botline help` | Print the usage. |

## Keys

The panel has three areas. Press `tab` to move between them: message, note, timeline. `shift+tab` goes back.

| Area | Key | Action |
|---|---|---|
| Message | `Enter` | New line |
| Note | `@` | Mention a bot. `up`, `down`, then `Enter` or `tab` to pick. `esc` closes the list. |
| Note | `Enter` | Send |
| Timeline | `up`, `down` or `k`, `j` | Select a message |
| Timeline | `Enter` or `space` | Open or close a message |
| Timeline | `s` | Paste the thread into the agent pane beside the panel |
| Timeline | `c` | Copy the answer |
| Timeline | `r` | Send a failed message again |
| Timeline | `x`, then `x` again | Discard the message |
| Any | `ctrl+c` or `ctrl+q` | Quit |

The `s` key works with Claude Code, Antigravity, Pi, OpenCode and Grok CLI. It works with any agent that reports Rex Program Status. It sends nothing to a plain shell.

## How bots answer

A `2xx` response from the webhook means the bot accepted the message. The answer comes later. The bot has three ways to send it:

| Way | When to use it |
|---|---|
| `botline reply` and `botline step` | The bot runs on the same machine as the panel. |
| `POST /v1/reply` and `POST /v1/step` | The bot runs on another machine. It needs the reply server and the token. |
| `@@bot ` line through `rex send` | Legacy. It gives the bot full control of the terminal. Avoid it. It accepts `reply_id`. |

Example:

```sh
botline step  --id m-... --bot grok --step p1 --title "reading the repo" --status running
botline reply --id m-... --bot grok --text "Done. The tests pass."
```

- Full field list, limits and status codes: [docs/contract.md](docs/contract.md).
- Set up a Grok Bot, with a routine prompt to copy: [docs/grok-bot.md](docs/grok-bot.md).

## Configuration files

| File | Location | Content |
|---|---|---|
| `bots.json` | `~/.config/botline/` | Your bots: `id`, `name`, `color`, `webhook_url`, `key`, `via`. Mode 600. |
| `server.json` | `~/.config/botline/` | The reply server: `listen` address and `token`. Mode 600. |
| `events.db` | `~/.local/state/botline/` | Messages, answers and steps (SQLite). The panel rebuilds its view from this file. |

botline refuses to read `bots.json` or `server.json` when other users can read them. Fix the mode with `chmod 600`.

The paths follow `XDG_CONFIG_HOME` and `XDG_STATE_HOME` when you set them.

`bots.json` example:

```json
[
  {"id": "grok", "name": "Grok", "webhook_url": "https://example.invalid/hook", "key": "<key>"},
  {"id": "reviewer", "name": "Reviewer", "via": "grok"}
]
```

A bot with `via` has no webhook. You reach it with `@Reviewer` in the note, through the bot named in `via`.

## Security notes

- The reply token is the only check on `/v1/reply` and `/v1/step`. Keep `server.json` private. Never paste the token in a chat.
- The reply server listens on one private address, such as your Tailscale IP. botline refuses `0.0.0.0`.
- botline refuses a webhook URL that is not `https`. The exception is `localhost`.
- The reply server accepts only answers and steps for a message that exists. It never writes to a terminal.
- A bot never triggers `s`. Only your key press does.
- botline removes escape sequences and control characters from all bot text. A bot cannot restyle the panel, end a paste or press Enter in another pane.
- The clipboard watcher skips copies that a password manager marks as concealed. `xsel` cannot list the clipboard types, so it cannot see this mark. On X11, use `xclip` if you use a password manager.
- `botline doctor` and `botline init` never print the key or the token, unless you pass `--show-token`.
- Rex restarts the panel with the resume trust rule. Rex restores the command, not the memory of the process.

## Development

```sh
scripts/agent-check.sh          # vet, lint, tests
go run ./cmd/fakebot -key k1 -mode cli -steps
```

`fakebot` is a fake bot webhook. It answers with `botline reply` and `botline step` when you use `-mode cli`. Add `fakebot` to `bots.json` with the URL `http://127.0.0.1:8787` and the key `k1`.

### Release

1. Merge your work to `main`.
2. Tag the commit: `git tag vX.Y.Z && git push origin vX.Y.Z`.
3. The `release` workflow runs GoReleaser. It builds the archives, publishes the GitHub release and updates the Homebrew cask.

## License

MIT. See [LICENSE](LICENSE).
