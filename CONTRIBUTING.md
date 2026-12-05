# Contributing to botline

Thank you for your help. This page tells you how to make a change and send it.

## Before you start

- For a bug, open an issue with the bug form first.
- For a new feature, open an issue with the feature form. Wait for a reply before you write code.
- A change to the bot contract (`docs/contract.md`) breaks bots. Discuss it in an issue first. The owner decides.

## Requirements

- Go 1.27 or later.
- [ast-grep](https://ast-grep.github.io/) for the lint rules in `lint/rules/`.
- [Rex](https://www.superlogical.com/rex) to test the panel.

## Make a change

1. Fork the repo and make a branch from `main`.
2. Make one change for each pull request.
3. Add a test that fails before your change and passes after it.
4. Run the checks:

   ```sh
   scripts/agent-check.sh
   ```

   This script runs `gofmt`, `go vet`, the lint rules, the tests and the mistakes registry check. It must exit with 0.

5. For a UI change, run the panel in a Rex split against the fake bot. Add screenshots before and after the change to the pull request.

   ```sh
   go run ./cmd/fakebot -key k1 -mode cli -steps
   ```

   The README tells you how to add `fakebot` to `bots.json`.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): summary`. Examples:

- `fix(server): refuse a reply with an empty text`
- `feat(setup): add a --key flag to rex install`
- `docs: explain the reply server token`

Keep the subject at 72 characters or fewer.

## Pull requests

- Open the pull request against `main`. The template tells you what to write.
- CI must pass: `test (ubuntu-latest)`, `test (macos-latest)` and `agent-check`.
- The code owner must approve the pull request.
- We merge with squash or rebase. `main` has a linear history.

## Rules for the code

- `AGENTS.md` files tell you the rules that no tool checks. Read the root file and the file in the package you change.
- All bot text enters through `internal/report`. Do not add another path.
- New state needs a new event in the event store. The view comes only from the store.
- Write comments only for a reason that the code cannot show.

## Secrets

- Do not put a key, a token or a private address in code, tests, logs or issues.
- Use fake values in tests, such as `k1` and `100.64.0.7`.
- To report a security problem, do not open a public issue. Use [private vulnerability reporting](https://github.com/alexeira/botline/security/advisories/new).

## License

By contributing, you agree that your work uses the [MIT License](LICENSE).
