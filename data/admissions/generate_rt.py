"""Generate demo scores using only pre-2026 history. No measured RT results."""
import csv
import hashlib
import statistics
from collections import defaultdict
from pathlib import Path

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
        for stage in (1, 2):
            key = f"demo-2026-{specialty_id}-{stage}".encode()
            offset = (int(hashlib.sha256(key).hexdigest()[:8], 16) % 101 - 50) / 10
            score = statistics.mean(values) + offset - (4 if stage == 1 else 0)
            writer.writerow([specialty_id, 2026, stage, round(max(0, min(400, score)), 1), "true"])
