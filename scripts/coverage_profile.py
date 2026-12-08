"""Strict atomic-profile reader shared by report production and verification."""
import json
from pathlib import Path
import re

BLOCK = re.compile(r'.+:([0-9]+)\.([0-9]+),([0-9]+)\.([0-9]+)$')


def objects(text):
    decoder = json.JSONDecoder()
    while text.strip():
        value, end = decoder.raw_decode(text.lstrip())
        yield value
        text = text.lstrip()[end:]


def read_profile(path, package_names):
    lines = Path(path).read_text().splitlines()
    if not lines or lines[0] != 'mode: atomic':
        raise ValueError('missing or incompatible atomic coverage profile')
    packages = {name: [0, 0] for name in package_names}
    blocks = {}
    for line in lines[1:]:
        try:
            block, statements, count = line.split()
            statements, count = int(statements), int(count)
        except ValueError as error:
            raise ValueError(f'malformed coverage record: {line}') from error
        location = BLOCK.fullmatch(block)
        if not location or statements < 0 or count < 0:
            raise ValueError(f'invalid coverage record: {line}')
        start_line, start_col, end_line, end_col = map(int, location.groups())
        if min(start_line, start_col, end_line, end_col) < 1 or (end_line, end_col) < (start_line, start_col):
            raise ValueError(f'invalid coverage span: {block}')
        if block in blocks and blocks[block][0] != statements:
            raise ValueError(f'incompatible coverage block: {block}')
        # Multiple test binaries may emit the same block. Count its statements
        # once and union executed blocks, never sum denominators.
        blocks[block] = (statements, count > 0 or blocks.get(block, (0, False))[1])
    if not blocks:
        raise ValueError('empty coverage profile: header without measured blocks')
    for block, (statements, covered) in blocks.items():
        package = block.rsplit('/', 1)[0]
        if package not in packages:
            raise ValueError(f'unexpected package: {package}')
        packages[package][1] += statements
        if covered:
            packages[package][0] += statements
    return {p: dict(covered=c, statements=n, percent=100*c/n if n else None)
            for p, (c, n) in sorted(packages.items())}
