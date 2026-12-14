#!/usr/bin/env bash
# zmx-run.sh - run a command in a zmx session, get a clean log and the real exit code.
set -uo pipefail

prog=${0##*/}

usage() {
  cat <<EOF
usage: $prog <session> [options] -- <program> [args...]
       $prog <session> [options] --nu '<nushell code>'
       $prog --wait <session> [options]

Runs <program> inside the zmx session <session> (creating it if needed).
Arguments are handed to the session as an argv array through a generated
script, so the session shell never re-quotes them, and combined output goes
to a log file instead of the session's noisy terminal screen.

run options:
  -d, --detach         start and return; collect later with --wait
      --nu CODE        run CODE with nushell (nu -c '<CODE>') instead
      --log FILE       log file (default /tmp/zmx-<session>.log)
      --err-log FILE   send stderr to FILE instead of into the log
      --cwd DIR        run in DIR
      --tail N         log lines printed when done (default 25, 0 = none)
      --timeout S      give up waiting after S seconds; report still running

collect options:
      --wait           wait for the session's task, print its log tail,
                       return the task's exit code (0/1/... or 124 on timeout)
  -h, --help           show this text

examples:
  $prog build -- cargo build --release
  $prog build --nu 'cd app; cargo test'
  $prog web -d --nu 'cd repo; bun dev'
  $prog --wait web
EOF
}

die() { echo "$prog: $*" >&2; exit 2; }

name=""
detach=0
wait_mode=0
nu_mode=0
nu_code=""
log=""
err_log=""
cwd=""
tail_lines=25
timeout_s=""
argv=()

while (($# > 0)); do
  case $1 in
    -h|--help) usage; exit 0 ;;
    -d|--detach) detach=1; shift ;;
    --wait) wait_mode=1; shift ;;
    --nu) (($# >= 2)) || die "--nu needs code"; nu_mode=1; nu_code=$2; shift 2 ;;
    --log) (($# >= 2)) || die "--log needs a path"; log=$2; shift 2 ;;
    --err-log) (($# >= 2)) || die "--err-log needs a path"; err_log=$2; shift 2 ;;
    --cwd) (($# >= 2)) || die "--cwd needs a directory"; cwd=$2; shift 2 ;;
    --tail) (($# >= 2)) || die "--tail needs a count"; tail_lines=$2; shift 2 ;;
    --timeout) (($# >= 2)) || die "--timeout needs seconds"; timeout_s=$2; shift 2 ;;
    --) shift; argv=("$@"); break ;;
    -*) die "unknown option $1" ;;
    *) [[ -z $name ]] || die "unexpected argument '$1' (put the command after --)"
       name=$1; shift ;;
  esac
done

[[ -n $name ]] || die "session name is required"
[[ $tail_lines =~ ^[0-9]+$ ]] || die "--tail needs a number"
[[ -z $timeout_s || $timeout_s =~ ^[0-9]+$ ]] || die "--timeout needs seconds"

abs_path() { case $1 in /*) echo "$1" ;; *) echo "$PWD/$1" ;; esac; }
log=$(abs_path "${log:-/tmp/zmx-$name.log}")
[[ -n $err_log ]] && err_log=$(abs_path "$err_log")

show_log() {
  ((tail_lines > 0)) || return 0
  if [[ -s $log ]]; then
    echo "--- last $tail_lines lines of $log ---"
    tail -n "$tail_lines" "$log"
  else
    echo "--- $log is empty ---"
  fi
}

with_timeout() {
  if [[ -n $timeout_s ]]; then timeout "$timeout_s" "$@"; else "$@"; fi
}

if ((wait_mode)); then
  out=$(with_timeout zmx wait "$name" 2>&1)
  rc=$?
  if ((rc == 124)); then
    echo "still running session=$name log=$log"
    exit 124
  fi
  echo "exit=$rc log=$log"
  if [[ ! -s $log ]]; then
    echo "--- no log output from zmx ---"
    tail -n 5 <<<"$out"
  else
    show_log
  fi
  exit "$rc"
fi

if ((nu_mode)); then
  cmd=(nu -c "$nu_code")
else
  ((${#argv[@]} > 0)) || die "nothing to run (give a program after -- or use --nu CODE)"
  cmd=("${argv[@]}")
fi

# The generated script carries the real argv with %q quoting, so nothing that
# zmx re-quotes ever contains a quote or a space. It removes itself on start.
runner=$(mktemp "${TMPDIR:-/tmp}/zmx-$name.XXXXXX")
outfile=$(mktemp "${TMPDIR:-/tmp}/zmx-out.XXXXXX")
# The runner deletes itself once the session starts it, so a detached run still
# has its script after this process exits.
cleanup() { rm -f "$outfile"; }
trap cleanup EXIT

{
  echo '#!/usr/bin/env bash'
  echo 'rm -f "$0"'
  [[ -n $cwd ]] && printf 'cd %q || exit 1\n' "$cwd"
  printf 'exec'
  printf ' %q' "${cmd[@]}"
  if [[ -n $err_log ]]; then
    printf ' >%q 2>%q\n' "$log" "$err_log"
  else
    printf ' >%q 2>&1\n' "$log"
  fi
} >"$runner"
chmod 755 "$runner"
: >"$log"
[[ -n $err_log ]] && : >"$err_log"

run_flags=()
((detach)) && run_flags=(-d)
with_timeout zmx run "$name" "${run_flags[@]}" bash "$runner" >"$outfile" 2>&1
rc=$?

if ((detach)); then
  if ((rc != 0)); then
    rm -f "$runner"
    echo "could not start a command in session=$name"
    tail -n 5 "$outfile"
    exit "$rc"
  fi
  echo "started session=$name log=$log"
  echo "collect: $prog --wait $name --log $log"
  exit 0
fi

if ((rc == 124)); then
  rm -f "$runner"
  echo "still running session=$name log=$log"
  echo "collect: $prog --wait $name --log $log"
  exit 124
fi

if grep -q 'ZMX_TASK_COMPLETED' "$outfile"; then
  echo "exit=$rc log=$log"
  show_log
else
  echo "exit=$rc (zmx did not report completion) log=$log"
  tail -n 5 "$outfile"
  show_log
fi
exit "$rc"
