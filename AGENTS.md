# botline: what no tool checks

botline is a Go terminal app (Bubble Tea v2, Lip Gloss v2, Bubbles, Bloom). It runs in a Rex split. It sends text to a bot webhook and shows the answers. Grok Bot is the first target. Any bot that follows `docs/contract.md` works.

This file keeps only the rules that no linter or test checks. The rest is in the code, the tests and `lint/rules/`.

## Rules for the whole repo

- A `2xx` from the webhook means accepted, not answered. The answer comes later, through the store (`botline reply`, `POST /v1/reply`) or, in the legacy mode, as a terminal line with the prefix `@@bot `. Do not look for it in the HTTP response.
- `docs/contract.md` is the contract with the bot side. A change to it is the owner's decision, not the agent's. Ask first.
- A bot never gets `rex send`. The panel reads the store every 300 ms. A remote bot uses `POST /v1/reply` and `/v1/step` with the token. A local bot uses `botline reply` and `botline step`.
- Program Resume (`View.ProgramResume` in Bubble Tea) restarts the command. It does not restore memory. The last view sets it to `nil` when the user quits on purpose.
- Bloom (`bloomfx.dev/bloom`) is pre-1.0. Do not raise its version before you test the UI in Rex.
- The key of a bot and the reply token are secrets. Never print them, log them, put them in a test fixture, or paste them in a doc. Use `example.invalid` for URLs and made-up values for keys.

## Scoped rules

Read the file for the directory before you edit there.

- `internal/ui/`: the panel.
- `internal/report/AGENTS.md`: bot input. It covers `report`, `clean`, `inbound` and `server`.
- `internal/handoff/`: the `s` key.
- `internal/setup/`: `botline init`, `botline rex install`, `botline doctor`.
- `internal/store/AGENTS.md`: the event store. It covers `store` and `eventlog`.

## Checks

`scripts/agent-check.sh` runs `go vet`, `ast-grep scan` (rules in `lint/rules/`), `go test ./...` and the check of the mistakes registry. CI runs it.

## Mistakes registry

Every agent and subagent records its mistakes in `docs/agents/mistakes/`, one file per mistake. A mistake is anything that someone had to correct.

1. Look for a similar one: `grep -ril "<keyword>" docs/agents/mistakes/`.
2. If one exists, add 1 to `count`, add the date to `dates` and, if it helps, one line with the new context.
3. If not, copy `docs/agents/mistakes/_template.md` to `docs/agents/mistakes/<layer>-<slug>.md` and fill it in. The frontmatter has `layer`, `count`, `dates`, `agent` and `rule`.
4. `rule` is `pending`, `dismissed: <reason>`, or the path of the lint rule that blocks the mistake. When `count` is 2 or more, `pending` is not allowed. `scripts/agent-check.sh` fails until you decide.

A repeated mistake is prevented by a lint rule, never only by this file. When a convention in this file becomes a rule, delete it from this file.
