#!/usr/bin/env python3
"""Makes the app's icons from apps/icons/hub.png: one for Mac, and one inside each Windows program. Needs Pillow."""
import io, pathlib, struct
from PIL import Image
top = pathlib.Path(__file__).resolve().parent.parent
pic = Image.open(top / 'apps/icons/hub.png').convert('RGBA')
pic.resize((1024, 1024), Image.LANCZOS).save(top / 'packaging/icon.icns')
images = []
for n in (16, 24, 32, 48, 64, 128, 256):
    b = io.BytesIO(); pic.resize((n, n), Image.LANCZOS).save(b, 'PNG'); images.append((n, b.getvalue()))
group = struct.pack('<HHH', 0, 1, len(images)) + b''.join(struct.pack('<BBBBHHIH', n % 256, n % 256, 0, 0, 1, 32, len(d), i + 1) for i, (n, d) in enumerate(images))
# The resource tree: kind (3 is a picture, 14 the group), then number, then language.
tree = [(3, [(i + 1, d) for i, (_, d) in enumerate(images)]), (14, [(1, group)])]
def table(rows): return struct.pack('<IIHHHH', 0, 0, 0, 0, 0, len(rows)) + b''.join(struct.pack('<II', *r) for r in rows)
def section():
    n = sum(len(x) for _, x in tree)
    at_names = 16 + 8 * len(tree); at_langs = at_names + sum(16 + 8 * len(x) for _, x in tree)
    at_entries = at_langs + 24 * n; at_data = at_entries + 16 * n
    kinds, names, langs, entries, data, fix, i, name_at = [], b'', b'', b'', b'', [], 0, at_names
    for kind, items in tree:
        kinds.append((kind, 0x80000000 | name_at)); rows = []
        for num, d in items:
            rows.append((num, 0x80000000 | at_langs + 24 * i)); langs += table([(1033, at_entries + 16 * i)])
            fix.append(at_entries + 16 * i); entries += struct.pack('<IIII', at_data + len(data), len(d), 0, 0)
            data += d + b'\0' * (-len(d) % 8); i += 1
        names += table(rows); name_at += 16 + 8 * len(items)
    return table(kinds) + names + langs + entries + data, fix
body, fix = section()
for arch, machine, kind in (('386', 0x14c, 7), ('amd64', 0x8664, 3), ('arm64', 0xaa64, 2)):
    rel = b''.join(struct.pack('<IIH', f, 0, kind) for f in fix); at = 60
    head = struct.pack('<HHIIIHH', machine, 1, 0, at + len(body) + len(rel), 1, 0, 0)
    sec = struct.pack('<8sIIIIIIHHI', b'.rsrc', 0, 0, len(body), at, at + len(body), 0, len(fix), 0, 0x40000040)
    sym = struct.pack('<8sIhHBB', b'.rsrc', 0, 1, 0, 3, 0) + struct.pack('<I', 4)
    (top / f'cmd/edx-hub/icon_windows_{arch}.syso').write_bytes(head + sec + body + rel + sym)
