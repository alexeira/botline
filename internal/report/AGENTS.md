# Bot input: internal/report, clean, inbound, server

- All text from a bot enters through `internal/report`: HTTP, the CLI and the `@@bot ` line. It checks the fields and cleans the text with `internal/clean`. Never write a bot event by another path.
- Escape sequences and control bytes are removed on entry. Text from a bot can end a bracketed paste or press Enter in another session. Do not add a path that skips `clean`.
- Field limits live in `report` (ids 64 bytes, title 200). The body limit (1 MiB) lives in `server`. If you change one, update `docs/contract.md` in the same change, with the owner's approval.
- A reply or step is added only to a message that exists. An unknown id is an error and writes nothing. This is why a bot cannot create messages.
- The reply server listens on one private address and checks the token on every request, before it checks the method. Compare tokens in constant time. Never log a token or put it in an error message.
- `Secret.Reveal()` is called only in `internal/webhook` and `internal/server`. The lint rule `key-reveal-only-in-webhook` checks this. Do not work around it.
- The server serves only `reply`, `step` and `ping`. A new endpoint is a contract change.
