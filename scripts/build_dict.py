#!/usr/bin/env python3
"""Build internal/dict/en.json.gz from open-learner-dict and ECDICT.

  * ECDICT (MIT, https://github.com/skywind3000/ECDICT) picks the headwords and
    gives the inflection table, the exam lists and the frequency rank, which the
    "new word" marking depends on. It is also the fallback for a headword that
    open-learner-dict does not have.
  * open-learner-dict (data CC BY-SA 4.0, https://github.com/greypapl/open-learner-dict)
    gives the senses (ordered by how common they are), the phonetic, the CEFR
    level and the bilingual examples.

    curl -LO https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv
    curl -LO https://github.com/greypapl/open-learner-dict/releases/download/v1.1.0/open-learner-dict-1.1.0-jsonl.zip
    unzip open-learner-dict-1.1.0-jsonl.zip -d open-learner-dict
    python3 scripts/build_dict.py ecdict.csv open-learner-dict/jsonl/core.jsonl

Before taking a new release, compare it with ECDICT on 200 common words:

    python3 scripts/build_dict.py ecdict.csv open-learner-dict/jsonl/core.jsonl --sample sample.md

That writes the table and does not touch en.json.gz.

The output is {"v": 3, "entries": {...}, "inflections": {...}}:
  entries      headword -> [phonetic, Chinese meaning, exam-list bits, frequency rank,
                            CEFR level, examples]
               examples is [[English, Chinese], ...], at most two
  inflections  inflected form -> headword
Exam-list bits follow internal/dict (bit 0 = 中考 ... bit 7 = GRE). The rank is
ECDICT's contemporary-corpus frequency rank (0 when it has none). The CEFR level
is "" and the examples are empty for a headword that fell back to ECDICT.
"""
import argparse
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
MAX_EXAMPLES, MAX_EXAMPLE_RUNES = 2, 140

# Register labels worth showing in front of a sense; a domain label is shown as it is.
REGISTER = {
    "offensive-strong": "冒犯",
    "offensive-mild": "冒犯",
    "slang": "俚语",
    "informal": "口语",
    "formal": "正式",
    "dated": "旧",
    "literary": "文学",
}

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


def sense_label(sense: dict) -> str:
    tags = sense.get("register") or []
    for tag in tags:
        if tag.startswith("offensive"):
            return "[" + REGISTER[tag] + "] "
    for tag in tags:
        if tag.startswith("domain:"):
            return "[" + tag[len("domain:"):] + "] "
    for tag in tags:
        if tag in REGISTER:
            return "[" + REGISTER[tag] + "] "
    return ""


def clip(text: str) -> str:
    """Cut a line to the card's width at a separator, never in the middle of a word."""
    if len(text) <= MAX_LINE_RUNES:
        return text
    cut = text[:MAX_LINE_RUNES]
    for sep in (", ", "，", "；", "; "):
        at = cut.rfind(sep)
        if at > 0:
            return cut[:at]
    return cut


def learner_meaning(entry: dict) -> str:
    lines = []
    for sense in entry["senses"]:
        zh = (sense.get("zh") or "").strip()
        if not zh:
            continue
        pos = (sense.get("pos") or "").strip()
        lines.append(clip(" ".join(filter(None, [pos, sense_label(sense) + zh]))))
    return "\n".join(lines[:MAX_LINES])


def learner_examples(entry: dict) -> list:
    """One example from each of the first senses that have one, then a second of the first."""
    per_sense = []
    for sense in entry["senses"]:
        good = [
            [e["en"].strip(), e["zh"].strip()]
            for e in sense.get("examples") or []
            if e.get("en") and e.get("zh") and len(e["en"]) <= MAX_EXAMPLE_RUNES
        ]
        if good:
            per_sense.append(good)
    picked = [group[0] for group in per_sense[:MAX_EXAMPLES]]
    if len(picked) < MAX_EXAMPLES and per_sense and len(per_sense[0]) > 1:
        picked.append(per_sense[0][1])
    return picked


def load_learner(path: str) -> dict:
    """Lowercase headword -> open-learner-dict entry. A capitalised headword is
    used only when nothing else shares its lowercase spelling."""
    found = {}
    for line in open(path, encoding="utf-8"):
        entry = json.loads(line)
        key = entry["word"].lower()
        if key in found and entry["word"] != key:
            continue
        found[key] = entry
    return found


def sample_words(entries: dict, count: int) -> list:
    """Evenly spaced common words, the commonest first: the same words every run."""
    ranked = sorted((row[3], word) for word, row in entries.items() if 0 < row[3] <= 6000)
    step = len(ranked) / count
    return [ranked[int(i * step)][1] for i in range(count)]


def han(text: str) -> set:
    return {ch for ch in text if "\u4e00" <= ch <= "\u9fff"}


def write_sample(path: str, words: list, entries: dict, ecdict: dict) -> None:
    flagged = 0
    rows = []
    for word in words:
        phonetic, text, _, rank, cefr, examples = entries[word]
        old = meaning(ecdict[word]["translation"])
        first = text.splitlines()[0] if text else ""
        shared = han(first) & han(old)
        flag = "" if cefr == "" else ("" if shared else "⚠")
        flagged += bool(flag)
        cell = lambda s: s.replace("|", "/").replace("\n", "<br>")
        example = " / ".join(f"{en} — {zh}" for en, zh in examples[:1])
        rows.append(f"| {word} | {rank} | {cell(old)} | {cell(text)} | {cefr or 'ECDICT'} | {cell(example)} | {flag} |")
    with open(path, "w", encoding="utf-8") as f:
        f.write(f"# ECDICT and open-learner-dict on {len(words)} common words\n\n")
        f.write(f"⚠ marks a first sense that shares no Chinese character with ECDICT's meaning: {flagged} of {len(words)}.\n\n")
        f.write("| word | rank | ECDICT | open-learner-dict | CEFR | example | |\n|---|---|---|---|---|---|---|\n")
        f.write("\n".join(rows) + "\n")
    print(f"{len(words)} words compared, {flagged} flagged, written to {path}")


def main(src: str, learner_src: str, sample: str = "") -> None:
    rows = list(csv.DictReader(open(src, encoding="utf-8")))
    by_word = {r["word"].lower(): r for r in rows if WORD.match(r["word"].lower())}
    learner = load_learner(learner_src)

    def rank(r) -> int:
        return int(r["frq"]) if r["frq"].isdigit() else 0

    def lemma_of(r):
        for part in r["exchange"].split("/"):
            if part.startswith("0:"):
                return part[2:].lower()
        return None

    entries, claims, from_learner = {}, {}, 0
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
        cefr, examples = "", []
        entry = learner.get(word)
        if entry and learner_meaning(entry):
            text = learner_meaning(entry)
            phonetic = entry.get("ipa_us") or entry.get("ipa_uk") or phonetic
            cefr, examples = entry.get("level") or "", learner_examples(entry)
            from_learner += 1
        entries[word] = [phonetic, text, bits, freq, cefr, examples]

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

    if sample:
        write_sample(sample, sample_words(entries, 200), entries, by_word)
        return

    out = pathlib.Path(__file__).resolve().parents[1] / "internal" / "dict" / "en.json.gz"
    for row in entries.values():
        while row and row[-1] in ("", []):
            row.pop()
    payload = json.dumps({"v": 3, "entries": entries, "inflections": inflections}, ensure_ascii=False, separators=(",", ":"))
    with gzip.GzipFile(out, "wb", compresslevel=9, mtime=0) as f:
        f.write(payload.encode())
    print(
        f"{len(entries)} headwords ({from_learner} from open-learner-dict, {len(entries) - from_learner} from ECDICT), "
        f"{len(inflections)} inflections, {out.stat().st_size / 1e6:.1f} MB gzipped"
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("ecdict", help="ecdict.csv")
    parser.add_argument("learner", help="open-learner-dict jsonl/core.jsonl")
    parser.add_argument("--sample", metavar="FILE", help="write the 200-word comparison and stop")
    args = parser.parse_args()
    main(args.ecdict, args.learner, args.sample or "")
