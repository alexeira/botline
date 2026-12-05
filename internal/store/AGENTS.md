# internal/store and internal/eventlog

- The store is append-only. Write new facts as new events. Never update or delete a row. The lint rule `store-append-only` checks SQL words, but it cannot check intent.
- The view comes only from events. When you add state, add an event kind to `eventlog` and handle it in `Replay`. State that has no event is lost at the next restart.
- Old events stay readable. Do not rename a kind or a JSON field of an event. A panel replays events from months ago. Add a new field or a new kind instead.
- Many processes write to `events.db` (the panel, `botline reply`, the reply server). Keep one connection per process and the busy timeout. Do not hold a transaction while you wait for something else.
- A message id belongs to one panel. A reply for an id that is not in the store is an error, not a new message.
