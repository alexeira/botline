# internal/handoff (the `s` key)

- Only the user starts a handoff, with the `s` key on a message. A bot, a timer or a reply never starts one.
- Send the thread as one clean bracketed paste, then one Enter after a short delay. Clean the text first (`clean.Text`). A bot's text must not end the paste or add an Enter.
- Before you send, ask Rex for Program Status (OSC 7501) of the target block. Send nothing if no program reports an app. In a plain shell the Enter would run the bot's text as a command.
- Do not add a list of agent names. Any agent that reports Program Status can receive a thread. Claude Code, Antigravity, Pi, OpenCode and Grok CLI do.
- Keep `MaxText`. A bigger thread fails with a message that tells the user to copy it with `c`.
- The target block is the pane the panel was opened from (`--target`). Do not guess another one.
