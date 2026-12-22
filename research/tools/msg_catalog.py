#!/usr/bin/env python3
"""Build the protocol message catalog.

Merges:
  - *Messages.xml definitions shipped in PatchClient (structured RECORDs)
  - MSG_* names mined from the binary (msg-strings.json)

Output: artifacts/msg-catalog.json + a markdown table fragment on stdout.
"""
import json
import os
import re
import sys
import xml.etree.ElementTree as ET

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, '..', '..'))
ART = os.path.join(ROOT, 'artifacts')
XMLDIR = os.path.join(ROOT, 'staging', 'patch-xml')


def parse_msg_xml(path):
    """Parse one *Messages.xml -> {MSG_NAME: {field: value}}."""
    tree = ET.parse(path)
    out = {}
    fname = os.path.basename(path)
    for msg in tree.getroot():
        tag = msg.tag
        rec = msg.find('RECORD')
        if rec is None:
            # _ProtocolInfo style: fields directly under tag
            fields = {}
            for r in msg.findall('RECORD'):
                for f in r:
                    fields[f.tag] = (f.text or '').strip()
            out[tag] = {'fields': fields, 'source': fname}
            continue
        fields = {}
        for f in rec:
            fields[f.tag] = (f.text or '').strip()
        out[tag] = {'fields': fields, 'source': fname}
    return out


def iter_xml_files():
    dirs = [XMLDIR, os.path.join(ROOT, 'wad-extracted'), os.path.join(ROOT, 'wad-extracted', 'Messages')]
    for d in dirs:
        if not os.path.isdir(d):
            continue
        for f in sorted(os.listdir(d)):
            if f.endswith('Messages.xml'):
                yield os.path.join(d, f)


def main():
    catalog = {'xml_defined': {}, 'binary_only': {}, 'protocols': {}}
    for p in iter_xml_files():
        try:
            parsed = parse_msg_xml(p)
        except ET.ParseError as e:
            print(f'WARN {p}: {e}', file=sys.stderr)
            continue
        src = os.path.basename(p)
        proto = parsed.get('_ProtocolInfo', {}).get('fields', {})
        catalog['protocols'][src] = proto
        for name, rec in parsed.items():
            if name == '_ProtocolInfo':
                continue
            rec['protocol_file'] = src
            rec['service_id'] = proto.get('ServiceID')
            rec['protocol_type'] = proto.get('ProtocolType')
            catalog['xml_defined'][name] = rec

    msg_strings = json.load(open(os.path.join(ART, 'msg-strings.json')))
    for name, offsets in msg_strings.items():
        if name not in catalog['xml_defined']:
            catalog['binary_only'][name] = {'offsets': offsets}

    out = os.path.join(ART, 'msg-catalog.json')
    json.dump(catalog, open(out, 'w'), indent=1, sort_keys=True)
    print(f'{len(catalog["xml_defined"])} XML-defined, {len(catalog["binary_only"])} binary-only MSG names -> {out}')

    # quick summary of xml-defined messages
    for name, rec in sorted(catalog['xml_defined'].items()):
        flds = rec['fields']
        print(f"{flds.get('_MsgType','?'):>5} {name:<45} lvl={flds.get('_MsgAccessLvl','?')} {flds.get('_MsgDescription','')[:60]}")


if __name__ == '__main__':
    main()
