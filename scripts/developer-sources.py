#!/usr/bin/env python3
"""Import or verify the public developer inputs used by the product build."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / "scripts/package/developer-sources.lock.json"
PUBLIC = "docs/openapi/public/"
API_TOOLS = "scripts/api-contract/zon-api/"
API_TOOLCHAIN = ("scripts/api-contract/package.json", "scripts/api-contract/package-lock.json")
VALIDATOR = "scripts/package/zonapp-validator/"
API_CONTRACT = PUBLIC + "api-contract-v1.json"


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args])


def digest(data):
    return hashlib.sha256(data).hexdigest()


def revision(repo, ref):
    return git(repo, "rev-parse", "--verify", f"{ref}^{{commit}}").decode().strip()


def import_sources(api, api_ref, kit, kit_ref):
    api_rev = revision(api, api_ref)
    kit_rev = revision(kit, kit_ref)
    contract = git(api, "show", f"{api_rev}:openapi/api-contract-v1.json")
    kit_api = json.loads(git(kit, "show", f"{kit_rev}:api/lock.json"))
    if kit_api["revision"] != api_rev or kit_api["sha256"] != digest(contract):
        raise ValueError("Zonapp Kit must pin the selected Zon API commit and contract")
    files = {API_CONTRACT: contract}
    for path in git(api, "ls-tree", "-r", "--name-only", api_rev, "openapi/api-contracts/v1").decode().splitlines():
        files[PUBLIC + path.removeprefix("openapi/")] = git(api, "show", f"{api_rev}:{path}")
    for name in ("spec.mjs", "lib.mjs"):
        files[API_TOOLS + name] = git(api, "show", f"{api_rev}:scripts/api-contract/{name}")
    for path in API_TOOLCHAIN:
        files[path] = git(api, "show", f"{api_rev}:{path}")
    for name in ("kit.mjs", "manifest.schema.json"):
        files[VALIDATOR + name] = git(kit, "show", f"{kit_rev}:{name}")
    lock = {
        "api": {"repository": "zoncaesaradmin/zon-api", "revision": api_rev, "version": json.loads(contract)["info"]["version"]},
        "kit": {"repository": "zoncaesaradmin/zonapp-kit", "revision": kit_rev,
                "version": git(kit, "show", f"{kit_rev}:VERSION").decode().strip()},
        "files": {name: digest(data) for name, data in sorted(files.items())},
    }
    for name, data in files.items():
        path = ROOT / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
    # Remove obsolete categorized outputs only from the generated contract directory.
    for path in (ROOT / PUBLIC / "api-contracts/v1").rglob("*"):
        if path.is_file() and path.relative_to(ROOT).as_posix() not in files:
            path.unlink()
    LOCK.write_text(json.dumps(lock, indent=2) + "\n")


def verify():
    lock = json.loads(LOCK.read_text())
    for key in ("api", "kit"):
        if not re.fullmatch(r"[0-9a-f]{40}", lock[key]["revision"]):
            raise ValueError(f"invalid source revision for {key}")
    for name, expected in lock["files"].items():
        allowed = name.startswith((PUBLIC, VALIDATOR, API_TOOLS)) or name in API_TOOLCHAIN
        if not allowed or ".." in Path(name).parts or digest((ROOT / name).read_bytes()) != expected:
            raise ValueError(f"developer input differs from its committed pin: {name}")
    expected_files = {API_CONTRACT, API_TOOLS + "spec.mjs", API_TOOLS + "lib.mjs", VALIDATOR + "kit.mjs", VALIDATOR + "manifest.schema.json"}
    expected_files.update(API_TOOLCHAIN)
    expected_files.update(path.relative_to(ROOT).as_posix() for path in (ROOT / PUBLIC / "api-contracts/v1").rglob("*") if path.is_file())
    if expected_files != set(lock["files"]):
        raise ValueError("missing or unexpected developer input files")
    if json.loads((ROOT / API_CONTRACT).read_bytes())["info"]["version"] != lock["api"]["version"]:
        raise ValueError("Zon API version differs from its pin")
    print(f"Verified Zon API {lock['api']['version']} and Zonapp Kit {lock['kit']['version']}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("verify")
    importer = commands.add_parser("import")
    importer.add_argument("api", type=Path)
    importer.add_argument("kit", type=Path)
    importer.add_argument("--api-ref", default="HEAD")
    importer.add_argument("--kit-ref", default="HEAD")
    args = parser.parse_args()
    if args.command == "import":
        import_sources(args.api, args.api_ref, args.kit, args.kit_ref)
    verify()


if __name__ == "__main__":
    main()
