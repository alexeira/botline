---
layer: repo
count: 1
dates: [2026-12-04]
agent: claude-code/claude-opus-5-5
rule: pending
---

# Lint rule with a generic method pattern across the whole repo

**What happened:** `eventlog-append-only` (now `store-append-only`) used `$F.Truncate(...)` on the whole repo and flagged `bloom.Text(...).Truncate()` in the UI.

**Cause:** a method pattern does not know the receiver's type. It was written for an `*os.File` without limiting where it applies.

**Fix:** limit the rule with `files:` to the package it protects (`internal/eventlog/**`).
