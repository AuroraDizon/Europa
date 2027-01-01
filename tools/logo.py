"""Europa's logo: a polished silver note before the icy moon in its ring. Needs numpy, scipy and Pillow. Run from the top folder:
    python tools/logo.py [FOLDER for the big pictures]      (then tools/winres.py)
Reads tools/logo/moon.png (the moon in its ring) and moon-small.png (the moon alone); writes europa.ico, web/icon.png,
the README's logo and the Android icons."""
import os, sys
import numpy as np
from PIL import Image, ImageDraw, ImageFilter
from scipy.ndimage import distance_transform_edt, gaussian_filter
N, K = 1024, 2                                                  # worked out at this size, drawn twice as large
LO, MID, HI = np.array([.13, .14, .19]), np.array([.66, .69, .78]), np.array([1, 1, 1])

def shape(d, grow):                                             # two notes under one beam
    at = lambda x, y: ((496 + (x - 496) * grow) * K, (498 + (y - 498) * grow) * K)
    for cx, cy in ((350, 716), (666, 650)):
        side = int(260 * K * grow); m = Image.new('L', (side, side)); ImageDraw.Draw(m).ellipse([side * .077, side * .208, side * .923, side * .792], fill=255)
        d.bitmap([int(v - side / 2) for v in at(cx, cy)], m.rotate(22, Image.BICUBIC), fill=255)
    d.rectangle([at(408, 300), at(456, 700)], fill=255); d.rectangle([at(724, 234), at(772, 634)], fill=255)
    d.polygon([at(408, 272), at(772, 196), at(772, 322), at(408, 398)], fill=255)

def note(grow, edge=26):                                        # a rounded edge that mirrors a bright room, as polished metal does
    M = N * K; m = Image.new('L', (M, M)); shape(ImageDraw.Draw(m), grow); far = distance_transform_edt(np.asarray(m) > 127) / K
    t = np.clip(far / edge, 0, 1); h = gaussian_filter(edge * np.sqrt(np.clip(1 - (1 - t) ** 2, 0, 1)), 3 * K); gy, gx = np.gradient(h * K)
    nz = 1 / np.sqrt(1 + gx * gx + gy * gy); up = gy * nz * .80 + gx * nz * .45
    e = .40 + .52 * np.exp(-((up - .55) / .20) ** 2) + .20 * np.exp(-((up + .62) / .15) ** 2) - .22 * np.exp(-((up + .22) / .2) ** 2) + .10 * up
    e = np.clip(e + .10 * np.cos(np.mgrid[0:M, 0:M][0] / M * 9 + 1), 0, 1.05)[..., None]
    rgb = np.where(e < .55, LO + (MID - LO) * (e / .55), MID + (HI - MID) * np.clip((e - .55) / .5, 0, 1))
    return Image.fromarray(np.dstack([np.clip(rgb, 0, 1) * 255, np.asarray(m)]).astype('u1')).resize((N, N), Image.LANCZOS)

def logo(moon, grow, lift=1.0):
    base = Image.open(moon).convert('RGBA').resize((N, N), Image.LANCZOS); top = note(grow)
    if lift != 1: top = Image.merge('RGBA', [c.point(lambda v: min(255, int(v * lift))) for c in top.split()[:3]] + [top.getchannel('A')])
    s = Image.new('L', (N, N)); s.paste(top.getchannel('A'), (12, 18)); s = s.filter(ImageFilter.GaussianBlur(20)).point(lambda z: int(z * .75))
    dark = Image.new('RGBA', (N, N), (4, 3, 14, 0)); dark.putalpha(Image.fromarray(np.minimum(np.asarray(s), np.asarray(base.getchannel('A')))))
    return Image.alpha_composite(Image.alpha_composite(base, dark), top)

if __name__ == '__main__':
    big, planet, tiny = logo('tools/logo/moon.png', 1), logo('tools/logo/moon-small.png', 1.12), logo('tools/logo/moon-small.png', 1.3, 1.35)
    size = lambda im, s: im.resize((s, s), Image.LANCZOS)
    size(big, 384).save('web/icon.png', optimize=True); size(big, 400).save('docs/screenshots/logo.png', optimize=True)
    sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]; pics = [size(tiny if s <= 32 else big, s) for s in sizes]
    pics[-1].save('europa.ico', sizes=[(s, s) for s in sizes], append_images=pics[:-1]); os.system(f'"{sys.executable}" tools/icofix.py europa.ico')
    for d, s in (('m', 48), ('h', 72), ('xh', 96), ('xxh', 144), ('xxxh', 192)):
        ground = Image.new('RGBA', (768, 768)); ImageDraw.Draw(ground).ellipse([0, 0, 767, 767], fill=(8, 9, 25, 255)); w = 660
        ground.alpha_composite(size(big, w), ((768 - w) // 2,) * 2); size(ground, s).save(f'android/res/mipmap-{d}dpi/icon.png', optimize=True)
    old = Image.open('android/res/mipmap-xxxhdpi/fore.png').convert('RGBA'); n = old.width; w = round(n * .70)
    f = Image.new('RGBA', (n, n)); f.paste(size(big, w), ((n - w) // 2,) * 2); f.save('android/res/mipmap-xxxhdpi/fore.png', optimize=True)
    if len(sys.argv) > 1: big.save(sys.argv[1] + '/Europa logo 1024.png'); planet.save(sys.argv[1] + '/Europa planet 1024.png')
