"""Run smoke, portable race, or native race tests.

Usage:
  test-shard.py smoke        Run the critical desktop smoke suite (no -race)
  test-shard.py 1..N N       Run shard i of N portable desktop -race tests
  test-shard.py native N     Run non-portable desktop and package -race tests
"""

import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DESKTOP = ROOT / "internal/desktop"

# Critical desktop user-journey files that run on every push/PR/release without
# -race so CI stays around a minute. Every entry must be in PORTABLE.
SMOKE = (
    "app_update", "round", "round_ui", "review",
    "lookup", "collection", "overview", "ai_providers",
    "dictation_slots", "practice_listening", "answer_result",
    "review_feedback", "acquire",
)

# Approximate seconds from a local -race run, by portable test file. New
# files stay on macOS until checked on Linux. Weights affect placement only.
PORTABLE = {
    "answer_result": 115, "round_ui": 41, "nce": 40,
    "practice_listening": 39, "tasks_scenes": 38, "review_feedback": 33,
    "palettes": 31, "expression_links": 21, "overview": 21, "grammar": 19,
    "round": 19, "bilibili_login": 17, "side_panel": 15, "ai_providers": 14,
    "vinyl": 13, "appearance_wave": 12, "lookup": 11, "collection": 11,
    "picture": 11, "dictation_slots": 10, "acquire": 10, "sidebar_layout": 9,
    "review": 8, "word_review": 8, "difficulty": 8, "home_cover": 7,
    "app_update": 7, "suggestion": 7, "review_hub": 7,
    "lookup_card": 6,
}

# These exercise speaking mode and native layout. Keep the two largest
# matrices in separate processes on the same Mac.
NATIVE_HEAVY = {
    "TestAudioPlaybackRowsStayApartAtEverySize": 25,
    "TestPicturePlaybackRowsStayApartAtEverySize": 18,
    "TestSeekingAfterARoundRestoresPractice": 28,
    "TestContinuousShadowFollowsAndScoresOnlyVisitedSentences": 26,
    "TestStagePictureIsTheSameInEveryMode": 14,
    "TestWorkspaceLayouts": 12,
    "TestOpeningPageSharesTheLaneOfThePlaybackPage": 10,
    "TestRoundSummaryCountsOnlySentencesPlayedThrough": 9,
    "TestFillAnswerAfterShowingTheOriginalIsNotIndependent": 8,
    "TestCaptionFollowsTheControlsAtEverySize": 8,
}


def balance(weights, count):
    groups = [set() for _ in range(count)]
    loads = [0] * count
    for name in sorted(weights, key=lambda n: (-weights[n], n)):
        i = loads.index(min(loads))
        groups[i].add(name)
        loads[i] += weights[name]
    return groups


def collect_names(stems):
    by_stem = {}
    for stem in stems:
        path = DESKTOP / (stem + "_test.go")
        if path.exists():
            by_stem[stem] = set(re.findall(r"^func (Test\w+)\(", path.read_text(), re.M)) - {"TestMain"}
    return by_stem


def select(tests, shard, count):
    if shard == "smoke":
        missing_from_portable = set(SMOKE) - set(PORTABLE)
        if missing_from_portable:
            raise SystemExit(f"SMOKE files must be listed in PORTABLE: {sorted(missing_from_portable)}")
        smoke = collect_names(SMOKE)
        names = set().union(*smoke.values())
        if names - tests:
            raise SystemExit(f"Smoke tests missing from Linux binary: {sorted(names - tests)}")
        return [names]
    portable = collect_names(PORTABLE)
    names = set().union(*portable.values())
    if shard == "native":
        return balance({t: NATIVE_HEAVY.get(t, 1) for t in tests - names}, 3)
    if names - tests:
        raise SystemExit(f"Portable tests missing from Linux binary: {sorted(names - tests)}")
    if not 1 <= int(shard) <= count:
        raise SystemExit("Invalid shard number")
    groups = balance({f: PORTABLE[f] for f in portable}, 2 * count)
    start = 2 * (int(shard) - 1)
    return [set().union(*(portable[f] for f in g)) for g in groups[start:start + 2]]


def run(binary, shard, count):
    listing = subprocess.check_output([binary, "-test.list", "^Test"], cwd=DESKTOP, text=True)
    tests = {t for t in listing.splitlines() if t.startswith("Test")}
    groups = select(tests, shard, count)
    if not all(groups):
        raise SystemExit("Empty desktop test group")
    jobs = []
    if shard == "native":
        packages = subprocess.check_output(["go", "list", "./..."], cwd=ROOT, text=True).splitlines()
        others = [p for p in packages if not p.endswith("/internal/desktop")]
        jobs.append(subprocess.Popen(["go", "test", "-race", "-timeout", "20m", *others], cwd=ROOT))
    # Go applies the timeout to the entire shard. Leave setup time within
    # the native job's 30-minute budget for the macOS race build.
    if shard == "smoke":
        timeout = "5m"
    elif shard == "native":
        timeout = "26m"
    else:
        timeout = "20m"
    for group in groups:
        pattern = "^(" + "|".join(sorted(group)) + ")$"
        print(f"Running {len(group)} desktop tests", flush=True)
        jobs.append(subprocess.Popen([binary, "-test.timeout", timeout, "-test.run", pattern], cwd=DESKTOP))
    results = [job.wait() for job in jobs]
    if any(results):
        raise SystemExit(f"Test processes exited with {results}")


if __name__ == "__main__":
    shard = sys.argv[1]
    count = 1 if shard == "smoke" else int(sys.argv[2])
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "desktop.test"
        build_cmd = ["go", "test"]
        if shard != "smoke":
            build_cmd.append("-race")
        build_cmd.extend(["-c", "-o", str(binary), "./internal/desktop"])
        subprocess.run(build_cmd, cwd=ROOT, check=True)
        run(binary, shard, count)
