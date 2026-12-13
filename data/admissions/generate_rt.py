"""Generate demo RT scores using only pre-2026 history. No measured RT results.

The spread is intentionally wide and heavy-tailed: every specialty gets its own
cohort shift shared by both stages, each stage adds its own noise, and a few
values are hard outliers. The output is fully deterministic (SHA-256 based,
no random module), so CI can regenerate it and diff it.
"""
import csv
import hashlib
import math
import statistics
from collections import defaultdict
from pathlib import Path

# Specialties whose pair is kept as is: tests/app.cjs checks the forecast
# for id 163 (384,3), which depends on its RT average.
PINNED = {163: {1: 374.9, 2: 386.2}}

SHARED_SD = 16.0          # cohort shift common to RT-1 and RT-2
STAGE_SD = {1: 13.0, 2: 10.0}
STAGE_SHIFT = {1: -4.0, 2: 0.0}   # RT-1 is usually weaker than RT-2
SHOCK_P = 0.12            # share of specialties with a large cohort shock
SHOCK_RANGE = (35.0, 75.0)
OUTLIER_P = 0.10          # share of single RT values with a hard spike
OUTLIER_RANGE = (45.0, 95.0)


def uniform(*parts):
    """Deterministic uniform number in (0, 1) from the given key parts."""
    digest = hashlib.sha256("|".join(map(str, parts)).encode()).digest()
    return (int.from_bytes(digest[:8], "big") + 0.5) / 2**64


def normal(*parts):
    """Deterministic standard normal number (Box-Muller)."""
    u1, u2 = uniform(*parts, "a"), uniform(*parts, "b")
    return math.sqrt(-2 * math.log(u1)) * math.cos(2 * math.pi * u2)


def direction(base, *parts):
    """+1 or -1; points away from the scale edge when the base is near it."""
    if base > 290:
        return -1
    if base < 120:
        return 1
    return 1 if uniform(*parts, "dir") < 0.5 else -1


def between(lo_hi, *parts):
    lo, hi = lo_hi
    return lo + (hi - lo) * uniform(*parts)


root = Path(__file__).parent
scores = defaultdict(list)
with (root / "history.csv").open(encoding="utf-8") as file:
    for row in csv.DictReader(file):
        if int(row["year"]) < 2026 and row["pass_score"]:
            scores[int(row["specialty_id"])].append(float(row["pass_score"]))

with (root / "rt_2026_synthetic.csv").open("w", newline="", encoding="utf-8") as file:
    writer = csv.writer(file, lineterminator="\n")
    writer.writerow(["specialty_id", "year", "rt_number", "avg_score", "synthetic"])
    for specialty_id, values in sorted(scores.items()):
        base = statistics.mean(values)
        shared = normal("rt2026", specialty_id, "shared") * SHARED_SD
        if uniform("rt2026", specialty_id, "shock") < SHOCK_P:
            shared += direction(base, "rt2026", specialty_id, "shock") * between(
                SHOCK_RANGE, "rt2026", specialty_id, "shockmag")
        for stage in (1, 2):
            if specialty_id in PINNED:
                score = PINNED[specialty_id][stage]
            else:
                key = ("rt2026", specialty_id, stage)
                score = base + shared + STAGE_SHIFT[stage] + normal(*key, "noise") * STAGE_SD[stage]
                if uniform(*key, "outlier") < OUTLIER_P:
                    score += direction(base, *key) * between(OUTLIER_RANGE, *key, "mag")
            writer.writerow([specialty_id, 2026, stage, round(max(0, min(400, score)), 1), "true"])
