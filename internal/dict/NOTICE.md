# Dictionary data

`en.json.gz` is built by `scripts/build_dict.py` from two sources. The optional
`site/dict/ecdict-ext-v1.json.gz` extended pack is built from the same ECDICT
release by `scripts/build_ext_dict.py`; it adds headwords and inflections that
the core leaves out, with ECDICT's pronunciations, meanings, exam lists and
frequency only (no CEFR level or examples).

| Source | Used for | Licence |
|---|---|---|
| [open-learner-dict](https://github.com/greypapl/open-learner-dict) v1.1.0 | senses ordered by how common they are, US phonetic, CEFR level, bilingual examples | CC BY-SA 4.0 ([LICENSE.open-learner-dict](LICENSE.open-learner-dict)) |
| [ECDICT](https://github.com/skywind3000/ECDICT) | headwords, inflections, exam lists, frequency rank, and the meaning of a headword open-learner-dict does not have | MIT ([LICENSE.ecdict](LICENSE.ecdict)) |

`en.json.gz` is an adaptation of the CC BY-SA 4.0 data and is distributed under
CC BY-SA 4.0. The changes are listed in LICENSE.open-learner-dict.

To rebuild:

    curl -LO https://raw.githubusercontent.com/skywind3000/ECDICT/master/ecdict.csv
    curl -LO https://github.com/greypapl/open-learner-dict/releases/download/v1.1.0/open-learner-dict-1.1.0-jsonl.zip
    unzip open-learner-dict-1.1.0-jsonl.zip -d open-learner-dict
    python3 scripts/build_dict.py ecdict.csv open-learner-dict/jsonl/core.jsonl

The extended pack is rebuilt from the same `ecdict.csv`:

    python3 scripts/build_ext_dict.py ecdict.csv

The builds are deterministic: the same inputs give the same bytes.
