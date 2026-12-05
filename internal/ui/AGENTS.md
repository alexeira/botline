# internal/ui

- The view is a function of the store. Rebuild it from `eventlog.Replay`. State that is not an event does not survive a Rex restart. When you add state, add its event (see `internal/store/AGENTS.md`).
- Write to the model only after `record` stores the event. If the store refuses, the panel must not show the change. A restart would lose it.
- Never write to stdout or stderr from here. The terminal belongs to Bubble Tea. Show errors with a toast or in the model.
- Bubble Tea v2 and Lip Gloss v2 are not the v1 APIs. Read the module source before you copy an example from the web.
- A UI change is not checked by `go test` alone. Run the panel in a Rex split against `go run ./cmd/fakebot -key k1 -mode cli -steps`. Take a screenshot before and after.
- Bloom is pre-1.0. Test the UI in Rex before you change its version.
