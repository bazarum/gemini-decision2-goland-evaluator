#!/usr/bin/env python3
"""Verify the mechanical checks for the configured example dataset."""

from collections import Counter
import json
from pathlib import Path
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]
DATASET = "datasets/example.jsonl"
EXPECTED_OUTPUT = f"{DATASET}: 12 valid items"
KINDS = ("noul", "choice", "score")
TAGS = ("easy", "hard", "false_premise", "wrong_expected")


def verify_cli():
    result = subprocess.run(
        ["go", "run", "./cmd/evaluator", "dataset"],
        cwd=ROOT,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        detail = result.stderr.strip() or result.stdout.strip()
        raise ValueError(f"Dataset command exited with code {result.returncode}: {detail}")
    if result.stdout.splitlines() != [EXPECTED_OUTPUT]:
        raise ValueError(f"Expected {EXPECTED_OUTPUT!r}, got {result.stdout.strip()!r}")
    print(EXPECTED_OUTPUT)


def verify_items():
    kind_counts = Counter()
    tag_counts = Counter()
    # The CLI validates the item structure and ensures item IDs are unique.
    with (ROOT / DATASET).open(encoding="utf-8") as source:
        for line_number, line in enumerate(source, start=1):
            try:
                item = json.loads(line)
            except json.JSONDecodeError as error:
                raise ValueError(f"{DATASET}:{line_number}: {error.msg}") from error

            note = item.get("note")
            if not isinstance(note, str) or not note.strip():
                raise ValueError(f"{DATASET}:{line_number}: note must be nonempty")
            kind_counts[item["question"]["kind"]] += 1
            tags = set(item.get("tags") or [])
            unknown_tags = tags.difference(TAGS)
            if unknown_tags:
                raise ValueError(
                    f"{DATASET}:{line_number}: unsupported tags: {', '.join(sorted(unknown_tags))}"
                )
            tag_counts.update(tags)

    print(" ".join(f"{kind}={kind_counts[kind]}" for kind in KINDS))
    print(" ".join(f"{tag}={tag_counts[tag]}" for tag in TAGS))
    for kind in KINDS:
        if kind_counts[kind] != 4:
            raise ValueError(f"Expected four {kind} items, got {kind_counts[kind]}")
    for tag in TAGS:
        if tag_counts[tag] < 2:
            raise ValueError(f"Expected at least two items tagged {tag}, got {tag_counts[tag]}")


def main():
    try:
        verify_cli()
        verify_items()
    except (OSError, ValueError) as error:
        print(error, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
