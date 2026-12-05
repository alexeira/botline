# Contract with bots

This page defines how botline and a bot exchange messages. It has three parts:

1. [Send](#send-botline-to-bot): botline posts a message to the bot webhook.
2. [Reply](#reply-bot-to-botline): the bot answers, later.
3. [Steps](#steps-bot-to-botline): the bot shows its progress.

For a setup guide, see [grok-bot.md](grok-bot.md).

## Send (botline to bot)

botline sends `POST <webhook_url>` with these headers:

- `Authorization: Bearer <key>`
- `Content-Type: application/json`

The body looks like this:

```json
{
  "id": "m-20261205T120000-1a2b3c4d",
  "bot": "grok",
  "text": "the copied text",
  "note": "send this to @reviewer",
  "mentions": ["reviewer"],
  "origin": {"host": "my-mac", "session": "s-1", "block": "block:abc"},
  "reply_url": "http://100.64.0.10:7298"
}
```

| Field | Meaning |
|---|---|
| `id` | Identifies the message. The reply returns it. |
| `bot` | The bot that has the webhook. You do not choose it. You mention other bots with `@` in the note. |
| `text` | The text you copied. |
| `note` | Your note. It can be empty. |
| `mentions` | The ids of the bots that you mention in the note. |
| `origin.host` | The Tailscale name of the Rex server when Rex reports one. Otherwise, the local host name. |
| `origin.session` | The Rex session of the panel. |
| `origin.block` | The Rex block of the panel. |
| `reply_url` | The base URL of the reply server. botline omits it when no reply server is configured. |

Rules:

- The bot receives `mentions`. botline does not route by them. The bot decides what to do.
- A `2xx` status means accepted, not answered. The answer can take minutes.
- Any other status means the send failed. The panel shows the failure. Press `r` to send again with the same `id`.
- The key goes only in the `Authorization` header. botline refuses a webhook URL that is not `https`. The exception is `localhost`.
- botline waits 15 seconds for the webhook to respond.

## Bot list (`bots.json`)

`~/.config/botline/bots.json` is a JSON array. The file must have mode 600.

```json
[
  {"id": "grok", "name": "Grok", "color": "#99FFE4", "webhook_url": "https://example.invalid/hook", "key": "<key>"},
  {"id": "reviewer", "name": "Reviewer", "via": "grok"}
]
```

| Field | Meaning |
|---|---|
| `id` | Required. Unique. The bot uses it in `--bot` and `"bot"`. |
| `name` | The name in the panel and in `@` mentions. The default is `id`. |
| `color` | Optional. A hex color. botline picks a free color when you omit it. |
| `webhook_url` | Required when `via` is not set. |
| `key` | Required when `via` is not set. |
| `via` | The `id` of a bot that has a webhook. The bot is reached through that bot. You mention it with `@`. |

The first bot without `via` receives every message.

## Reply (bot to botline)

### CLI (preferred when the bot runs on the panel machine)

The bot does not need Rex or a network:

```sh
botline reply --id m-... --bot reviewer --text "..."     # or pipe the text on stdin
botline reply --id m-... --bot reviewer --reply-id r-1 --text "..."
botline step  --id m-... --bot reviewer --step p1 --title "searching the repo" --status running
botline step  --id m-... --bot reviewer --step p1 --status done
```

- `--status` is one of: `running`, `done`, `waiting`, `failed`, `queued`, `declined`, `stopped`.
- Both commands add to a message that exists. An unknown `--id` fails and writes nothing.
- Both commands take `--state DIR`. The default is `~/.local/state/botline`.

### HTTP (a bot on another machine)

`botline serve --init --listen <private-or-Tailscale-IP>:7298` writes `~/.config/botline/server.json` with a token. `botline init` can do this for you. An open panel serves HTTP on that address. `botline serve` does the same without a panel. The send payload carries `reply_url`.

```sh
curl -X POST "$REPLY_URL/v1/reply" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"id":"m-...","bot":"grok","text":"...","reply_id":"r-1"}'

curl -X POST "$REPLY_URL/v1/step" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"id":"m-...","bot":"reviewer","step":"p1","title":"...","status":"running"}'
```

| Endpoint | Body fields |
|---|---|
| `POST /v1/reply` | `id`, `bot`, `text`, `reply_id` (optional) |
| `POST /v1/step` | `id`, `bot`, `step`, `status`, `title` (optional after the first call) |
| `POST /v1/ping` | none |

Every endpoint needs `Authorization: Bearer <token>` and the `POST` method.

| Status | Meaning |
|---|---|
| `200` `{"ok":true}` | Accepted. |
| `400` | The data is not valid, or the body has an unknown field. |
| `401` | The token is missing or wrong. |
| `404` | The `id` is unknown. |
| `405` | The method is not `POST`. |
| `413` | The body is over 1 MiB. |
| `500` | botline could not write the event. |
| `503` | The server has no token. |

Rules:

- The server accepts only `reply` and `step` for a message that exists. It never writes to a terminal.
- `reply_id` is optional. When a request fails, send it again with the same `reply_id`. The panel shows that answer once. Without `reply_id`, a retry shows twice.
- The server runs while a panel is open or `botline serve` runs. Without a listener, the connection is refused. Try again later with the same `reply_id`.
- `POST /v1/ping` with the token returns `{"ok":true,"app":"botline"}`. Use it to test the connection.
- `id`, `bot`, `step` and `reply_id` are at most 64 bytes. `title` is at most 200 bytes. The text is limited only by the 1 MiB body.
- botline removes control bytes and escape sequences from all text. Newlines and tabs stay.
- The reply server listens on one address. It refuses a wildcard such as `0.0.0.0`.

### Legacy: `rex send` (gives the bot full control of the terminal)

Use this form only when no other form works. The bot sends one line to the panel block. The line starts with the fixed prefix `@@bot ` and continues with JSON.

Answer:

```json
{"id": "m-...", "bot": "<bot id>", "text": "...", "reply_id": "r-1"}
```

The fields `id`, `bot` and `text` are required. `reply_id` is optional. The panel honors `reply_id` here too: a repeated `reply_id` shows once.

Send it as a bracketed paste, so it arrives whole:

```sh
rex send -b "$BLOCK" $'\e[200~@@bot {"id":"m-1","bot":"grok","text":"hello"}\e[201~'
```

You can also type it and end it with Enter (`$'...\r'`). The JSON must not contain newlines.

An answer with an `id` that the panel does not know is stored as an orphan. The panel does not show it.

## Steps (bot to botline)

A bot can show what it does before it answers. The bot sends step lines. The CLI and HTTP forms are in [Reply](#reply-bot-to-botline). The legacy form uses the same prefix and the same block:

```json
{"id": "m-...", "bot": "reviewer", "step": "p1", "title": "searching the repo", "status": "running"}
{"id": "m-...", "bot": "reviewer", "step": "p1", "status": "done"}
```

- `step` identifies the step for that bot. A line with the same `step` updates it.
- `status` is one of: `running`, `done`, `waiting` (the step needs your OK), `failed`, `queued`, `declined`, `stopped`.
- `title` is needed only the first time.
- The final answer is still `{"id","bot","text"}`. Each bot that answers gets its own row in the timeline.
