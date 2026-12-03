#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Set the light/dark appearance of the desktop (gsettings only).

Imported by daynight.py, which owns the schedule; also runnable on its own:

    ./appearance.py dark
    ./appearance.py light

Why gsettings: `org.gnome.desktop.interface color-scheme` is what the settings
portal (org.freedesktop.portal.Settings, key org.freedesktop.appearance
color-scheme) answers from. Sandboxed flatpak apps have their own empty dconf and
read appearance only through that portal, so setting the schema key is how a
libadwaita flatpak follows the schedule without any flatpak override.
"""

import shutil
import subprocess
import sys
from pathlib import Path

APPEARANCE_SCHEMA = "org.gnome.desktop.interface"

# Per set name, the keys org.gnome.desktop.interface gets.
# icon-theme is deliberately absent: it does not follow the light/dark schedule
# (breeze vs breeze-dark was arbitrary), and writing it here overrode whatever
# nwg-look had set. The icon theme is one choice for both modes, so nwg-look owns
# it via gsettings and gtk-3.0/gtk-4.0 settings.ini, plus the flatpak override it
# exports. GTK has no environment variable for it either, so niri's environment
# block cannot take over the job.
APPEARANCE = {
    "light": {"color-scheme": "prefer-light", "gtk-theme": "adw-gtk3"},
    "dark": {"color-scheme": "prefer-dark", "gtk-theme": "adw-gtk3-dark"},
}

GSETTINGS_TIMEOUT = 30.0


def log(message: str) -> None:
    print(message, flush=True)


def apply_appearance(settings: dict[str, str]) -> bool:
    """Set the given org.gnome.desktop.interface keys. True on success."""
    if not settings:
        return True
    if not shutil.which("gsettings"):
        log("appearance: gsettings not found, skipping")
        return True

    ok = True
    for key, value in settings.items():
        try:
            subprocess.run(
                ["gsettings", "set", APPEARANCE_SCHEMA, key, value],
                check=True,
                capture_output=True,
                text=True,
                timeout=GSETTINGS_TIMEOUT,
            )
        except FileNotFoundError:
            log("appearance: gsettings not found on PATH")
            return True
        except subprocess.TimeoutExpired:
            log(f"appearance: gsettings set {key} timed out after {GSETTINGS_TIMEOUT:.0f}s")
            ok = False
        except subprocess.CalledProcessError as err:
            detail = (err.stderr or err.stdout or "").strip()
            log(f"appearance: gsettings set {key}={value} failed: {detail or err.returncode}")
            ok = False

    if ok:
        log("appearance: " + " ".join(f"{k}={v}" for k, v in settings.items()))
    return ok


if __name__ == "__main__":
    if len(sys.argv) != 2 or sys.argv[1] not in APPEARANCE:
        print(f"usage: {Path(sys.argv[0]).name} {'|'.join(APPEARANCE)}", file=sys.stderr)
        sys.exit(2)
    sys.exit(0 if apply_appearance(APPEARANCE[sys.argv[1]]) else 1)
