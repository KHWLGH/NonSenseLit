# CLAUDE.md

Repository conventions are maintained in `AGENTS.md`:

@AGENTS.md

## Local Development Notes

- Isolate configuration and caches during manual runs using `NONSENSELIT_HOME=<temp-dir>`.
- Verify MyGo APIs against the pinned module cache via `go doc github.com/egoist/mygo/ui <Symbol>` before writing UI code.
- After UI changes, render snapshots via `ui.Tester` and visually inspect the output PNGs.
