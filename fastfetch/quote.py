#!/usr/bin/env python3
"""Print one random English quote for the fastfetch logo.

Called from the fastfetch config, so it has to answer fast: the fetched line is
cached for TTL seconds and reused, otherwise the network call (and the rate
limit that comes with it) would happen on every shell prompt. When every API
fails the previous quote is printed again.
"""

import json
import os
import pathlib
import sys
import time
import urllib.request

APIS = (
    ("https://api.quotable.kurokeita.dev/api/quotes/random?limit=10",
     lambda d: [(q["content"], (q.get("author") or {}).get("name", "")) for q in d["quotes"]]),
    ("https://zenquotes.io/api/random",
     lambda d: [(d[0]["q"], d[0]["a"])]),
)
TIMEOUT = 5
TTL = 20 * 60           # seconds before the cached quote is refreshed
MAX_LENGTH = 64         # whole line next to the logo, author included
FALLBACK = "Keep quiet and enjoy!"
ITALIC = "\x1b[3m"
RESET = "\x1b[0m"
ANONYMOUS = {"", "unknown", "anonymous"}


def fetch() -> list[tuple[str, str]]:
    """Candidates, shortest first API that answers wins."""
    for url, parse in APIS:
        try:
            request = urllib.request.Request(url, headers={"User-Agent": "fastfetch-quote"})
            with urllib.request.urlopen(request, timeout=TIMEOUT) as response:
                quotes = [(q.strip(), a.strip()) for q, a in parse(json.load(response)) if q.strip()]
            if quotes:
                return quotes
        except Exception:  # noqa: BLE001 - the next API (or the cache) takes over
            continue
    raise RuntimeError("every quote API failed")


def shorten(quote: str, budget: int) -> str:
    """Cut at a word boundary, not mid-word."""
    if len(quote) <= budget:
        return quote
    cut = quote[:budget].rsplit(" ", 1)[0]
    return cut.rstrip(",;:- ") + "…"


def budget(author: str) -> int:
    """Characters the quote itself may use."""
    if author.lower() in ANONYMOUS:
        return MAX_LENGTH - 2  # two quotation marks
    return MAX_LENGTH - len(author) - len("“” — ")


def format_line(quote: str, author: str) -> str:
    body = shorten(quote, budget(author))
    if author.lower() in ANONYMOUS:
        return f"“{body}”"
    return f"“{body}” — {author}"


def main() -> int:
    cache = pathlib.Path(os.environ.get("XDG_CACHE_HOME", "~/.cache")).expanduser() / "fastfetch/quote"
    cache.parent.mkdir(parents=True, exist_ok=True)

    fresh = cache.exists() and time.time() - cache.stat().st_mtime < TTL
    if fresh:
        print(ITALIC + cache.read_text(encoding="utf-8").rstrip("\n") + RESET)
        return 0

    try:
        quotes = fetch()
        fitting = [q for q in quotes if len(q[0]) <= budget(q[1])]
        line = format_line(*(fitting[0] if fitting else min(quotes, key=lambda q: len(q[0]))))
    except Exception:  # noqa: BLE001 - offline is normal, keep the old line
        line = cache.read_text(encoding="utf-8").rstrip("\n") if cache.exists() else FALLBACK
        print(ITALIC + line + RESET)
        return 0

    tmp = cache.with_suffix(".tmp")
    tmp.write_text(line + "\n", encoding="utf-8")
    tmp.replace(cache)
    print(ITALIC + line + RESET)
    return 0


if __name__ == "__main__":
    sys.exit(main())
