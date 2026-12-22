#!/usr/bin/env python3
"""Mine WizardGraphicalClient.exe for analysis artifacts.

Extracts, with file offsets:
  - all ASCII strings >= min length (gzipped dump)
  - MSVC RTTI class/enum names (.?AV/.?AW4/.?AU decorated names)
  - C:\\Code\\... source-file paths (assert/debug strings)
  - MSG_* protocol message names
  - "interesting" strings bucketed by keyword (cheat/debug/teleport/etc)

Outputs JSON + text artifacts into ../artifacts/ (or --outdir).
"""
import argparse
import gzip
import json
import os
import re
import subprocess
import sys

MIN_STR = 6

STRING_RE = re.compile(rb'[\x20-\x7e]{%d,}' % MIN_STR)
RTTI_RE = re.compile(r'\.?\?(?:AV|AW4|AU|AJ|AT|AY)([A-Za-z_0-9@?$]+)@@')
SRCPATH_RE = re.compile(r'[A-Za-z]:\\(?:Code\\)?Wizard101[^\x00"\'<>|?*]*\.(?:cpp|h|hpp|c|cxx|inl|py|lua|xml|csv)')
MSG_RE = re.compile(r'\bMSG_[A-Z][A-Za-z0-9_]+')

BUCKETS = {
    'cheat_debug': re.compile(r'cheat|debug|god\s?mode|admin|csr|developer|devonly|noclip|flyhack|fly_', re.I),
    'movement': re.compile(r'teleport|speed|velocity|gravity|collision|physics|move', re.I),
    'protocol': re.compile(r'packet|protocol|socket|encrypt|session|opcode', re.I),
    'script': re.compile(r'lua|script|python', re.I),
    'anticheat': re.compile(r'anticheat|anti-cheat|detection|suspect|ban|violation|tamper', re.I),
    'network_ep': re.compile(r'https?://|\.wizard101\.com|\.kingsisle\.com', re.I),
}


def iter_strings(path):
    """Yield (offset, decoded_string) for each ASCII run in file."""
    data = open(path, 'rb').read()
    for m in STRING_RE.finditer(data):
        yield m.start(), m.group().decode('ascii', 'replace')


def demangle_rtti(raw):
    """Simple MSVC RTTI demangler: .?AVFoo@Bar@@ -> class Bar::Foo."""
    kind = raw[:4]  # .?AV etc
    body = RTTI_RE.match(raw)
    if not body:
        return None
    parts = [p for p in body.group(1).split('@') if p]
    name = '::'.join(reversed(parts))
    prefix = {'AV': 'class', 'AU': 'struct', 'AW4': 'enum', 'AT': 'union',
              'AJ': 'class', 'AY': 'union'}.get(kind[2:] if len(kind) > 3 else kind[-2:], 'class')
    return f'{prefix} {name}'


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('binary')
    ap.add_argument('--outdir', default=os.path.join(os.path.dirname(__file__), '..', '..', 'artifacts'))
    args = ap.parse_args()
    outdir = os.path.abspath(args.outdir)
    os.makedirs(outdir, exist_ok=True)

    rtti = {}           # demangled -> {'raw':..., 'offsets':[...]}
    srcpaths = {}       # normalized path -> [offsets]
    msgs = {}           # name -> [offsets]
    buckets = {k: [] for k in BUCKETS}
    n_strings = 0

    gz_path = os.path.join(outdir, 'strings-with-offsets.txt.gz')
    with gzip.open(gz_path, 'wt') as gz:
        for off, s in iter_strings(args.binary):
            n_strings += 1
            gz.write(f'{off:#010x}\t{s}\n')
            for m in RTTI_RE.finditer(s):
                d = demangle_rtti(m.group(0))
                e = rtti.setdefault(d or m.group(0), {'raw': m.group(0), 'offsets': []})
                e['offsets'].append(off)
            for m in SRCPATH_RE.finditer(s):
                srcpaths.setdefault(m.group(0), []).append(off)
            for m in MSG_RE.finditer(s):
                msgs.setdefault(m.group(0), []).append(off)
            for name, rx in BUCKETS.items():
                if rx.search(s):
                    buckets[name].append({'offset': off, 'string': s})

    def dump(name, obj):
        p = os.path.join(outdir, name)
        with open(p, 'w') as f:
            json.dump(obj, f, indent=1, sort_keys=True)
        print(f'wrote {p}')

    dump('rtti-classes.json', rtti)
    dump('source-paths.json', srcpaths)
    dump('msg-strings.json', msgs)
    dump('interesting-strings.json', {k: v for k, v in buckets.items()})
    print(f'{n_strings} strings -> {gz_path}')
    print(f'{len(rtti)} rtti classes, {len(srcpaths)} src paths, {len(msgs)} MSG_* names')
    for k, v in buckets.items():
        print(f'  bucket {k}: {len(v)}')


if __name__ == '__main__':
    main()
