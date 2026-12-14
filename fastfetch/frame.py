#!/usr/bin/env python3
"""Draw fastfetch's key/value lines as a table.

fastfetch has no border for the info panel (only percentage bars have borders),
so the panel is rendered as plain lines by `panel.jsonc` and this script frames
them:

    fastfetch -c ~/.config/fastfetch/panel.jsonc --logo none | frame.py

fastfetch aligns values with a cursor-forward escape (`ESC[10G`) instead of
padding spaces, so those are expanded first. Widths are then measured on the
text with ANSI escapes stripped, and East Asian wide characters count as two
cells, so the right border stays straight.

Only the first line of a multi-line module is placed next to the logo; the rest
are printed from column 0, so every following line carries INDENT spaces to line
the box up with the column fastfetch puts the first line in.
"""

import re
import sys
import unicodedata

# Columns the logo occupies (width 20 + padding left 1, from config.jsonc) plus
# the gap before the table. 25 is also the column fastfetch itself puts module
# text in, so the table lines up with a stock layout.
INDENT = 25

ANSI = re.compile(r"\x1b\[[0-9;:]*[a-zA-Z]")
FORWARD = re.compile(r"\x1b\[(\d+)G")
FRAME = "\x1b[90m"
RESET = "\x1b[0m"
PADDING = 1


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


def main() -> None:
    indent = int(sys.argv[1]) if len(sys.argv) > 1 else INDENT
    lines = [expand_forward(line).rstrip() for line in sys.stdin.read().splitlines()]
    while lines and not ANSI.sub("", lines[-1]).strip():
        lines.pop()
    if not lines:
        return

    inner = max(cells(line) for line in lines) + PADDING * 2
    rule = "─" * inner
    lead = " " * indent

    # The first line is deliberately empty: fastfetch puts a multi-line module's
    # first line at the logo's column and every following line at column 0, so
    # letting it place anything would offset the frame by a column the script
    # cannot measure. With an empty first line the whole frame is drawn at INDENT.
    out = [""]
    out.append(lead + FRAME + "╭" + rule + "╮" + RESET)
    for line in lines:
        gap = " " * (inner - PADDING - cells(line))
        out.append(lead + FRAME + "│" + RESET + " " * PADDING + line + gap + FRAME + "│" + RESET)
    out.append(lead + FRAME + "╰" + rule + "╯" + RESET)
    print("\n".join(out))


if __name__ == "__main__":
    main()
