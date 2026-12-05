# internal/setup (init, rex install, doctor)

- Never print the bot key or the reply token. `botline doctor` reads the files and reports modes and structure only. The token appears only with `--show-token`, once, when `init` creates `server.json`. Parse errors must not echo file content (see `describe` in `doctor.go`).
- Write `bots.json` and `server.json` with mode 600, through a temp file in the same directory. `bots.json` is renamed into place. `server.json` is linked into place, which fails when the file exists, so it is never overwritten. Do not leave a partial file.
- `init` does not rotate an existing `server.json`. A new token is the user's choice: delete the file first.
- The block in Rex `init.lua` is idempotent. Only the text between `-- botline: begin` and `-- botline: end` belongs to botline. Do not touch the rest of the file. If the user already wrote `require("botline")`, `pcall(require, "botline")` or the binding outside the block, do not repeat it. Write the require as `pcall(require, "botline")`: a failed plain `require` stops Rex from loading the rest of `init.lua`, so the user loses every binding.
- The resume trust rule must list every flag that `resumeArgs` in `cmd/botline` passes. Rex refuses a program with a flag the rule does not list. Change `ResumeFlags` and `resumeArgs` together.
- The Rex action runs the path from `BinaryPath`. Keep the stable Homebrew symlink: a versioned path breaks after `brew upgrade`.
- The Rex key notation is `ctrl+a>b`: press `ctrl+a`, then `b`. A space does not mean a sequence.
