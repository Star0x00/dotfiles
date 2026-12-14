---
name: zmx
description: "Run and control persistent terminal sessions with zmx: start long-running jobs or servers that outlive one bash call, send input to interactive programs, read a session's screen/scrollback, label and clean up sessions. Use when a command would block or time out your bash tool, when you need a long-lived PTY, or when the user should be able to attach and watch/take over."
---

# zmx: sessions that survive your tool calls

`zmx` keeps named PTYs alive across your bash calls. Each session is a real
terminal; the user can join with `zmx attach <name>` (Ctrl+\ detaches, or
`zmx detach` to drop all clients). Your bash tool blocks until its command
finishes and loses output on timeout, so anything slow (builds, test suites,
installs, deploys, dev servers, interactive REPLs/TUIs/CLIs) belongs in a zmx
session instead.

## Run things with the bundled helper

`scripts/zmx-run.sh` (in this skill's directory) wraps `zmx run` to remove its
three traps — see "Why not plain `zmx run`" below:

```sh
S=scripts/zmx-run.sh    # or the absolute path Pi gave you for this skill

$S build -- cargo build --release          # sync; prints exit code + log tail
$S build --nu 'cd app; cargo test'         # shell logic in nushell
$S web -d --nu 'cd repo; bun dev'          # background; returns at once
$S --wait web                              # blocks until the task exits
```

What it gives you:

- **argv travels as an array.** No quoting, no shell interpretation of your
  arguments, no 127 surprises.
- **Output goes to a log file** (`/tmp/zmx-<session>.log`, override with
  `--log FILE`), not the session's noisy terminal screen. You get
  `exit=<code> log=<path>` plus the last 25 lines; read the file for more.
- **The real exit code** becomes its own exit code (124 means still running
  after `--timeout S`; collect it later with `--wait`).

Options: `-d/--detach`, `--wait`, `--nu CODE`, `--log FILE`, `--err-log FILE`,
`--cwd DIR`, `--tail N` (`0` prints none), `--timeout S`. `--help` lists them.

`--wait` is idempotent: a finished task keeps its exit code, so re-running
`--wait` is safe. A dev server never exits, so never `--wait` on it; check its
log for readiness instead (`grep -q listening /tmp/zmx-web.log`). Use one
session name per concurrent job: `run` commands in a session run in sequence.

## Why not plain `zmx run`

Worth knowing if you ever call zmx directly:

- `zmx run build 'cd app && cargo build'` is wrong. Arguments are passed to
  the session shell as-is, so a quoted string becomes one command name and you
  get exit code 127.
- Args containing a single quote **hang** `zmx run` (it does not escape them;
  the shell waits for the closing quote and zmx waits for its completion
  marker). The helper avoids this by executing a generated script file.
- A session's shell is the login shell from the user database (`/bin/bash`
  here); setting `SHELL` when creating a session does not change it. Use
  `nu -c '...'` (or the helper's `--nu`) for shell logic.

## Nushell for command logic

`nu -c` takes the whole script as one argument and its exit code propagates
(`exit 5` → 5; a failing external command reports its own status). Nu is
0.117 here:

- `;` sequences steps, `|` pipes, `print (expr)` prints, `save -f file` writes
  structured data, `^cmd` forces an external binary.
- `sleep` wants a duration: `sleep 3sec`, not `sleep 3`.
- `str uppercase`, not the deprecated `str upcase`.
- `o> file`, `e> file`, `o+e> file` redirect — but with the helper you do not
  need to: it already redirects to the log.
- `nu --no-config-file -c '...'` skips config loading if it is slow or noisy.

## Reading and steering a session

```sh
zmx history web --screen            # visible screen only
zmx history web --scrollback 200    # screen + 200 rows above it
zmx history web --vt | tail -50     # plain text scrollback
zmx tail web                        # follow live output (blocks; wrap in `timeout 5`)
```

For programs that read input (prompts, TUIs, another agent process, an
interactive nu), start them with the helper in background mode and type into
them with `zmx send`. `send` writes raw bytes and appends no newline, so add
`\r`:

```sh
$S dev -d --nu 'print prompt; let x = (input); print $"got ($x)"'
printf 'bob\r' | zmx send dev
zmx send dev "$(printf '\x03')"      # Ctrl-C
$S fix -d --nu 'cd repo; claude'
printf 'continue\r' | zmx send fix
```

`zmx print <name> <text>` draws text into the display for the human watching;
the program never sees it. `zmx write <name> <file>` writes stdin to a file
through the session (useful over SSH).

## Sessions and housekeeping

```sh
zmx ls                # name, pid, clients, created, cwd, ended, exit_code, labels
zmx ls --short        # names only
zmx kill build        # kill a session (--force if it resists)
```

- After a run finishes, the session is still alive and reusable (same cwd, same
  shell state). Reuse the name; check `zmx ls --short` before creating one.
- Label sessions so both of you can find them: `zmx set dev project=api
  role=worker`, `zmx get dev [key]`, `zmx set dev project=` to unset,
  `zmx clear dev`, `zmx ls | grep project=api`.
- `zmx ls` is shared with the user. A session with `clients>0` has a human
  attached: do not send input to it or kill it. Only clean up sessions you
  created, and read the log before killing (it vanishes with the session).
- `zmx print-env <name> [key]` shows tracked environment variables (`-s` for
  shell `export` lines). `ZMX_SESSION` is injected inside a session;
  `ZMX_SESSION_PREFIX` namespaces the sessions you create.
- `attach` is for the user: from your bash tool it just blocks.

## Clean up when done

```sh
$S --wait build; zmx kill build
```
