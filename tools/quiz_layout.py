# SPDX-License-Identifier: GPL-3.0-only
"""Check the public Supply layout used by CSRPopUpSupplySecret::SetAnswer."""
import os
from pathlib import Path
import xml.etree.ElementTree as ET

LAYOUTS = Path(os.environ.get("FIXTURE_LAYOUTS", Path(__file__).resolve().parents[2] / "blustone-resources/leveldb/xml"))
LANGUAGES = ("KO", "EN", "JA", "SC", "TC")


def quiz_layouts(root=LAYOUTS):
    result = {}
    for lang in LANGUAGES:
        files = list((root / lang / "SR_REWARD").glob("QUIZ--*.xml"))
        if len(files) != 1:
            result[lang] = "unavailable"
            continue
        view = ET.parse(files[0])
        containers = [e.get("name") for e in view.iter()
                      if e.find("./textbox[@name='TX_QUIZ_T2']") is not None]
        result[lang] = "ready" if "RECT_GOLD" in containers else "/".join(filter(None, containers)) or "missing controls"
    return result


if __name__ == "__main__":
    for lang, status in quiz_layouts().items():
        print(lang, status)
