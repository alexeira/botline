---
layer: repo
count: 1
dates: [2026-12-04]
agent: claude-code/claude-opus-5-5
rule: pending
---

# ast-grep pattern for Go with `$$$` matches nothing

**What happened:** rules with `pattern: os.WriteFile($$$ARGS)` passed `ast-grep scan` cleanly even when the code violated them.

**Cause:** in Go, a bare call pattern does not parse as a `call_expression`. The agent assumed it worked like it does in TypeScript and did not test a case that violates the rule.

**Fix:** use `context: "func t() { … }"` with `selector: call_expression` (or `var t = …` with `selector_expression`), and test each rule against a file that violates it before accepting it.
