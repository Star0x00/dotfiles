#!/usr/bin/env python3
"""Draw fastfetch's key/value lines as a table with the dot-matrix logo.

fastfetch has no border for the info panel (only percentage bars have borders),
so the panel is rendered as plain lines by `panel.jsonc` and this script frames
them next to `frieren.txt`:

    fastfetch -c ~/.config/fastfetch/panel.jsonc --logo none | frame.py

fastfetch aligns values with a cursor-forward escape (`ESC[10G`) instead of
padding spaces, so those are expanded first. Widths are then measured on the
text with ANSI escapes stripped, and East Asian wide characters count as two
cells, so the right border stays straight.
"""

import re
import sys
import unicodedata
from pathlib import Path

ANSI = re.compile(r"\x1b\[[0-9;:]*[a-zA-Z]")
FORWARD = re.compile(r"\x1b\[(\d+)G")
COLOR_VAR = re.compile(r"\$([1-9])")
FRAME = "\x1b[90m"
RESET = "\x1b[0m"
PADDING = 1
GAP = 2
LOGO_TOP = 1
LOGO_COLORS = {
    "1": "#ccccff",
    "2": "#c6d2ff",
    "3": "#c1d7ff",
    "4": "#bedcff",
    "5": "#bde0fe",
}


def cells(text: str) -> int:
    width = 0
    for char in ANSI.sub("", FORWARD.sub("", text)):
        if unicodedata.combining(char):
            continue
        width += 2 if unicodedata.east_asian_width(char) in ("W", "F") else 1
    return width


def expand_forward(text: str) -> str:
    """Replace ESC[<n>G with the spaces it jumps over."""
    out = []
    width = 0
    position = 0
    for match in FORWARD.finditer(text):
        chunk = text[position:match.start()]
        out.append(chunk)
        width += cells(chunk)
        target = int(match.group(1)) - 1
        if target > width:
            out.append(" " * (target - width))
            width = target
        position = match.end()
    out.append(text[position:])
    return "".join(out)


def logo_lines() -> list[str]:
    def color(match: re.Match[str]) -> str:
        hex_color = LOGO_COLORS[match.group(1)].lstrip("#")
        r, g, b = (int(hex_color[i:i + 2], 16) for i in (0, 2, 4))
        return f"\x1b[1m\x1b[38;2;{r};{g};{b}m"

    raw = Path(__file__).with_name("frieren.txt").read_text().splitlines()
    return [COLOR_VAR.sub(color, line) + RESET for line in raw]


def table_lines(lines: list[str]) -> list[str]:
    inner = max(cells(line) for line in lines) + PADDING * 2
    rule = "─" * inner
    rows = [FRAME + "╭" + rule + "╮" + RESET]
    for line in lines:
        gap = " " * (inner - PADDING - cells(line))
        rows.append(FRAME + "│" + RESET + " " * PADDING + line + gap + FRAME + "│" + RESET)
    rows.append(FRAME + "╰" + rule + "╯" + RESET)
    return rows


def main() -> None:
    lines = [expand_forward(line).rstrip() for line in sys.stdin.read().splitlines()]
    while lines and not ANSI.sub("", lines[-1]).strip():
        lines.pop()
    if not lines:
        return

    table = table_lines(lines)
    logo = logo_lines()
    logo_width = max(cells(line) for line in logo)
    left_width = 1 + logo_width + GAP

    for row in range(max(len(table), len(logo) + LOGO_TOP)):
        index = row - LOGO_TOP
        if 0 <= index < len(logo):
            left = " " + logo[index] + " " * (logo_width - cells(logo[index]) + GAP)
        else:
            left = " " * left_width
        right = table[row] if row < len(table) else ""
        print(left + right)


if __name__ == "__main__":
    main()
