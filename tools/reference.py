# SPDX-License-Identifier: GPL-3.0-only
"""Run the reference-only exporter with the community's original pack checks."""
import os
import hashlib
import json
from pathlib import Path
import re
import struct
import subprocess
import tempfile
import zipfile
from quiz_layout import quiz_layouts


def dialogue_names(pack):
    """Read full 64-bit base-38 asset names from the JET directory."""
    pos = 0
    alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-_"
    while pos < len(pack):
        stored, number = struct.unpack_from("<IQ", pack, pos + 8)
        pos += 24 + stored
        if pos > len(pack) or not stored:
            raise ValueError("Invalid dialogue entry")
        name = ""
        while number:
            number, digit = divmod(number, 38)
            name = alphabet[digit] + name
        yield name or "0"


root = Path(__file__).resolve().parents[1]
# Use the same checkout in the package checks and the Node exporter.
community = Path(os.environ.get("FIXTURE_COMMUNITY", root.parent / "bluestone-api/Blustone-Server")).resolve()
os.environ["FIXTURE_COMMUNITY"] = str(community)
source = community / "resources/reference"
apk = Path(os.environ.get("FIXTURE_APK", root / ".local/base.apk"))
if not apk.is_file():
    raise SystemExit("Set FIXTURE_APK to the local build 28010 base APK.")
if not (source / "monster-art-namespaces.json").is_file():
    raise SystemExit("Set FIXTURE_COMMUNITY to the pinned Blustone-Server checkout.")
(root / ".local").mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(dir=root / ".local") as tmp, zipfile.ZipFile(apk) as z:
    available = set.intersection(*(set(dialogue_names(z.read(f"assets/DIAL-{lang}.jet")))
                                   for lang in ("EN", "JA", "KO", "SC", "TC")))
    if "CM00845" not in available:
        raise ValueError("Missing Fate dialogue")
    personal = sorted(k for k in available if re.fullmatch(r"DI[0-9]{3}0[135]", k))
    for pack in json.loads((source / "monster-art-namespaces.json").read_text())["packs"]:
        name = pack["package"]
        if not re.fullmatch(r"M[0-9]{3}\.jet", name):
            raise ValueError("Unexpected pack name")
        raw = z.read("assets/" + name)
        if hashlib.sha256(raw).hexdigest() != pack["sha256"]:
            raise ValueError("Mismatched input " + name)
        (Path(tmp) / name).write_bytes(raw)
    # Only project costumes for the opening roster. Source definitions
    # verify the actual local package hash again before publishing any row.
    for row in json.loads((source / "balance/boutique.json").read_text())["skins"]:
        if row["target_card"] not in ("004", "009", "032"):
            continue
        for pack in row["packs"]:
            name = pack["name"]
            if not re.fullmatch(r"[A-Za-z0-9_]+\.jet", name):
                raise ValueError("Unexpected costume pack")
            raw = z.read("assets/" + name)
            if hashlib.sha256(raw).hexdigest() != pack["sha256"]:
                raise ValueError("Mismatched input " + name)
            (Path(tmp) / name).write_bytes(raw)
    subprocess.run(["node", "tools/reference.mjs", tmp], cwd=root, check=True)
    (root / ".local/reference/Personal.json").write_text(json.dumps(personal), encoding="utf8")
    # Enter contains no language selector. A popup offered here must work
    # independently of which language the guest selected on this device.
    ready = all(value == "ready" for value in quiz_layouts().values())
    (root / ".local/reference/QuizLayout.json").write_text(json.dumps(ready), encoding="utf8")
subprocess.run(["pwsh", "-NoProfile", "-File", "tools/New-EventCards.ps1"], cwd=root, check=True)
