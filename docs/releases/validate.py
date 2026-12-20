"""Validate the release inventory locally. This command makes no network requests."""

import argparse
import json
from pathlib import Path

from jsonschema import Draft202012Validator, FormatChecker


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON key {key!r}")
        result[key] = value
    return result


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=unique_object)


def by_id(rows):
    index = {row["id"]: row for row in rows}
    if len(index) != len(rows):
        raise ValueError("duplicate record ID")
    return index


def release_digests(release):
    digests = set()
    for artifact in release.get("artifacts", []):
        if "digest" in artifact:
            digests.add(artifact["digest"])
        digests.update(artifact.get("platformDigests", {}).values())
    return digests


def validate_references(inventory):
    releases = by_id(inventory["releases"])
    deployments = by_id(inventory["deployments"])
    acceptance = by_id(inventory["acceptance"])

    for release in releases.values():
        if release["merge"] == "equivalent-merged-tree" and "mergedTreeCommit" not in release:
            raise ValueError(f"{release['id']}: equivalent tree needs a merge commit")

    current = set()
    for row in deployments.values():
        if unknown := set(row["releases"]) - releases.keys():
            raise ValueError(f"{row['id']}: unknown releases {sorted(unknown)}")
        if row["status"] == "current":
            slot = (row["environment"], row["workload"])
            if slot in current or "revision" not in row:
                raise ValueError(f"{row['id']}: current deployment needs a unique slot and revision")
            current.add(slot)
        if "image" in row:
            digest = row["image"].split("@", 1)[1]
            if any(digest not in release_digests(releases[release_id]) for release_id in row["releases"]):
                raise ValueError(f"{row['id']}: image digest is absent from a referenced release")

    for row in acceptance.values():
        if unknown := set(row.get("deploymentIds", [])) - deployments.keys():
            raise ValueError(f"{row['id']}: unknown deployments {sorted(unknown)}")
        if unknown := set(row.get("releaseIds", [])) - releases.keys():
            raise ValueError(f"{row['id']}: unknown releases {sorted(unknown)}")


def main():
    directory = Path(__file__).resolve().parent
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("inventory", type=Path, nargs="?", default=directory / "inventory.json")
    args = parser.parse_args()
    schema = read_json(directory / "inventory.schema.json")
    Draft202012Validator.check_schema(schema)
    inventory = read_json(args.inventory)
    Draft202012Validator(schema, format_checker=FormatChecker()).validate(inventory)
    validate_references(inventory)
    print(
        f"Validated {len(inventory['releases'])} releases, "
        f"{len(inventory['deployments'])} deployment records and "
        f"{len(inventory['acceptance'])} acceptance records."
    )


if __name__ == "__main__":
    main()
