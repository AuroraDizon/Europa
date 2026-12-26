"""Makes web/europa.webp, the map of Europa, from the USGS mosaic (public domain):
https://planetarymaps.usgs.gov/mosaic/Europa_Voyager_GalileoSSI_global_mosaic_500m.tif
The mosaic is pieced together from pictures taken in different light, so the pieces are evened out, and the
poles nobody has photographed well are filled in from their surroundings.
    python tools/moon.py mosaic.tif web/europa.webp"""
import sys
import numpy as np
from PIL import Image
Image.MAX_IMAGE_PIXELS = None
W, H = 2048, 1024
im = Image.open(sys.argv[1]).convert("L").resize((W, H), Image.LANCZOS)
a = np.asarray(im).astype(np.float32) / 255
# the poles, which nobody has photographed well, are filled in like a reflection of what's next to them
north, south = int(H * 10 / 180), int(H * 158 / 180)
a[:north] = a[north:2 * north][::-1]
a[south:] = a[2 * south - H:south][::-1]
bad = a < .08

def blur(x, s):  # wide, soft, and going round the globe; done in frequency space
    p = np.concatenate([x[::-1], x, x[::-1]])
    f = np.fft.rfft2(p)
    fy, fx = np.fft.fftfreq(p.shape[0])[:, None], np.fft.rfftfreq(p.shape[1])[None]
    # a degree of longitude is narrower near the poles; close enough
    return np.fft.irfft2(f * np.exp(-2 * np.pi ** 2 * s * s * (fx * fx + fy * fy)), p.shape)[H:2 * H].astype(np.float32)

ok = 1. - blur(bad.astype(np.float32), 4).clip(0, 1); ok[bad] = 0
def local(x, s): return blur(x * ok, s) / np.maximum(blur(ok, s), 1e-3)
m = local(a, 22)
d = a - m
sd = np.sqrt(np.maximum(local(d * d, 14), 1e-7))
gain = .045 / np.maximum(sd, .016)          # noisy pieces calmer, faint ones clearer
gain = local(gain, 6)
broad = local(a, 60); wide = local(a, 11)
bump = wide - broad
base = .60 + 1.15 * np.where(bump > 0, .06 * np.tanh(bump / .06), bump) + .75 * (broad - .6)
out = base + np.clip(d * gain, -.24, .20)
out = (out - .22) / .62
Image.fromarray((out.clip(0, 1) * 255).astype(np.uint8)).save(sys.argv[2], quality=86, method=6)
print(np.percentile(out, [1, 50, 99]))
