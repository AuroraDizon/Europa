// The night sky: natural stars, a great many faint ones and few bright ones, in slightly different whites.

export const SKIES = {stars: 'Quiet stars', milky: 'Milky Way', nebula: 'Violet nebula', ice: 'Ice glow', black: 'Black'};
const LIGHT = ['255,255,255', '214,228,255', '236,241,255', '255,240,220', '255,222,190', '222,206,255'];
const dice = s => () => (s = s * 16807 % 2147483647) / 2147483647;

function noise(seed) {
  const r = dice(seed), t = Float32Array.from({length: 4096}, r), at = (x, y) => t[(x & 63) + (y & 63) * 64], e = k => k * k * (3 - 2 * k);
  const one = (x, y) => { const a = Math.floor(x), b = Math.floor(y), u = e(x - a), w = e(y - b); return (at(a, b) * (1 - u) + at(a + 1, b) * u) * (1 - w) + (at(a, b + 1) * (1 - u) + at(a + 1, b + 1) * u) * w; };
  return (x, y, n = 5) => { let s = 0, k = .5, all = 0; for (let i = 0; i < n; i++) { s += one(x, y) * k; all += k; k *= .5; x = x * 2.03 + 11.3; y = y * 2.03 + 5.7; } return s / all; };
}

function clouds(kind, w, h, ice, deep) { // worked out small, then stretched: it's soft anyway
  const W = 320, H = Math.max(8, Math.round(W * h / w)), c = document.createElement('canvas'); c.width = W; c.height = H;
  const g = c.getContext('2d'), px = g.createImageData(W, H), f = noise(23), rgb = x => [1, 3, 5].map(i => parseInt(x.slice(i, i + 2), 16)), a = rgb(ice), b = rgb(deep);
  for (let j = 0; j < H; j++) for (let i = 0; i < W; i++) {
    const x = i / W * 2 * Math.min(1.6, w / h), y = j / H * 2, p = (j * W + i) * 4; let k = 0, m = 0, base = [4, 5, 12];
    const n = f(x * 1.6 + 3, y * 1.6 + 9), o = f(x * 2.4 + 30 + n, y * 2.4 + 12 + n * .7, 6);
    if (kind === 'milky') { const off = (x - .9) * .55 + (y - 1) * .83 + .35 * (n - .5), band = Math.exp(-off * off * 7), dust = Math.max(0, Math.min(1, (f(x * 3 + 50, y * 3 + 8, 6) - .42) * 5)) * Math.exp(-off * off * 26); k = band * o * o * (1 - .8 * dust) * .55; m = .45 + .3 * n; }
    else if (kind === 'nebula') { k = Math.max(0, o - .30) ** 1.6 * 1.7 * (.3 + n); m = Math.max(0, Math.min(1, (n - .38) * 2.6)) * .55; }
    else if (kind === 'ice') { k = Math.exp(-((y - 2.05) ** 2) * 2.2) * (.35 + .8 * o) * .55; m = .75; }
    else if (kind === 'stars') { k = .055 * o; m = .3; }
    else base = [0, 0, 0];
    for (let q = 0; q < 3; q++) px.data[p + q] = base[q] + (b[q] * (1 - m) + a[q] * m) * k;
    px.data[p + 3] = 255;
  }
  g.putImageData(px, 0, 0); return c;
}

export function sky(canvas) {
  const g = canvas.getContext('2d'); let still, twinkle = [], look = {kind: 'stars', ice: '#9fd8ff', deep: '#4b2a8c', many: 1, move: true}, timer, w, h, d;
  function star(c, x, y, r, a, col) { const f = c.createRadialGradient(x, y, 0, x, y, r * 2.6); f.addColorStop(0, `rgba(${col},${Math.min(1, a)})`); f.addColorStop(.35, `rgba(${col},${Math.min(1, a) * .42})`); f.addColorStop(1, `rgba(${col},0)`); c.fillStyle = f; c.fillRect(x - r * 2.6, y - r * 2.6, r * 5.2, r * 5.2); }
  function paint() {
    d = Math.min(2, devicePixelRatio || 1); w = innerWidth; h = innerHeight; if (!w || !h) return;
    canvas.width = w * d; canvas.height = h * d; still = document.createElement('canvas'); still.width = w * d; still.height = h * d;
    const c = still.getContext('2d'); c.scale(d, d); c.imageSmoothingQuality = 'high'; c.drawImage(clouds(look.kind, w, h, look.ice, look.deep), 0, 0, w, h);
    const r = dice(41); twinkle = [];
    if (look.kind !== 'black') for (let i = 0, n = w * h / 850 * look.many; i < n; i++) {
      const m = r() ** 10, s = {x: r() * w, y: r() * h, r: .30 + .95 * m, a: .14 + .46 * r() ** 2.6 + .55 * m, col: LIGHT[r() * 6 | 0]};
      if (r() < .05 && twinkle.length < 90) { s.p = r() * 6.3; s.s = .5 + r() * 1.6; twinkle.push(s); } else star(c, s.x, s.y, s.r, s.a, s.col);
    }
    draw(0);
  }
  function draw(t) { g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(still, 0, 0); g.scale(d, d); for (const s of twinkle) star(g, s.x, s.y, s.r, s.a * (.7 + .5 * Math.sin(s.p + t * s.s)), s.col); }
  addEventListener('resize', () => { clearTimeout(timer); timer = setTimeout(paint, 120); });
  setInterval(() => { if (still && look.move && !document.hidden && look.kind !== 'black') draw(performance.now() / 1000); }, 90);
  return x => { if (JSON.stringify(x) !== JSON.stringify(look) || !still) { look = x; paint(); } };
}
