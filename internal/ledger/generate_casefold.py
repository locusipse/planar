"""Refresh casefold.tsv, beside this file, from the running Python's Unicode data."""
from pathlib import Path
import unicodedata

pairs = [f"# Unicode {unicodedata.unidata_version}"]
for number in range(0x110000):
    char = chr(number)
    if char.casefold() != char:
        pairs.append(f"{char}\t{char.casefold()}")
Path(__file__).with_name("casefold.tsv").write_bytes(("\n".join(pairs) + "\n").encode())
