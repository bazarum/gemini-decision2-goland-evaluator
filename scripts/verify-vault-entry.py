#!/usr/bin/env python3
"""Validate the local format of a single vault knowledge entry."""

import argparse
import json
from pathlib import Path
import re
import sys
from textwrap import dedent


ALLOWED_TYPES = {
    "spec", "decision", "metodologia", "pitfall", "referencia", "workflow",
    "interfaz", "pantalla", "evidencia", "historia",
}
FIELD = re.compile(r"([A-Za-z_][\w-]*):(?:[ \t]+(.*))?")
SCALAR = re.compile(
    r'''(?:'((?:[^']|'')*)'|"((?:[^"\\]|\\.)*)"|([^'"#].*?))(?:[ \t]+#.*)?'''
)
BLOCK_SCALAR = re.compile(r"[>|](?:[1-9][+-]?|[+-][1-9]?)?(?:[ \t]+#.*)?")
FENCE = re.compile(r" {0,3}(`{3,}|~{3,})(.*)")


def mapping_fields(lines):
    """Collect fields and their indented lines in a vault block mapping."""
    fields = {}
    continuation = None
    for line in lines:
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        if line[0] == " " and continuation is not None:
            continuation.append(line)
            continue
        match = FIELD.fullmatch(line.rstrip())
        if not match:
            raise ValueError("invalid frontmatter field")
        key, value = match.groups()
        if key in fields:
            raise ValueError(f"duplicate frontmatter field {key}")
        continuation = []
        fields[key] = (value or "", continuation)
    return fields


def field_scalar(fields, key):
    value, continuation = fields.get(key, ("", []))
    match = SCALAR.fullmatch(value)
    if not match or continuation:
        return ""
    return next(part.strip() for part in match.groups() if part is not None)


def validate_frontmatter(lines):
    fields = mapping_fields(lines)
    if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", field_scalar(fields, "name")):
        raise ValueError("name must be in kebab-case")

    description, _ = fields.get("description", ("", []))
    if not field_scalar(fields, "description") or BLOCK_SCALAR.fullmatch(description):
        raise ValueError("description must be a nonempty single line")

    metadata_value, metadata_lines = fields.get("metadata", ("", []))
    metadata = mapping_fields(dedent("\n".join(metadata_lines)).split("\n"))
    if (metadata_value and not metadata_value.startswith("#")) or (
        field_scalar(metadata, "tipo") not in ALLOWED_TYPES
    ):
        raise ValueError("metadata.tipo must be one of " + ", ".join(sorted(ALLOWED_TYPES)))


def reject_json_constant(value):
    raise ValueError(f"invalid JSON constant {value}")


def validate_json_blocks(body, first_line):
    opening_fence = ""
    json_start = None
    for index, line in enumerate(body):
        match = FENCE.fullmatch(line)
        if not match:
            continue
        fence, info = match.groups()
        if not opening_fence:
            if fence.startswith("`") and "`" in info:
                continue
            opening_fence = fence
            language = info.lower().split(maxsplit=1)
            if language and language[0] == "json":
                json_start = index
        elif (
            fence[0] == opening_fence[0]
            and len(fence) >= len(opening_fence)
            and not info.strip()
        ):
            if json_start is not None:
                try:
                    json.loads(
                        "\n".join(body[json_start + 1:index]),
                        parse_constant=reject_json_constant,
                    )
                except (ValueError, RecursionError) as error:
                    line_number = first_line + json_start
                    raise ValueError(f"JSON block at line {line_number}: {error}") from error
                json_start = None
            opening_fence = ""
    if json_start is not None:
        raise ValueError(f"unclosed JSON block at line {first_line + json_start}")


def validate_entry(path):
    lines = Path(path).read_text(encoding="utf-8-sig").split("\n")
    if not lines or lines[0].rstrip() != "---":
        raise ValueError("missing frontmatter")
    closing = next(
        (index for index, line in enumerate(lines[1:], 1) if line.rstrip() == "---"),
        None,
    )
    if closing is None:
        raise ValueError("unclosed frontmatter")

    validate_frontmatter(lines[1:closing])
    body = lines[closing + 1:]
    if not any(line.strip() for line in body):
        raise ValueError("empty Markdown body")
    validate_json_blocks(body, first_line=closing + 2)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path", help="Markdown entry to validate")
    args = parser.parse_args()
    try:
        validate_entry(args.path)
    except (OSError, ValueError) as error:
        print(error, file=sys.stderr)
        return 1
    print(f"OK {args.path}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
