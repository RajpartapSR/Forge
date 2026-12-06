"""Rewrites the version information (VS_VERSION_INFO) inside a .syso made by mkres.py, keeping the icons and the
manifest. Usage: python3 tools/branding/mkver.py <file.syso> <FileDescription> <OriginalFilename>"""
import struct, sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import mkres, rsrcdump

COMPANY = "EmberForge Labs"
COPYRIGHT = "Copyright (c) 2026 Rajpartap Singh Randhawa, trading as EmberForge Labs"
PRODUCT = "Forge"
VERSION = "1.0.0.0"

def u16(s):
    return s.encode('utf-16le') + b'\0\0'

def block(key, value=b'', text=False, children=b''):
    """One VS_VERSIONINFO node: length, value length, type, key, padding, value, padding, children."""
    head = u16(key)
    b = bytearray(head)
    while (6 + len(b)) % 4:
        b.append(0)
    b += value
    while (6 + len(b)) % 4:
        b.append(0)
    b += children
    wvl = len(value) // 2 if text else len(value)
    total = 6 + len(b)
    return struct.pack('<HHH', total, wvl, 1 if text else 0) + bytes(b)

def build(desc, orig):
    strings = [("CompanyName", COMPANY), ("FileDescription", desc), ("FileVersion", VERSION),
               ("LegalCopyright", COPYRIGHT), ("OriginalFilename", orig), ("ProductName", PRODUCT),
               ("ProductVersion", VERSION)]
    kids = b''
    for k, v in strings:
        n = block(k, u16(v), text=True)
        while len(n) % 4:
            n += b'\0'
        kids += n
    table = block("040904b0", children=kids)
    while len(table) % 4:
        table += b'\0'
    sfi = block("StringFileInfo", children=table)
    while len(sfi) % 4:
        sfi += b'\0'
    var = block("Translation", struct.pack('<HH', 0x409, 0x4b0))
    while len(var) % 4:
        var += b'\0'
    vfi = block("VarFileInfo", children=var)
    while len(vfi) % 4:
        vfi += b'\0'
    v = tuple(int(x) for x in VERSION.split('.'))
    fixed = struct.pack('<IIIIIIIIIIIII', 0xFEEF04BD, 0x10000, (v[0] << 16) | v[1], (v[2] << 16) | v[3],
                        (v[0] << 16) | v[1], (v[2] << 16) | v[3], 0x3F, 0, 0x4, 0x1, 0, 0, 0)
    return block("VS_VERSION_INFO", fixed, children=sfi + vfi)

if __name__ == '__main__':
    f, desc, orig = sys.argv[1:4]
    keep = [(a[0], a[1], a[2], b) for a, b in rsrcdump.parse(f) if a[0] != mkres.RT_VERSION]
    keep.append((mkres.RT_VERSION, 1, 1033, build(desc, orig)))
    open(f, 'wb').write(mkres.build(keep))
