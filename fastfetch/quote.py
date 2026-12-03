#!/usr/bin/env python3
"""Print one random English quote for the fastfetch logo.

Called from the fastfetch config, so it has to answer fast: a batch of quotes is
fetched once per day and cached, then one of them is picked at random on every
call. The line is cut to whatever room the terminal has to the right of the
logo. When every API fails the previous batch is printed again.
"""

import datetime
import json
import os
import pathlib
import random
import sys
import urllib.request

APIS = (
    ("https://api.quotable.kurokeita.dev/api/quotes/random?limit=10",
     lambda d: [(q["content"], (q.get("author") or {}).get("name", "")) for q in d["quotes"]]),
    ("https://zenquotes.io/api/quotes",
     lambda d: [(q["q"], q["a"]) for q in d]),
)
TIMEOUT = 5
BATCH = 10              # quotes fetched per day
FRAME = 34              # columns the logo (20 + 1 padding) and key column (10) take, plus gap
DEFAULT_COLUMNS = 80
MIN_LENGTH = 24         # never cut the quote down to nothing
FALLBACK = "Keep quiet and enjoy!"
ITALIC = "\x1b[3m"
RESET = "\x1b[0m"
ANONYMOUS = {"", "unknown", "anonymous"}


def fetch() -> list[tuple[str, str]]:
    """Up to BATCH candidates, the first API that answers wins."""
    for url, parse in APIS:
        try:
            request = urllib.request.Request(url, headers={"User-Agent": "fastfetch-quote"})
            with urllib.request.urlopen(request, timeout=TIMEOUT) as response:
                quotes = [(q.strip(), a.strip()) for q, a in parse(json.load(response)) if q.strip()]
            quotes = list(dict.fromkeys(quotes))
            if quotes:
                return random.sample(quotes, min(BATCH, len(quotes)))
        except Exception:  # noqa: BLE001 - the next API (or the cache) takes over
            continue
    raise RuntimeError("every quote API failed")


def terminal_columns() -> int:
    """fastfetch captures our stdout, so fall back to COLUMNS and /dev/tty."""
    columns = os.environ.get("COLUMNS", "")
    if columns.isdigit() and int(columns) > 0:
        return int(columns)
    for stream in (sys.stdout, sys.stderr, sys.stdin):
        try:
            return os.get_terminal_size(stream.fileno()).columns
        except (OSError, ValueError):
            continue
    try:
        with open("/dev/tty") as tty:
            return os.get_terminal_size(tty.fileno()).columns
    except OSError:
        return DEFAULT_COLUMNS


def limit() -> int:
    """Characters available for the whole line right of the logo."""
    return max(MIN_LENGTH, terminal_columns() - FRAME)


def shorten(quote: str, budget: int) -> str:
    """Cut at a word boundary, not mid-word, ellipsis included in the budget."""
    if len(quote) <= budget:
        return quote
    cut = quote[: max(budget - 1, 1)].rsplit(" ", 1)[0]
    return cut.rstrip(",;:- ") + "…"


def budget(author: str, limit: int) -> int:
    """Characters the quote itself may use."""
    if author.lower() in ANONYMOUS:
        return limit - 2  # two quotation marks
    return limit - len(author) - len("“” — ")


def format_line(quote: str, author: str, limit: int) -> str:
    body = shorten(quote, max(budget(author, limit), len("…")))
    if author.lower() in ANONYMOUS:
        return f"“{body}”"
    return f"“{body}” — {author}"


def read_cache(cache: pathlib.Path) -> tuple[str, list[tuple[str, str]]]:
    """(day, quotes) of the cached batch, empty when there is none."""
    try:
        data = json.loads(cache.read_text(encoding="utf-8"))
        quotes = [(str(q), str(a)) for q, a in data["quotes"]]
        return str(data["day"]), quotes
    except Exception:  # noqa: BLE001 - a missing or broken cache is just a miss
        return "", []


def write_cache(cache: pathlib.Path, day: str, quotes: list[tuple[str, str]]) -> None:
    tmp = cache.with_suffix(".tmp")
    tmp.write_text(json.dumps({"day": day, "quotes": quotes}, ensure_ascii=False) + "\n", encoding="utf-8")
    tmp.replace(cache)


def main() -> int:
    cache = pathlib.Path(os.environ.get("XDG_CACHE_HOME", "~/.cache")).expanduser() / "fastfetch/quotes.json"
    cache.parent.mkdir(parents=True, exist_ok=True)

    today = datetime.date.today().isoformat()
    day, quotes = read_cache(cache)
    if day != today or not quotes:
        try:
            quotes = fetch()
            write_cache(cache, today, quotes)
        except Exception:  # noqa: BLE001 - offline is normal, keep the old batch
            if not quotes:
                print(ITALIC + FALLBACK + RESET)
                return 0

    print(ITALIC + format_line(*random.choice(quotes), limit()) + RESET)
    return 0


if __name__ == "__main__":
    sys.exit(main())
