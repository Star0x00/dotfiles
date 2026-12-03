#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Switch wallpaper and desktop appearance on one schedule.

The schedule is SCHEDULE below and nothing else: this file is the only place the
switch times exist, which is why a single long-running unit (daynight.service,
Type=simple) replaces a systemd timer. A timer would have to repeat the times,
and with two triggers it cannot even tell the service which one fired -- a
suspend across both would then race two activations.

The work itself lives next to this file:

    wallpaper.py    awww img, one random image of ~/Pictures/wallpapers/<set>/
    appearance.py   gsettings, i.e. the color-scheme the settings portal feeds
                    to sandboxed flatpak apps

    daynight.service   Type=simple, Restart=always, started at login
    daynight.py        run the schedule (what the service does)
    daynight.py light|dark    switch now and exit
    daynight.py --plan        print the current and upcoming switches
"""

import sys
import time
from datetime import datetime, timedelta
from pathlib import Path

# The helpers are siblings, and the whole directory is symlinked into
# ~/.config/systemd/user: keep the dotfiles repo free of __pycache__.
sys.dont_write_bytecode = True

from appearance import APPEARANCE, apply_appearance  # noqa: E402 - needs the flag above
from wallpaper import apply_wallpaper  # noqa: E402

# ((hour, minute), set) -- the set names the wallpaper directory and the
# APPEARANCE entry at the same time.
SCHEDULE = [((7, 0), "light"), ((18, 0), "dark")]

# Longest sleep between wall-clock rechecks: time.sleep() counts monotonic time,
# which pauses during suspend, so the loop re-reads the clock periodically to
# notice a jump. Half a minute is the cost of a resume or a clock change: the
# switch itself is not delayed, because the last sleep before it is shortened to
# the exact remaining time.
MAX_SLEEP = 30.0

# A failed switch (no awww-daemon yet) retries fast, independent of MAX_SLEEP.
BACKOFF_MAX = 60.0

# (datetime, set name) on one day's schedule.
Event = tuple[datetime, str]


def log(message: str) -> None:
    print(message, flush=True)


def events(day: datetime) -> list[Event]:
    """The schedule's switch times on one calendar day, in order."""
    return [(day.replace(hour=h, minute=m, second=0, microsecond=0), name) for (h, m), name in sorted(SCHEDULE)]


def latest(now: datetime) -> Event:
    """The most recent switch at or before now (yesterday's last one if today's
    are all still ahead)."""
    if past := [e for e in events(now) if e[0] <= now]:
        return past[-1]
    return events(now - timedelta(days=1))[-1]


def upcoming(now: datetime) -> Event:
    """The next switch strictly after now."""
    if future := [e for e in events(now) if e[0] > now]:
        return future[0]
    return events(now + timedelta(days=1))[0]


def apply(set_name: str) -> bool:
    """Wallpaper and appearance of one set. False if either failed."""
    wallpaper_ok = apply_wallpaper(set_name)
    appearance_ok = apply_appearance(APPEARANCE.get(set_name, {}))
    return wallpaper_ok and appearance_ok


def schedule() -> None:
    """Apply the due set, then sleep until the next one.

    Applying on start covers two cases at once: a session that begins at noon
    wants the day wallpaper and light appearance immediately, and a resume that
    jumped over a switch is caught by the first loop iteration after it.
    """
    last_due: datetime | None = None
    failures = 0
    while True:
        due, set_name = latest(datetime.now())
        if due != last_due:
            if apply(set_name):
                last_due, failures = due, 0
            else:
                failures += 1
                time.sleep(min(BACKOFF_MAX, 5.0 * failures))
                continue
        when, _ = upcoming(datetime.now())
        time.sleep(max(1.0, min(MAX_SLEEP, (when - datetime.now()).total_seconds())))


def plan() -> None:
    now = datetime.now()
    due, due_set = latest(now)
    log(f"now   {now:%Y-%m-%d %H:%M:%S}")
    log(f"due   {due:%Y-%m-%d %H:%M:%S}  {due_set:<5} {APPEARANCE.get(due_set, {}).get('color-scheme', '-')}")
    when = now
    for _ in range(4):
        when, set_name = upcoming(when)
        log(f"next  {when:%Y-%m-%d %H:%M:%S}  {set_name:<5} {APPEARANCE.get(set_name, {}).get('color-scheme', '-')}")


def main() -> int:
    names = [set_name for _, set_name in SCHEDULE]
    match sys.argv[1:]:
        case []:
            schedule()
        case ["--plan"]:
            plan()
        case [set_name] if set_name in names:
            return 0 if apply(set_name) else 1
        case other:
            log(f"usage: {Path(sys.argv[0]).name} [{'|'.join(names)}|--plan]")
            log(f"unexpected arguments: {' '.join(other)}")
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
