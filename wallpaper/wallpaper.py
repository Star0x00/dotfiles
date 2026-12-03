#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Put a random image of a wallpaper set on the wallpapers (awww only).

Imported by daynight.py, which owns the schedule; also runnable on its own:

    ./wallpaper.py light
    ./wallpaper.py dark

A set is a directory under ~/Pictures/wallpapers.
"""

import random
import subprocess
import sys
import time
from pathlib import Path

WALLPAPERS = Path.home() / "Pictures" / "wallpapers"
EXTENSIONS = {".png", ".jpg", ".jpeg", ".webp", ".gif"}

# Give up on a stuck `awww img` instead of blocking the caller on it forever.
AWWW_TIMEOUT = 60.0


def log(message: str) -> None:
    print(message, flush=True)


def images(set_name: str) -> list[Path]:
    directory = WALLPAPERS / set_name
    if not directory.is_dir():
        return []
    return sorted(p for p in directory.iterdir() if p.is_file() and p.suffix.lower() in EXTENSIONS)


def apply_wallpaper(set_name: str) -> bool:
    """Put a random image of the set on the wallpapers. True on success."""
    if not (found := images(set_name)):
        log(f"wallpaper: no images in {WALLPAPERS / set_name}")
        return False

    image = random.choice(found)
    try:
        subprocess.run(
            ["awww", "img", str(image)],
            check=True,
            capture_output=True,
            text=True,
            timeout=AWWW_TIMEOUT,
        )
    except FileNotFoundError:
        log("wallpaper: awww not found on PATH")
        return False
    except subprocess.TimeoutExpired:
        log(f"wallpaper: awww img timed out after {AWWW_TIMEOUT:.0f}s")
        return False
    except subprocess.CalledProcessError as err:
        # Most likely the daemon is not up yet (niri starts it at login).
        log(f"wallpaper: awww img failed: {(err.stderr or err.stdout).strip()}")
        return False

    log(f"wallpaper: {set_name} -> {image.name}")
    return True


if __name__ == "__main__":
    if len(sys.argv) != 2:
        print(f"usage: {Path(sys.argv[0]).name} <set>", file=sys.stderr)
        sys.exit(2)
    sys.exit(0 if apply_wallpaper(sys.argv[1]) else 1)
