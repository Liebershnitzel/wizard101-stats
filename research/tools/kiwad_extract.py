#!/usr/bin/env python3
"""KIWAD (KingsIsle WAD) archive lister/extractor.

Format (per public libkiwad spec):
  header:  "KIWAD" | u32 version | u32 file_count | (u8 junk if version >= 2)
  per file entry:
    u32 offset | u32 size | u32 comp_size | u8 compressed |
    u32 crc | u32 path_len | char path[path_len]  (NUL-terminated)

Compressed members are zlib streams (client ships zlib1v142x64.dll).
"""
import argparse
import os
import struct
import sys
import zlib


def read_entries(path):
    with open(path, 'rb') as f:
        data = f.read()
    if data[:5] != b'KIWAD':
        sys.exit(f'{path}: not a KIWAD archive')
    version, count = struct.unpack_from('<II', data, 5)
    pos = 13
    if version >= 2:
        pos += 1  # junk byte
    entries = []
    for _ in range(count):
        off, size, csize = struct.unpack_from('<III', data, pos)
        compressed = data[pos + 12]
        crc, plen = struct.unpack_from('<II', data, pos + 13)
        name = data[pos + 21:pos + 21 + plen].rstrip(b'\x00').decode('utf-8', 'replace')
        entries.append({'name': name, 'offset': off, 'size': size,
                        'comp_size': csize, 'compressed': bool(compressed), 'crc': crc})
        pos += 21 + plen
    return data, version, entries


def extract_member(data, e):
    raw = data[e['offset']:e['offset'] + (e['comp_size'] if e['compressed'] else e['size'])]
    return zlib.decompress(raw) if e['compressed'] else raw


def main():
    ap = argparse.ArgumentParser(description='KIWAD archive tool')
    ap.add_argument('wad')
    ap.add_argument('-l', '--list', action='store_true', help='list entries')
    ap.add_argument('-x', '--extract', metavar='DIR', help='extract all to DIR')
    ap.add_argument('-f', '--filter', help='substring filter for list/extract')
    ap.add_argument('--get', metavar='NAME', help='extract single member to stdout')
    args = ap.parse_args()

    data, version, entries = read_entries(args.wad)
    if args.list or not (args.extract or args.get):
        print(f'{args.wad}: KIWAD v{version}, {len(entries)} files')
        for e in entries:
            if args.filter and args.filter.lower() not in e['name'].lower():
                continue
            flag = 'z' if e['compressed'] else ' '
            print(f"  {e['size']:>10} {e['comp_size']:>10} {flag} {e['crc']:08x} {e['name']}")
        return

    if args.get:
        for e in entries:
            if e['name'] == args.get or e['name'].endswith('/' + args.get) or e['name'] == args.get.replace('/', '\\'):
                sys.stdout.buffer.write(extract_member(data, e))
                return
        sys.exit(f'member not found: {args.get}')

    if args.extract:
        n = 0
        for e in entries:
            if args.filter and args.filter.lower() not in e['name'].lower():
                continue
            out = os.path.join(args.extract, e['name'].replace('\\', '/'))
            os.makedirs(os.path.dirname(out), exist_ok=True)
            with open(out, 'wb') as f:
                f.write(extract_member(data, e))
            n += 1
        print(f'extracted {n} files to {args.extract}')


if __name__ == '__main__':
    main()
