#!/usr/bin/env python3
"""Build internal/dict/en.json.gz from ECDICT (MIT, https://github.com/skywind3000/ECDICT).

    curl -LO https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv
    python3 scripts/build_dict.py ecdict.csv

The output is {"v": 2, "entries": {...}, "inflections": {...}}:
  entries      headword -> [phonetic, Chinese meaning, exam-list bits, frequency rank]
  inflections  inflected form -> headword
Exam-list bits follow internal/dict (bit 0 = 中考 ... bit 7 = GRE). The rank is
ECDICT's contemporary-corpus frequency rank (0 when it has none).
"""
import csv
import gzip
import json
import pathlib
import re
import sys

LISTS = ["zk", "gk", "cet4", "cet6", "ky", "toefl", "ielts", "gre"]
WORD = re.compile(r"^[a-z][a-z'-]*[a-z]$|^[a-z]$")
# Untagged words are kept only when they are at least this common.
KEEP_RANK = 40000
# A card has room for this much.
MAX_LINES, MAX_LINE_RUNES = 6, 90

csv.field_size_limit(1 << 24)


def tag_bits(tag: str) -> int:
    names = tag.split()
    return sum(1 << i for i, n in enumerate(LISTS) if n in names)


# Lines that only say "this is an inflected form of another word".
FORM_NOTE = re.compile(r"的(过去式|过去分词|现在分词|复数|第三人称单数|比较级|最高级)")


def meaning(text: str) -> str:
    lines = []
    for line in text.replace("\\r", "").replace("\\n", "\n").splitlines():
        line = line.strip()
        if line:
            lines.append(line[:MAX_LINE_RUNES])
    useful = [l for l in lines if not FORM_NOTE.search(l)]
    return "\n".join((useful or lines)[:MAX_LINES])


def main(src: str) -> None:
    rows = list(csv.DictReader(open(src, encoding="utf-8")))
    by_word = {r["word"].lower(): r for r in rows if WORD.match(r["word"].lower())}

    def rank(r) -> int:
        return int(r["frq"]) if r["frq"].isdigit() else 0

    def lemma_of(r):
        for part in r["exchange"].split("/"):
            if part.startswith("0:"):
                return part[2:].lower()
        return None

    entries, claims = {}, {}
    for word, r in by_word.items():
        lemma = lemma_of(r)
        if lemma and lemma != word and lemma in by_word:
            claims.setdefault(word, []).append(lemma)  # "emerging" is a form of "emerge"
            continue
        bits, freq = tag_bits(r["tag"]), rank(r)
        text = meaning(r["translation"])
        if not text or not (bits or 0 < freq <= KEEP_RANK):
            continue
        phonetic = r["phonetic"].replace("\u04d9", "\u0259")  # ECDICT spells schwa with a Cyrillic letter
        entries[word] = [phonetic, text, bits, freq]

    # The forms a headword lists for itself (went, goes, going ...).
    for word, row in list(entries.items()):
        for part in by_word[word]["exchange"].split("/"):
            kind, _, form = part.partition(":")
            form = form.lower()
            if kind in ("p", "d", "i", "3", "s", "r", "t") and form != word and form not in entries and WORD.match(form):
                claims.setdefault(form, []).append(word)

    # Two headwords can claim one form: ECDICT says "does" is a form of the
    # deer "doe" as well as of "do". The more frequent headword wins; on a tie
    # the first claim stays.
    def commonness(lemma: str) -> int:
        return entries[lemma][3] or sys.maxsize

    inflections = {}
    for form, lemmas in claims.items():
        candidates = [l for l in lemmas if l in entries]
        if candidates and form not in entries:
            inflections[form] = min(candidates, key=commonness)

    out = pathlib.Path(__file__).resolve().parents[1] / "internal" / "dict" / "en.json.gz"
    payload = json.dumps({"v": 2, "entries": entries, "inflections": inflections}, ensure_ascii=False, separators=(",", ":"))
    with gzip.GzipFile(out, "wb", compresslevel=9, mtime=0) as f:
        f.write(payload.encode())
    print(f"{len(entries)} headwords, {len(inflections)} inflections, {out.stat().st_size / 1e6:.1f} MB gzipped")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(sys.argv[1])
