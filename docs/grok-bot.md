# Connect a Grok Bot

This guide shows how to connect a Grok Bot to botline. The Bot gets your message through a webhook trigger. The Bot sends its answer back to botline.

The Grok pages that this guide uses:

- [Routine triggers](https://docs.grok.com/grok-bot/routine-triggers) (webhook triggers, limits)
- [Skills, routines and automations](https://docs.grok.com/grok-bot/skills-routines-and-automations) (create and edit a routine)
- [Vault](https://docs.grok.com/grok-bot/vault) (secrets)
- [Approvals, security and privacy](https://docs.grok.com/grok-bot/approvals-security-and-privacy)
- [Cloud agent setup](https://docs.grok.com/build/agents-window/cloud-agent/setup) (secrets and Tailscale in a cloud agent)

The page [Cloud agent webhooks](https://docs.grok.com/build/agents-window/cloud-agent/api/webhooks) describes webhooks that Grok sends to you when an agent finishes. It is not the trigger that starts a run. botline needs the trigger.

## What you need

- botline installed, and Rex. See the [README](../README.md).
- A Grok Bot that can have routines.
- A way for the Bot to reach botline. Choose one:
  - Tailscale on the Bot side and on your Mac. The Bot calls the reply server by HTTP.
  - The Bot runs `botline reply` on the same machine as the panel.

## 1. Create the webhook trigger

1. Open a chat with the Bot.
2. Ask the Bot for a routine with a webhook trigger. Describe the work, for example: "Set up a routine that runs when a webhook is called. It answers the text that the webhook sends."
3. Open the routine from the Bot's routines.
4. Find the **Webhook** section of the routine. It shows three values:
   - The URL (labeled **POST to** on desktop).
   - The key.
   - The full `Authorization: Bearer <key>` header.
5. Copy the URL and the key. You can copy each with the copy control.

Each routine has limits. A routine runs at most 200 times per hour. All your routines together run at most 300 times per hour. A run over the limit fails and Grok does not retry it.

A `200` response from the webhook means the routine accepted the request. It does not mean the run finished. The answer comes later, through botline.

You can ask the Bot to narrow the trigger. Narrowing uses the request body and headers. A request that does not match does not start a run.

## 2. Add the Bot to botline

Run:

```sh
botline init
```

Enter these values when `botline init` asks:

| Question | Value |
|---|---|
| Bot id | `grok` (letters, digits, `.`, `_`, `-`) |
| Display name | the name for the panel |
| Webhook URL | the URL from the routine |
| Key | the key from the routine (hidden while you type) |

botline writes `~/.config/botline/bots.json` with mode 600. The webhook URL must use `https`.

## 3. Set up the reply server

Skip this step when the Bot runs `botline reply` on the panel machine.

A remote Bot answers with HTTP. botline needs a reply server for that.

1. At the end of `botline init`, answer yes to the question "Does the bot run on another machine". Choose your Tailscale IP, or another private IP. To do this later, run `botline serve --init --listen <ip>:7298`. It writes only `server.json` and keeps `bots.json`.
2. botline writes `~/.config/botline/server.json` with a random token. The file has mode 600. If the file exists, botline keeps it and keeps the token.
3. Open the panel. The panel starts the server when `server.json` exists. You can also run `botline serve`.

You can create the file by hand instead:

```sh
botline serve --init --listen 100.64.0.10:7298
```

Replace `100.64.0.10` with your own private address. botline refuses `0.0.0.0` and other wildcard addresses.

Each webhook message carries `reply_url`. This is the address of the reply server. The Bot reads it from the message.

## 4. Give the Bot the token

The token lets anyone who has it add answers to your panel. Treat it like a password.

- Do not paste the token in the chat.
- Do not put the token in the routine prompt.
- Give the token to the Bot as a secret. The prompt below reads it from the environment variable `BOTLINE_TOKEN`.

Grok describes three ways to give a secret:

- In a chat, the Bot shows a secure secret card. The field is masked. Choose **Save securely**. The value stays out of the transcript and the model does not see it.
- For a Team Bot, open the Bot's details, go to **Secrets**, and enter a name, a description and the value.
- For a Grok Build cloud agent, add the secret in the **Secrets** tab of the Cloud Agents dashboard. The agent gets it as an environment variable. Use a Runtime Secret, so Grok replaces the value with `[REDACTED]` in the transcript.

`botline init` does not print the token. To print a new token once, add `--show-token` when `server.json` does not exist yet. Or open `~/.config/botline/server.json` yourself. Do not print it in a shared terminal.

## 5. The routine prompt

Edit the routine and set its instruction to the text below. To edit, choose **Edit** on the routine, add the change to the message that starts with "Edit your routine:", and send it.

```text
You answer messages that come from botline.

Each run starts with a JSON body from the webhook. These fields matter:
- id: the message id. Use it in every call.
- text: the text to work on.
- note: an instruction from the user. It can be empty.
- mentions: ids of other bots that the note names.
- reply_url: the base URL of the reply server.

The token for the reply server is in the environment variable BOTLINE_TOKEN.
Never print the token. Never write it in a chat, a file or a log.

Do this:
1. Read text and note. Do the work that the note asks for. If the note is empty, summarize or answer the text.
2. For work that takes more than a few seconds, report a step before you start it:
   curl -sS -X POST "$REPLY_URL/v1/step" -H "Authorization: Bearer $BOTLINE_TOKEN" -H "Content-Type: application/json" -d '{"id":"<id>","bot":"grok","step":"p1","title":"<short title>","status":"running"}'
   Set REPLY_URL to the reply_url from the webhook body.
   When the step ends, send the same step id with status "done". Use "failed" if the step fails.
   Allowed status values: running, done, waiting, failed, queued, declined, stopped.
3. Send the final answer once:
   curl -sS -X POST "$REPLY_URL/v1/reply" -H "Authorization: Bearer $BOTLINE_TOKEN" -H "Content-Type: application/json" -d '{"id":"<id>","bot":"grok","text":"<answer>","reply_id":"r-1"}'
   Build the JSON with a tool that escapes quotes and newlines. Do not write it by hand.
4. If a call fails or times out, send it again with the same reply_id. Try up to 3 times, 5 seconds apart. A repeated reply_id shows once in the panel.
5. If a call returns 401, 404 or 400, do not retry. Tell the user in this chat what the status was. Do not show the token.
6. If reply_url is missing and botline is installed on this machine, run:
   botline reply --id <id> --bot grok --reply-id r-1 --text "<answer>"
7. If mentions is not empty, answer for each mentioned bot as well. Send one reply for each, and use that bot's id in "bot".

Rules:
- Use the same id from the webhook in every call. Never invent an id.
- Keep the answer plain text. botline removes escape codes and control characters.
- A reply is at most 1 MiB. Keep it much shorter.
- Do not send the final answer before the work is done.
```

Replace `grok` with the id that you gave in `botline init`.

If your Bot runs `botline reply` on the panel machine, remove steps that use `curl` and use the CLI form. The contract lists both: [contract.md](contract.md).

## 6. Test the connection

1. Run the check:

   ```sh
   botline doctor
   ```

   It checks Rex, the config files and their modes, the reply server, the Rex action and the clipboard backend. Fix every line that starts with `✗`. A line that starts with `!` is a warning.

2. Test the reply server from the machine where the Bot runs. Use the `reply_url` and the token:

   ```sh
   curl -sS -X POST "$REPLY_URL/v1/ping" -H "Authorization: Bearer $BOTLINE_TOKEN"
   ```

   The answer must be `{"ok":true,"app":"botline"}`. A refused connection means no panel and no `botline serve` run on that address. A `401` means the token is wrong.

3. Open the panel. Copy a short text. Press Enter in the note field. Wait for the answer in the timeline.

If the send fails, the panel shows the HTTP status. Press `r` on the message to send it again.

## What this guide does not check

The Grok documentation does not state these points. Test each one:

- The format of the request body inside the routine. The docs say the Bot "receives" the JSON body with the instruction. The prompt above assumes the Bot can read the fields by name.
- How a Bot reads a saved secret at run time. The Vault page says the Bot does not see the value. It does not say whether the value reaches commands as an environment variable. Check how your Bot exposes `BOTLINE_TOKEN`.
- Network access from the Bot. The Bot docs do not mention Tailscale. In one tested setup, a Grok Bot reached `POST /v1/ping` over plain `http` on a Tailscale IP. Your network can differ, so run the ping test above.
- Whether the network policy of your team blocks the address. Enterprise teams can restrict network access.
- The webhook URL pattern. Copy the URL from the routine. Do not build it.

If the Bot cannot reach the reply server, run the Bot on the same machine as the panel. Then use `botline reply`.
