"""Writes a Windows COFF resource object (.syso) that the Go linker puts into the .exe.
Resources are (type, id, lang, bytes). Used for the icons, the version information and the manifest."""
import struct
RT_ICON, RT_GROUP_ICON, RT_VERSION, RT_MANIFEST = 3, 14, 16, 24

def build(resources):
    types = {}
    for t, i, l, data in resources:
        types.setdefault(t, {}).setdefault(i, {})[l] = data
    # lay the tree out: root, type dirs, id dirs, then data entries, then the data
    off = 16 + 8 * len(types)
    type_off = {}
    for t in sorted(types):
        type_off[t] = off
        off += 16 + 8 * len(types[t])
    id_off = {}
    for t in sorted(types):
        for i in sorted(types[t]):
            id_off[(t, i)] = off
            off += 16 + 8 * len(types[t][i])
    entry_off = {}
    for t in sorted(types):
        for i in sorted(types[t]):
            for l in sorted(types[t][i]):
                entry_off[(t, i, l)] = off
                off += 16
    data_off, blobs = {}, bytearray()
    for t in sorted(types):
        for i in sorted(types[t]):
            for l in sorted(types[t][i]):
                while (off + len(blobs)) % 8:
                    blobs.append(0)
                data_off[(t, i, l)] = off + len(blobs)
                blobs += types[t][i][l]
    raw = bytearray()
    def dirhdr(n_id):
        return struct.pack('<IIHHHH', 0, 0, 0, 0, 0, n_id)
    raw += dirhdr(len(types))
    for t in sorted(types):
        raw += struct.pack('<II', t, 0x80000000 | type_off[t])
    for t in sorted(types):
        raw += dirhdr(len(types[t]))
        for i in sorted(types[t]):
            raw += struct.pack('<II', i, 0x80000000 | id_off[(t, i)])
    for t in sorted(types):
        for i in sorted(types[t]):
            raw += dirhdr(len(types[t][i]))
            for l in sorted(types[t][i]):
                raw += struct.pack('<II', l, entry_off[(t, i, l)])
    relocs = []
    for t in sorted(types):
        for i in sorted(types[t]):
            for l in sorted(types[t][i]):
                relocs.append(len(raw))
                raw += struct.pack('<IIII', data_off[(t, i, l)], len(types[t][i][l]), 0, 0)
    assert len(raw) == off
    raw += blobs
    while len(raw) % 4:
        raw.append(0)
    ptr_raw = 20 + 40
    ptr_rel = ptr_raw + len(raw)
    ptr_sym = ptr_rel + 10 * len(relocs)
    out = struct.pack('<HHIIIHH', 0x8664, 1, 0, ptr_sym, 1, 0, 0)
    out += struct.pack('<8sIIIIIIHHI', b'.rsrc', 0, 0, len(raw), ptr_raw, ptr_rel, 0, len(relocs), 0, 0x40000040)
    out += raw
    for r in relocs:
        out += struct.pack('<IIH', r, 0, 3)  # IMAGE_REL_AMD64_ADDR32NB against the .rsrc symbol
    out += struct.pack('<8sIhHBB', b'.rsrc', 0, 1, 0, 3, 0)
    out += struct.pack('<I', 4)
    return bytes(out)

def ico_group(entries):
    """entries: list of (size, resource id, byte length); returns the GRPICONDIR bytes."""
    g = struct.pack('<HHH', 0, 1, len(entries))
    for size, rid, n in entries:
        g += struct.pack('<BBBBHHIH', size % 256, size % 256, 0, 0, 1, 32, n, rid)
    return g

def dib_icon(img):
    """A 32-bit icon image (BITMAPINFOHEADER, bottom-up BGRA pixels, empty AND mask) from a PIL RGBA image."""
    w, h = img.size
    px = img.load()
    body = bytearray()
    for y in range(h - 1, -1, -1):
        for x in range(w):
            r, g, b, a = px[x, y]
            body += bytes((b, g, r, a))
    mask = bytes(((w + 31) // 32) * 4 * h)
    return struct.pack('<IiiHHIIiiII', 40, w, h * 2, 1, 32, 0, len(body) + len(mask), 0, 0, 0, 0) + bytes(body) + mask
