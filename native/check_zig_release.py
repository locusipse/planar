"""Online freshness check; ordinary reproducible builds use .zig-version."""
from pathlib import Path
import json
import re
from urllib.request import urlopen

with urlopen("https://ziglang.org/download/index.json", timeout=20) as response:
    releases = json.load(response)
stable = max((key for key in releases if re.fullmatch(r"\d+\.\d+\.\d+", key)),
             key=lambda key: tuple(map(int, key.split("."))))
pin = (Path(__file__).resolve().parents[1] / ".zig-version").read_text().strip()
if pin != stable:
    raise SystemExit(f"Zig pin {pin} is behind or differs from upstream stable {stable}")
print(f"Zig {pin} matches upstream stable")
