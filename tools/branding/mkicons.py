"""Draws the Forge icon in every size and variant, writes the .ico files and PNGs, and rebuilds the .syso resources."""
import io, sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from PIL import Image, ImageDraw
import geom, mkres, rsrcdump

SIZES = [256, 128, 96, 64, 48, 40, 32, 24, 20, 16]
PAD = 0.03
# variant: (top, bottom, spark)  - None spark color = no spark; mono variants have one flat color
VARIANTS = {
    'default': ((255, 154, 31), (246, 69, 27), (255, 209, 102)),   # looks right on any background
    'dark':    ((255, 168, 48), (255, 82, 30), (255, 214, 110)),   # for dark taskbars and title bars
    'light':   ((245, 122, 0), (217, 58, 11), (240, 160, 0)),      # for light taskbars and title bars
    'hcwhite': ((255, 255, 255), (255, 255, 255), None),           # high contrast, dark background
    'hcblack': ((0, 0, 0), (0, 0, 0), None),                       # high contrast, light background
}

def lerp(a, b, t): return tuple(int(round(a[i] + (b[i] - a[i]) * t)) for i in range(3))

def draw_mask(size, polys, ss):
    S = size * ss
    m = Image.new('L', (S, S), 0); d = ImageDraw.Draw(m)
    o = S * PAD; sc = S * (1 - 2 * PAD) / 100
    for p in polys:
        d.polygon([(o + x * sc, o + y * sc) for x, y in p], fill=255)
    return m.resize((size, size), Image.LANCZOS)

def render(size, variant):
    top, bot, spark = VARIANTS[variant]
    ss = 8 if size <= 64 else 4
    mask = draw_mask(size, [geom.F, geom.anvil()], ss)
    grad = Image.new('RGB', (size, size))
    px = grad.load()
    y0, y1 = size * PAD, size * (1 - PAD)
    for y in range(size):
        t = min(1, max(0, (y + 0.5 - y0) / (y1 - y0)))
        c = lerp(top, bot, t)
        for x in range(size): px[x, y] = c
    out = Image.new('RGBA', (size, size), (0, 0, 0, 0))
    out.paste(grad, (0, 0), mask)
    if spark and size >= 32:
        sm = draw_mask(size, [geom.SPARK], ss)
        flat = Image.new('RGB', (size, size), spark)
        layer = Image.new('RGBA', (size, size), (0, 0, 0, 0)); layer.paste(flat, (0, 0), sm)
        out.alpha_composite(layer)
    return out

def png_bytes(im):
    b = io.BytesIO(); im.save(b, 'PNG', optimize=True); return b.getvalue()

def icon_frames(variant):
    frames = []
    for s in (SIZES if variant == 'default' else [x for x in SIZES if x <= 64]):
        im = render(s, variant)
        frames.append((s, png_bytes(im) if s >= 64 else mkres.dib_icon(im)))
    return frames

def ico_file(frames):
    n = len(frames); off = 6 + 16 * n
    head = b'\x00\x00\x01\x00' + n.to_bytes(2, 'little'); body = b''
    for s, data in frames:
        head += bytes((s % 256, s % 256, 0, 0)) + (1).to_bytes(2, 'little') + (32).to_bytes(2, 'little') + len(data).to_bytes(4, 'little') + (off + len(body)).to_bytes(4, 'little')
        body += data
    return head + body

if __name__ == '__main__':
    root = sys.argv[1]            # the project
    outdir = os.path.join(root, 'assets', 'icons'); os.makedirs(outdir, exist_ok=True)
    GROUP = {'default': 1, 'dark': 2, 'light': 3, 'hcwhite': 4, 'hcblack': 5}
    icons, groups = [], []
    for v, gid in GROUP.items():
        fr = icon_frames(v)
        open(os.path.join(outdir, f'forge-{v}.ico'), 'wb').write(ico_file(fr))
        ents = []
        for k, (s, data) in enumerate(fr):
            rid = gid * 100 + k + 1
            icons.append((mkres.RT_ICON, rid, 0, data)); ents.append((s, rid, len(data)))
        groups.append((mkres.RT_GROUP_ICON, gid, 0, mkres.ico_group(ents)))
    render(512, 'default').save(os.path.join(outdir, 'forge-512.png'))
    render(512, 'light').save(os.path.join(outdir, 'forge-512-light.png'))
    for p in ('forge', 'setup'):
        f = os.path.join(root, 'cmd', p, 'rsrc_windows_amd64.syso')
        keep = [(a[0], a[1], a[2], b) for a, b in rsrcdump.parse(f) if a[0] in (mkres.RT_VERSION, mkres.RT_MANIFEST)]
        open(f, 'wb').write(mkres.build(icons + groups + keep))
        print(p, os.path.getsize(f))
