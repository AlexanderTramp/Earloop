#!/usr/bin/env python3
"""Build the optional extended ECDICT dictionary pack.

The app ships a small core dictionary (internal/dict/en.json.gz). This pack
adds the ECDICT headwords and inflections the core leaves out, for learners
who meet a proper noun, name, rare word or technical term. It has plain ECDICT
meanings: no CEFR level and no examples, which the core learner data has.

    curl -LO https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv
    python3 scripts/build_ext_dict.py ecdict.csv

The output is gzip JSON: {"v": 1, "entries": {...}, "inflections": {...}},
using the same entry tuples as internal/dict/en.json.gz. The pack is published
with the website (site/dict/) and downloaded only when the learner asks for it.
"""
import argparse
import csv
import gzip
import hashlib
import json
import pathlib
import re
import sys

LISTS = ["zk", "gk", "cet4", "cet6", "ky", "toefl", "ielts", "gre"]
WORD = re.compile(r"^[a-z][a-z'-]*[a-z]$|^[a-z]$")
MAX_LINES, MAX_LINE_RUNES = 6, 90

csv.field_size_limit(1 << 24)


def tag_bits(tag: str) -> int:
    names = tag.split()
    return sum(1 << i for i, n in enumerate(LISTS) if n in names)


def meaning(text: str) -> str:
    lines = []
    for line in text.replace("\\r", "").replace("\\n", "\n").splitlines():
        line = line.strip()
        if line:
            lines.append(line[:MAX_LINE_RUNES])
    return "\n".join(lines[:MAX_LINES])


def lemma_of(row) -> str:
    for part in row["exchange"].split("/"):
        if part.startswith("0:"):
            return part[2:].lower()
    return ""


def load_base(path: pathlib.Path):
    with gzip.open(path, "rt", encoding="utf-8") as f:
        data = json.load(f)
    return set(data.get("entries", {})), set(data.get("inflections", {}))


def main(ecdict_path: str, base_path: str, out_path: str) -> None:
    base_entries, base_forms = load_base(pathlib.Path(base_path))
    rows = list(csv.DictReader(open(ecdict_path, encoding="utf-8")))
    entries = {}
    exchanges = {}
    claims = {}

    def rank(r) -> int:
        return int(r["frq"]) if r["frq"].isdigit() else 0

    for r in rows:
        word = r["word"].lower()
        if not WORD.match(word) or word in base_entries or word in base_forms:
            continue
        lemma = lemma_of(r)
        if lemma and lemma != word:
            claims.setdefault(word, []).append(lemma)
            continue
        text = meaning(r["translation"])
        if not text:
            continue
        phonetic = r["phonetic"].replace("\u04d9", "\u0259")
        entries[word] = [phonetic, text, tag_bits(r["tag"]), rank(r)]
        exchanges[word] = r["exchange"]

    # Inflections listed by each extended headword itself (went, goes ...).
    for word, exchange in exchanges.items():
        for part in exchange.split("/"):
            kind, _, form = part.partition(":")
            form = form.lower()
            if kind in ("p", "d", "i", "3", "s", "r", "t") and form != word and WORD.match(form):
                if form not in entries and form not in base_entries and form not in base_forms:
                    claims.setdefault(form, []).append(word)

    ranks = {w: row[3] for w, row in entries.items()}

    def commonness(lemma: str) -> int:
        if lemma in ranks:
            return ranks[lemma] or sys.maxsize
        return sys.maxsize

    # A form that resolves to a base headword may still be new here only if
    # the base dictionary did not carry it; otherwise skip it.
    inflections = {}
    for form, lemmas in claims.items():
        if form in entries or form in base_entries or form in base_forms:
            continue
        candidates = [l for l in lemmas if l in entries or l in base_entries]
        if candidates:
            inflections[form] = min(candidates, key=commonness)

    for row in entries.values():
        while row and row[-1] in (0, ""):
            row.pop()
    payload = json.dumps({"v": 1, "entries": entries, "inflections": inflections},
                         ensure_ascii=False, separators=(",", ":")).encode()
    out = pathlib.Path(out_path)
    out.parent.mkdir(parents=True, exist_ok=True)
    with gzip.GzipFile(out, "wb", compresslevel=9, mtime=0) as f:
        f.write(payload)
    digest = hashlib.sha256(out.read_bytes()).hexdigest()
    print(f"{len(entries)} headwords, {len(inflections)} inflections, "
          f"{out.stat().st_size} bytes ({out.stat().st_size / 1e6:.1f} MB gzipped)")
    print(f"sha256 {digest}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ecdict", help="ecdict.csv")
    parser.add_argument("--base", default="internal/dict/en.json.gz", help="core dictionary to exclude")
    parser.add_argument("--out", default="site/dict/ecdict-ext-v1.json.gz", help="pack to write")
    args = parser.parse_args()
    main(args.ecdict, args.base, args.out)
