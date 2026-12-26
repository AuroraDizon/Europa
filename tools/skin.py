"""Draws web/europa.wsz, Europa's own classic skin: night violet with ice-blue lights.
    python tools/skin.py"""
import io, math, random, zipfile
from PIL import Image, ImageDraw, ImageFont
ICE, DIM, INK = (166, 220, 255), (74, 84, 138), (234, 243, 255)
random.seed(7)
def ground(w, h, top=(44, 38, 88), low=(16, 14, 36)):
    m = Image.new("RGB", (w, h)); p = m.load()
    for y in range(h):
        for x in range(w):
            k = y / max(1, h - 1); n = random.randint(-2, 2)
            p[x, y] = tuple(int(a + (b - a) * k) + n for a, b in zip(top, low))
    return m
def bevel(d, x, y, w, h, down=False, fill=None):
    a, b = ((128, 132, 196), (10, 8, 26)) if not down else ((10, 8, 26), (98, 102, 168))
    if fill: d.rectangle([x, y, x + w - 1, y + h - 1], fill)
    d.line([x, y + h - 1, x, y, x + w - 1, y], a); d.line([x + w - 1, y, x + w - 1, y + h - 1, x, y + h - 1], b)
def well(d, x, y, w, h): d.rectangle([x, y, x + w - 1, y + h - 1], (7, 7, 20)); d.line([x, y + h - 1, x, y, x + w - 1, y], (6, 5, 16)); d.line([x + w - 1, y, x + w - 1, y + h - 1, x, y + h - 1], (76, 74, 128))
def stars(m, box, n):
    p = m.load()
    for _ in range(n):
        x, y = random.randint(box[0], box[2]), random.randint(box[1], box[3]); v = random.random() ** 3; p[x, y] = tuple(int(c + (255 - c) * (.15 + .7 * v)) for c in p[x, y])
G = dict(zip("abcdefghijklmnopqrstuvwxyz0123456789", """
.#.#.#####.##.# ##.#.###.#.###. .###..#..#...## ##.#.##.##.###. ####..##.#..### ####..##.#..#.. .###..#.##.#.## #.##.#####.##.# ###.#..#..#.### ..#..#..##.#.#.
#.##.###.#.##.# #..#..#..#..### #.#####.##.##.# ##.#.##.##.##.# .#.#.##.##.#.#. ##.#.###.#..#.. .#.#.##.####.## ##.#.###.#.##.# .###...#...###. ###.#..#..#..#.
#.##.##.##.#### #.##.##.##.#.#. #.##.##.#####.# #.##.#.#.#.##.# #.##.#.#..#..#. ###..#.#.#..### .#.#.##.##.#.#. .#.##..#..#.### ##...#.#.#..### ##...#.#...###. #.##.####..#..#
####..##...###. .###..##.#.#.#. ###..#..#.#..#. .#.#.#.#.#.#.#. .#.#.#.##..###.""".split()))
G.update({'"': '#.##.#.........', '@': '.#.#.#####...##', '.': '.............#.', ':': '....#.....#....', '(': '..#.#..#..#...#', ')': '#...#..#..#.#..', '-': '......###......', "'": '.#..#..........', '!': '.#..#..#.....#.', '_': '............###', '+': '....#.###.#....', '\\': '#..#...#...#..#', '/': '..#..#.#.#..#..', '[': '##.#..#..#..##.', ']': '.##..#..#..#.##', '^': '.#.#.#.........', '&': '.#.#.#.#.#.#.##', '%': '#.#..#.#.#..#.#', ',': '..........#.#..', '=': '...###...###...', '$': '.####..#..#.##.', '#': '#.#####.#####.#', '?': '##...#.#.....#.', '*': '#.#.#.#.#......', '\u2026': '............#.#', '\u00e5': '.#..#.#.#####.#', '\u00f6': '#.#.#.#.##.#.#.', '\u00e4': '#.#.#.#.#####.#'})
def tiny(m, s, x, y, c):
    p = m.load()
    for ch in s:
        g = G.get(ch)
        if g:
            for i, b in enumerate(g):
                if b == '#': p[x + i % 3, y + i // 3] = c
        x += 4
out = {}
def save(n, m): b = io.BytesIO(); m.save(b, "BMP"); out[n + ".bmp"] = b.getvalue()

m = ground(275, 116); d = ImageDraw.Draw(m); stars(m, (2, 15, 272, 113), 170); bevel(d, 0, 0, 275, 116)
well(d, 21, 22, 82, 42); well(d, 107, 23, 160, 14); well(d, 109, 41, 20, 10); well(d, 154, 41, 14, 10); tiny(m, "kbps", 131, 44, DIM); tiny(m, "khz", 170, 44, DIM); well(d, 15, 71, 250, 12)
d.ellipse([247, 87, 265, 105], (150, 205, 245)); d.ellipse([251, 88, 268, 106], (60, 40, 130)); d.arc([247, 87, 265, 105], 0, 360, ICE)
m.paste((160, 205, 255), [73, 30, 75, 32]); m.paste((160, 205, 255), [73, 35, 75, 37]); save("main", m)

m = Image.new("RGB", (344, 87), (20, 18, 44)); d = ImageDraw.Draw(m)
for k, y in enumerate((0, 15)):
    t = ground(275, 14, (92, 82, 170) if not k else (44, 40, 84), (34, 28, 74)); q = ImageDraw.Draw(t); bevel(q, 0, 0, 275, 14)
    for yy in (4, 7, 10): q.line([20, yy, 108, yy], (120, 130, 200) if not k else DIM); q.line([166, yy, 238, yy], (120, 130, 200) if not k else DIM)
    tiny(t, "e u r o p a", 116, 5, INK if not k else DIM); m.paste(t, (27, y))
def little(x, y, sign, down): bevel(d, x, y, 9, 9, down, (60, 52, 118) if not down else (30, 26, 64)); [d.line(l, INK) for l in sign(x, y)]
for dy, dn in ((0, False), (9, True)):
    little(0, dy, lambda x, y: [[x + 2, y + 3, x + 6, y + 3], [x + 2, y + 5, x + 6, y + 5]], dn); little(9, dy, lambda x, y: [[x + 2, y + 6, x + 6, y + 6]], dn); little(18, dy, lambda x, y: [[x + 2, y + 2, x + 6, y + 6], [x + 6, y + 2, x + 2, y + 6]], dn)
little(0, 18, lambda x, y: [[x + 2, y + 2, x + 6, y + 2, x + 6, y + 6, x + 2, y + 6, x + 2, y + 2]], False); little(9, 18, lambda x, y: [[x + 2, y + 2, x + 6, y + 2, x + 6, y + 6, x + 2, y + 6, x + 2, y + 2]], True); save("titlebar", m)

m = Image.new("RGB", (136, 36)); d = ImageDraw.Draw(m)
def key(x, w, h, shape):
    for dn in (False, True):
        y = h if dn else 0; m.paste(ground(w, h, (84, 76, 156) if not dn else (32, 28, 68), (36, 30, 78) if not dn else (52, 46, 102)), (x, y)); bevel(d, x, y, w, h, dn); o = int(dn); shape(x + w // 2 + o, y + h // 2 + o)
L = lambda *p: d.polygon(p, ICE)
key(0, 23, 18, lambda x, y: (L((x + 4, y - 4), (x - 1, y), (x + 4, y + 4)), d.rectangle([x - 5, y - 4, x - 4, y + 4], ICE))); key(23, 23, 18, lambda x, y: L((x - 3, y - 5), (x + 4, y), (x - 3, y + 5))); key(46, 23, 18, lambda x, y: (d.rectangle([x - 4, y - 4, x - 2, y + 4], ICE), d.rectangle([x + 2, y - 4, x + 4, y + 4], ICE)))
key(69, 23, 18, lambda x, y: d.rectangle([x - 4, y - 4, x + 4, y + 4], ICE)); key(92, 22, 18, lambda x, y: (L((x - 4, y - 4), (x + 1, y), (x - 4, y + 4)), d.rectangle([x + 4, y - 4, x + 5, y + 4], ICE))); key(114, 22, 16, lambda x, y: (L((x, y - 5), (x + 5, y), (x - 5, y)), d.rectangle([x - 5, y + 2, x + 5, y + 3], ICE))); save("cbuttons", m)

m = Image.new("RGB", (92, 85), (20, 18, 44)); d = ImageDraw.Draw(m)
for on in (0, 1):
    for dn in (0, 1):
        y = on * 30 + dn * 15
        for x, w, s in ((0, 28, "rep"), (28, 47, "shuffle")): m.paste(ground(w, 15, (72, 64, 138), (34, 28, 74)), (x, y)); bevel(d, x, y, w, 15, bool(dn)); d.rectangle([x + 4, y + 6, x + 6, y + 8], ICE if on else (30, 26, 60)); tiny(m, s, x + 10, y + 5, INK if on else (150, 158, 210))
    for dn in (0, 1):
        for i, s in enumerate(("eq", "pl")): x, y = i * 23 + dn * 46, 61 + on * 12; m.paste(ground(23, 12, (72, 64, 138), (34, 28, 74)), (x, y)); bevel(d, x, y, 23, 12, bool(dn)); d.rectangle([x + 3, y + 5, x + 4, y + 6], ICE if on else (30, 26, 60)); tiny(m, s, x + 9, y + 3, INK if on else (150, 158, 210))
save("shufrep", m)

for name, w, x0, W in (("volume", 68, 0, 68), ("balance", 38, 9, 47)):
    m = ground(W, 433, (30, 26, 62), (30, 26, 62)); d = ImageDraw.Draw(m)
    for i in range(28):
        y, k = i * 15, i / 27; c = tuple(int(a + (b - a) * k) for a, b in zip((70, 60, 150), ICE)); well(d, x0, y + 3, w, 7)
        if name == "volume": d.rectangle([x0 + 2, y + 5, x0 + 2 + int((w - 5) * k), y + 7], c)
        else: h = int((w / 2 - 2) * k); d.rectangle([x0 + w // 2 - h, y + 5, x0 + w // 2 + h, y + 7], c)
    for x, dn in ((0, True), (15, False)): m.paste(ground(14, 11, (150, 170, 230), (70, 62, 140)), (x, 422)); bevel(d, x, 422, 14, 11, dn); d.line([x + 6, 425, x + 6, 429], INK); d.line([x + 7, 425, x + 7, 429], (40, 34, 90))
    save(name, m)
m = Image.new("RGB", (307, 10)); d = ImageDraw.Draw(m); well(d, 0, 0, 248, 10); d.line([4, 5, 243, 5], (60, 58, 120))
for x, dn in ((248, False), (278, True)): m.paste(ground(29, 10, (166, 200, 245), (74, 62, 150)), (x, 0)); bevel(d, x, 0, 29, 10, dn); [d.line([x + 10 + q * 4, 3, x + 10 + q * 4, 6], (40, 34, 90)) for q in range(3)]
save("posbar", m)
m = Image.new("RGB", (56, 24), (16, 14, 36))
for y, c in ((0, ICE), (12, (62, 66, 112))): tiny(m, "stereo", 3, y + 4, c); tiny(m, "mono", 34, y + 4, c)
save("monoster", m)
m = Image.new("RGB", (42, 9), (7, 7, 20)); d = ImageDraw.Draw(m); L((2, 1), (7, 4), (2, 7)); d.rectangle([11, 1, 12, 7], ICE); d.rectangle([15, 1, 16, 7], ICE); d.rectangle([20, 2, 25, 7], DIM); save("playpaus", m)
m = Image.new("RGB", (108, 13), (7, 7, 20)); d = ImageDraw.Draw(m)
SEG = {'a': [2, 0, 6, 0], 'b': [8, 1, 8, 5], 'c': [8, 7, 8, 11], 'd': [2, 12, 6, 12], 'e': [0, 7, 0, 11], 'f': [0, 1, 0, 5], 'g': [2, 6, 6, 6]}
for i, s in enumerate(("abcdef", "bc", "abged", "abgcd", "fgbc", "afgcd", "afgedc", "abc", "abcdefg", "abcdfg", "", "g")):
    for q in "abcdefg":
        x, y, u, v = SEG[q]; d.line([i * 9 + x, y, i * 9 + u, v], ICE if q in s else (22, 22, 48))
    if i >= 10 and i != 11: d.rectangle([i * 9, 0, i * 9 + 8, 12], (7, 7, 20))
save("nums_ex", m); save("numbers", m.crop((0, 0, 99, 13)))
m = Image.new("RGB", (155, 18), (7, 7, 20))
for r, s in enumerate(('abcdefghijklmnopqrstuvwxyz"@ ', "0123456789\u2026.:()-'!_+\\/[]^&%,=$#", '\u00e5\u00f6\u00e4?* ')):
    for i, c in enumerate(s):
        if i < 31: tiny(m, c, i * 5 + 1, r * 6, ICE)
save("text", m)

m = Image.new("RGB", (275, 315), (20, 18, 44)); w = ground(275, 116); m.paste(w); d = ImageDraw.Draw(m); stars(m, (2, 15, 272, 113), 120); bevel(d, 0, 0, 275, 116); well(d, 85, 16, 115, 21)
for i, s in enumerate(("60", "170", "310", "600", "1k", "3k", "6k", "12k", "14k", "16k")): tiny(m, s, 85 + 18 * i - len(s) * 2, 104, (150, 158, 210))
tiny(m, "pre", 23, 104, (150, 158, 210)); tiny(m, "+12", 46, 41, DIM); tiny(m, "0", 50, 67, DIM); tiny(m, "-12", 46, 93, DIM)
for y, on in ((134, True), (149, False)): t = ground(275, 14, (92, 82, 170) if on else (44, 40, 84), (34, 28, 74)); q = ImageDraw.Draw(t); bevel(q, 0, 0, 275, 14); tiny(t, "equalizer", 120, 5, INK if on else DIM); m.paste(t, (0, y))
for y, dn in ((116, False), (125, True)): little(0, y, lambda x, y: [[x + 2, y + 2, x + 6, y + 6], [x + 6, y + 2, x + 2, y + 6]], dn)
for dn in (0, 1):
    for on in (0, 1):
        for x, wd, s in ((10 + 59 * on + 118 * dn, 26, "on"), (36 + 59 * on + 118 * dn, 32, "auto")): m.paste(ground(wd, 12, (72, 64, 138), (34, 28, 74)), (x, 119)); bevel(d, x, 119, wd, 12, bool(dn)); d.rectangle([x + 4, 124, x + 5, 125], ICE if on else (30, 26, 60)); tiny(m, s, x + 9, 122, INK if on else (150, 158, 210))
for i in range(28):
    x, y = 13 + i % 14 * 15, 164 + (65 if i > 13 else 0); c = tuple(int(a + (b - a) * i / 27) for a, b in zip((110, 84, 220), ICE)); m.paste(ground(14, 63, (26, 22, 54), (26, 22, 54)), (x, y)); well(d, x + 4, y, 6, 63); d.rectangle([x + 6, y + 61 - int(58 * i / 27), x + 7, y + 61], c)
for y, dn in ((164, False), (176, True)): m.paste(ground(11, 11, (166, 200, 245), (74, 62, 150)), (0, y)); bevel(d, 0, y, 11, 11, dn); d.line([3, y + 5, 7, y + 5], (40, 34, 90)); m.paste(ground(44, 12, (72, 64, 138), (34, 28, 74)), (224, y)); bevel(d, 224, y, 44, 12, dn); tiny(m, "flat", 238, y + 3, INK)
d.rectangle([0, 294, 112, 312], (7, 7, 20)); d.line([0, 314, 112, 314], (50, 48, 100))
for y in range(19): m.paste(tuple(int(a + (b - a) * y / 18) for a, b in zip(ICE, (120, 90, 230))), [115, 294 + y, 116, 295 + y])
save("eqmain", m)

m = Image.new("RGB", (280, 186), (20, 18, 44)); d = ImageDraw.Draw(m)
for y, on in ((0, True), (21, False)):
    t = ground(204, 20, (92, 82, 170) if on else (44, 40, 84), (30, 26, 64)); m.paste(t, (0, y)); c = (120, 130, 200) if on else DIM
    for a, b in ((0, 24), (127, 151), (153, 177)): [d.line([a + (3 if a == 0 else 0), y + v, b - (14 if a == 153 else 0), y + v], c) for v in (6, 9, 12)]
    tiny(m, "playlist", 60, y + 7, INK if on else DIM); d.line([0, y, 203, y], (128, 132, 196)); d.line([0, y, 0, y + 19], (128, 132, 196)); d.line([177, y, 177, y + 19], (10, 8, 26)); little(167, y + 3, lambda x, y: [[x + 2, y + 2, x + 6, y + 6], [x + 6, y + 2, x + 2, y + 6]], False)
t = ground(25, 38, (36, 32, 76), (18, 16, 40)); m.paste(t, (179, 0)); d.line([179, 37, 203, 37], (10, 8, 26))
m.paste(ground(12, 29, (36, 32, 76), (36, 32, 76)), (0, 42)); d.line([0, 42, 0, 70], (128, 132, 196)); d.line([11, 42, 11, 70], (10, 8, 26)); m.paste(ground(20, 29, (36, 32, 76), (36, 32, 76)), (31, 42)); d.line([31, 42, 31, 70], (70, 68, 128)); d.line([50, 42, 50, 70], (10, 8, 26)); d.rectangle([36, 42, 43, 70], (12, 11, 28))
little(52, 42, lambda x, y: [[x + 2, y + 2, x + 6, y + 6], [x + 6, y + 2, x + 2, y + 6]], True)
for x, dn in ((52, False), (61, True)): m.paste(ground(8, 18, (166, 200, 245), (74, 62, 150)), (x, 53)); bevel(d, x, 53, 8, 18, dn)
m.paste(ground(125, 38, (36, 32, 76), (18, 16, 40)), (0, 72)); m.paste(ground(150, 38, (36, 32, 76), (18, 16, 40)), (126, 72)); d.line([0, 72, 0, 109, 124, 109], (10, 8, 26)); d.line([126, 109, 275, 109, 275, 72], (10, 8, 26))
for x, s in ((11, "add"), (40, "rem"), (126 + 106, "files")): bevel(d, x, 80, 25, 18, False, (66, 58, 128)); tiny(m, s, x + (25 - len(s) * 4) // 2 + 1, 87, INK)
well(d, 126 + 4, 80, 94, 12); 
for i, s in enumerate(((3, 1), (1, 0), (0, 2), (2, 2), (1, 1), (0, 0))): x, y = 126 + 6 + i * 9, 94; d.rectangle([x + 1, y + 1, x + 7, y + 7], (52, 46, 104)); L((x + 2, y + 2), (x + 6, y + 4), (x + 2, y + 6)) if i in (1, 4) else d.rectangle([x + 3, y + 3, x + 5, y + 5], ICE)
[d.line([275 - q, 108, 275, 108 - q], (120, 130, 200)) for q in (4, 8, 12)]
save("pledit", m)
out["pledit.txt"] = b"[Text]\r\nNormal=#9FB6E8\r\nCurrent=#FFFFFF\r\nNormalBG=#070714\r\nSelectedBG=#3D2F86\r\nFont=Arial\r\n"
def mix(k): return tuple(int(a + (b - a) * k) for a, b in zip((92, 66, 200), (200, 238, 255)))
out["viscolor.txt"] = "\r\n".join("%d,%d,%d" % c for c in [(7, 7, 20), (24, 24, 52)] + [mix(1 - i / 15) for i in range(16)] + [(234, 243, 255), ICE, (140, 180, 235), (120, 140, 220), (100, 100, 200), (234, 243, 255)]).encode()
with zipfile.ZipFile("web/europa.wsz", "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for n, b in sorted(out.items()): z.writestr(zipfile.ZipInfo(n, (2026, 12, 26, 0, 0, 0)), b, zipfile.ZIP_DEFLATED)
