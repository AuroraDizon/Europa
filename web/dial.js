// The player: a ring of controls wrapped round the moon.

export const C = 320, MOON = 172;
const rad = Math.PI / 180, FROM = 137, SPAN = 266, R = 206; // the song runs clockwise over the top, from lower left to lower right
export const at = (a, r) => [C + r * Math.cos(a * rad), C + r * Math.sin(a * rad)];
const arc = (a, b, r, back) => { const [x, y] = at(a, r), [u, v] = at(b, r); return `M${x.toFixed(2)} ${y.toFixed(2)}A${r} ${r} 0 ${Math.abs(b - a) > 180 ? 1 : 0} ${back ? 0 : 1} ${u.toFixed(2)} ${v.toFixed(2)}`; };
export const clock = s => { s = Math.max(0, Math.round(s || 0)); const h = s / 3600 | 0, m = (s / 60 | 0) % 60; return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s % 60).padStart(2, '0'); };

export const ICONS = {
  play: '<path d="M-6.5-10.5 11 0-6.5 10.5z"/>', pause: '<path d="M-8-10h5.4v20H-8zM2.6-10H8v20H2.6z"/>',
  prev: '<path d="M9.5-9.5-5 0 9.5 9.5zM-9-9.5h3v19h-3z"/>', next: '<path d="M-9.5-9.5 5 0-9.5 9.5zM6-9.5h3v19H6z"/>', stop: '<path d="M-8-8H8V8H-8z"/>',
  shuffle: '<path class="line" d="M-10-6h4C0-6 0 6 6 6h4M-10 6h4c2.4 0 3.7-1.7 4.8-3.7M1.2-2.3C2.3-4.3 3.6-6 6-6h4M7-9.2 10.2-6 7-2.8M7 2.8 10.2 6 7 9.2"/>',
  repeat: '<path class="line" d="M-9.5 0v-1.5a4.5 4.5 0 0 1 4.5-4.5H8.5M5.5-9.2 8.7-6 5.5-2.8M9.5 0v1.5A4.5 4.5 0 0 1 5 6H-8.5M-5.5 9.2-8.7 6l3.2-3.2"/>',
  one: '<path class="line" d="M-9.5 0v-1.5a4.5 4.5 0 0 1 4.5-4.5H8.5M5.5-9.2 8.7-6 5.5-2.8M9.5 0v1.5A4.5 4.5 0 0 1 5 6H-8.5M-5.5 9.2-8.7 6l3.2-3.2M-1.5-1.6.3-2.9V3"/>',
  loud: '<path d="M-9-3.5h3.5L-.5-8V8l-5-4.5H-9z"/><path class="line" d="M3-3.8a5.4 5.4 0 0 1 0 7.6M5.8-6.8a9.5 9.5 0 0 1 0 13.6"/>', mute: '<path d="M-9-3.5h3.5L-.5-8V8l-5-4.5H-9z"/><path class="line" d="m3.5-3 6 6m0-6-6 6"/>',
  library: '<path class="line" d="M-3 6.5v-14l10-2v13.5"/><circle class="line" cx="-5.5" cy="6.5" r="2.6"/><circle class="line" cx="4.5" cy="4.2" r="2.6"/>',
  lists: '<path class="line" d="M-9-6.5H9M-9 0H2M-9 6.5H2M6 1.5v7l5-3.5z"/>', queue: '<path class="line" d="M-9-7H9M-9-2.3H9M-9 2.4H9M-9 7.1H3"/>',
  disc: '<circle class="line" r="9.5"/><circle class="line" r="2.6"/><path class="line" d="M-6.3 0A6.3 6.3 0 0 1 0-6.3"/>',
  video: '<rect class="line" x="-10" y="-7.5" width="20" height="15" rx="3"/><path d="M-2.6-3.6 4 0-2.6 3.6z"/>', out: '<path class="line" d="M-1-7H-6A2 2 0 0 0-8-5V6A2 2 0 0 0-6 8H5A2 2 0 0 0 7 6V1M3-8H8V-3M8-8-1 1"/>',
  friends: '<circle class="line" cx="-3" cy="-4" r="3.8"/><path class="line" d="M-10 8.5c0-4.2 3-6.3 7-6.3s7 2.1 7 6.3M4-7.5a3.8 3.8 0 0 1 0 7M7 3c2 .9 3 2.7 3 5.5"/>', together: '<circle class="line" cx="-4" r="5.5"/><circle class="line" cx="4" r="5.5"/>',
  cast: '<rect class="line" x="-3.2" y="-10" width="6.4" height="11.5" rx="3.2"/><path class="line" d="M-7-2.5a7 7 0 0 0 14 0M0 4.8V9.5M-3.5 9.5h7"/>', back15: '<path class="line" d="M-7.5-6.5A9.5 9.5 0 1 1-9.5.5M-8.5-10.5l.6 4.4 4.4-.6"/><text x="0" y="3.6" font-size="9.5" font-weight="600" stroke="none">15</text>', skip30: '<path class="line" d="M7.5-6.5A9.5 9.5 0 1 0 9.5.5M8.5-10.5l-.6 4.4-4.4-.6"/><text x="0" y="3.6" font-size="9.5" font-weight="600" stroke="none">30</text>',
  radio: '<circle cx="0" cy="-2" r="2.1"/><path class="line" d="M0 .5V9.5M-4.4 2.4a6.2 6.2 0 0 1 0-8.8M4.4-6.4a6.2 6.2 0 0 1 0 8.8M-7.4 5.2a10.3 10.3 0 0 1 0-14.4M7.4-9.2a10.3 10.3 0 0 1 0 14.4"/>',
  phone: '<rect class="line" x="-5.5" y="-10" width="11" height="20" rx="2.2"/><path class="line" d="M-1.5 7h3"/>',
  eq: '<path class="line" d="M-7-9V9M0-9V9M7-9V9"/><path d="M-9.5 1.5h5v3.5h-5zM-2.5-5h5v3.5h-5zM4.5 3h5v3.5h-5z"/>',
  look: '<circle class="line" r="3.3"/><path class="line" d="M0-9.8v2.5M0 7.3v2.5M-9.8 0h2.5M7.3 0h2.5M-6.9-6.9l1.7 1.7M5.2 5.2l1.7 1.7M-6.9 6.9l1.7-1.7M5.2-5.2l1.7-1.7"/>',
  more: '<circle cx="-6" r="1.7"/><circle r="1.7"/><circle cx="6" r="1.7"/>', close: '<path class="line" d="m-6-6 12 12m0-12-12 12"/>', plus: '<path class="line" d="M0-7V7M-7 0H7"/>', grip: '<path class="line" d="M-6-3H6M-6 3H6"/>', back: '<path class="line" d="M3.5-7.5-4 0l7.5 7.5"/>',
};
export const icon = (n, size = 20) => `<svg class="i" viewBox="-12 -12 24 24" width="${size}" height="${size}" aria-hidden="true">${ICONS[n]}</svg>`;

export function dial(svg, act) {
  const btn = (id, a, r, size, name, pic, cls = '') => { const [x, y] = at(a, r); return `<g class="b ${cls}" id="d-${id}" role="button" tabindex="0" aria-label="${name}" transform="translate(${x.toFixed(1)} ${y.toFixed(1)})"><title>${name}</title><circle class="hit" r="${Math.max(size + 5, 29)}"/><circle class="disc" r="${size}"/><circle class="edge" r="${size}"/><g class="g" transform="scale(${(size / 19).toFixed(2)})">${ICONS[pic]}</g></g>`; };
  svg.innerHTML = `<defs>
    <linearGradient id="metal" x1="0" y1="0" x2=".6" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".95"/><stop offset=".28" stop-color="var(--ice)" stop-opacity=".55"/><stop offset=".55" stop-color="var(--deep2)" stop-opacity=".8"/><stop offset=".8" stop-color="#0c0a1c" stop-opacity=".9"/><stop offset="1" stop-color="var(--ice)" stop-opacity=".7"/></linearGradient>
    <radialGradient id="glass" cx=".36" cy=".24" r=".95"><stop offset="0" stop-color="#fff" stop-opacity=".22"/><stop offset=".38" stop-color="var(--deep2)" stop-opacity=".40"/><stop offset="1" stop-color="#05040f" stop-opacity=".82"/></radialGradient>
    <linearGradient id="run" gradientUnits="userSpaceOnUse" x1="100" y1="440" x2="540" y2="300"><stop offset="0" stop-color="var(--deep3)"/><stop offset=".55" stop-color="var(--ice)"/><stop offset="1" stop-color="#fff"/></linearGradient>
    <radialGradient id="pearl" cx=".36" cy=".32" r=".8"><stop offset="0" stop-color="#fff"/><stop offset=".55" stop-color="var(--ice)"/><stop offset="1" stop-color="var(--deep)"/></radialGradient>
    <filter id="soft" x="-60%" y="-60%" width="220%" height="220%"><feGaussianBlur stdDeviation="5"/></filter>
    <path id="p-title" d="${arc(205, 335, 266)}"/><path id="p-artist" d="${arc(207, 333, 242)}"/><path id="p-name" d="${arc(150, 30, 146, true)}"/></defs>
    <text class="name" aria-hidden="true"><textPath href="#p-name" startOffset="50%">EUROPA</textPath></text>
    <path class="track" d="${arc(FROM, FROM + SPAN, R)}"/><path id="d-glow" class="glow" d=""/><path id="d-run" class="run" d=""/>
    <circle id="d-knob" r="7.5" fill="url(#pearl)"/><path id="d-seek" class="seek" d="${arc(FROM, FROM + SPAN, R)}" role="slider" tabindex="0" aria-label="Place in the song" aria-valuemin="0"/>
    <text class="song" id="d-title"><textPath href="#p-title" startOffset="50%"></textPath></text><text class="who" id="d-artist"><textPath href="#p-artist" startOffset="50%"></textPath></text>
    <text class="time" id="d-now" x="${at(149, 240)[0]}" y="${at(149, 240)[1]}">0:00</text><text class="time" id="d-end" x="${at(31, 240)[0]}" y="${at(31, 240)[1]}">0:00</text>
    ${btn('shuffle', 129, 232, 19, 'Shuffle', 'shuffle', 'small')}${btn('prev', 110.5, 226, 25, 'Previous song', 'prev')}${btn('play', 90, 222, 37, 'Play', 'play', 'big')}${btn('next', 69.5, 226, 25, 'Next song', 'next')}${btn('repeat', 51, 232, 19, 'Repeat: off', 'repeat', 'small')}
    <g id="d-vol"><path class="track" d="${arc(17, -19, 272, true)}"/><path class="run" id="d-volrun" d=""/><circle id="d-volknob" r="6" fill="url(#pearl)"/><path class="seek" id="d-volhit" d="${arc(17, -19, 272, true)}" role="slider" tabindex="0" aria-label="Volume" aria-valuemin="0" aria-valuemax="100"/>${btn('mute', 24.5, 272, 14, 'Mute', 'loud', 'plain')}</g>`;
  const $ = id => svg.querySelector('#d-' + id), press = (g, fn) => { g.addEventListener('click', fn); g.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); fn(); } }); };
  for (const k of ['shuffle', 'prev', 'play', 'next', 'repeat', 'mute']) press($(k), () => act(k));
  const angle = e => { const b = svg.getBoundingClientRect(), v = svg.viewBox.baseVal, k = v.width / b.width; return Math.atan2((e.clientY - b.top) * k + v.y - C, (e.clientX - b.left) * k + v.x - C) / rad; };
  let len = 0, held = null, volume = 1;
  const show = p => { const a = FROM + SPAN * Math.min(1, Math.max(0, p || 0)), d = a > FROM + .05 ? arc(FROM, a, R) : ''; $('run').setAttribute('d', d); $('glow').setAttribute('d', d); const [x, y] = at(a, R); $('knob').setAttribute('cx', x); $('knob').setAttribute('cy', y); };
  const drag = (el, value, moving, end) => el.addEventListener('pointerdown', e => {
    if (e.button) return; el.setPointerCapture(e.pointerId); moving(value(e));
    const m = e => moving(value(e)), up = e => { el.removeEventListener('pointermove', m); el.removeEventListener('pointerup', up); el.removeEventListener('pointercancel', stop); end(value(e)); }, stop = () => { el.removeEventListener('pointermove', m); el.removeEventListener('pointerup', up); held = null; };
    el.addEventListener('pointermove', m); el.addEventListener('pointerup', up, {once: true}); el.addEventListener('pointercancel', stop, {once: true});
  });
  drag($('seek'), e => { let a = angle(e) - FROM; a = ((a % 360) + 360) % 360; return a <= SPAN ? a / SPAN : a > (360 + SPAN) / 2 ? 0 : 1; }, p => { held = p; show(p); $('now').textContent = clock(p * len); }, p => { held = null; if (len) act('seek', p * len); });
  const vol = e => Math.min(1, Math.max(0, (17 - angle(e)) / 36));
  drag($('volhit'), vol, v => act('volume', v), v => act('volume', v));
  $('seek').addEventListener('keydown', e => { const k = {ArrowRight: 5, ArrowUp: 5, ArrowLeft: -5, ArrowDown: -5, PageUp: 30, PageDown: -30}[e.key]; if (k) { e.preventDefault(); e.stopPropagation(); act('skip', k); } });
  $('volhit').addEventListener('keydown', e => { const k = {ArrowRight: .05, ArrowUp: .05, ArrowLeft: -.05, ArrowDown: -.05}[e.key]; if (k) { e.preventDefault(); e.stopPropagation(); act('volume', Math.min(1, Math.max(0, volume + k))); } });
  // text that's too long for its arc is cut off with dots
  const fit = (t, s) => { const p = t.firstElementChild, room = document.getElementById(p.getAttribute('href').slice(1)).getTotalLength() - 8; p.textContent = s; let r = [...s]; if (p.getComputedTextLength() <= room) return; r = r.slice(0, Math.max(1, Math.floor(r.length * room / p.getComputedTextLength()))); do { p.textContent = r.join('').trimEnd() + '…'; r.pop(); } while (r.length && p.getComputedTextLength() > room); };
  const face = (k, pic, name, on) => { const g = $(k); if (pic) g.querySelector('.g').innerHTML = ICONS[pic]; if (name) { g.setAttribute('aria-label', name); g.querySelector('title').textContent = name; } if (on !== undefined) { g.classList.toggle('on', on); g.setAttribute('aria-pressed', on); } };
  show(0);
  return {
    boost(on) { svg.classList.toggle('boost', on); }, song(t, who) { fit($('title'), t); fit($('artist'), who); }, face,
    time(now, l, live) { len = l; $('seek').setAttribute('aria-valuemax', Math.round(l)); $('seek').setAttribute('aria-valuenow', Math.round(now)); $('seek').setAttribute('aria-valuetext', clock(now) + ' of ' + clock(l)); if (held !== null) return; show(l ? now / l : 0); $('now').textContent = clock(now); $('end').textContent = live ? 'Live' : clock(l); },
    volume(v, mute) { volume = v; const a = 17 - 36 * v; $('volrun').setAttribute('d', v > .005 ? arc(17, a, 272, true) : ''); const [x, y] = at(a, 272); $('volknob').setAttribute('cx', x); $('volknob').setAttribute('cy', y); $('volhit').setAttribute('aria-valuenow', Math.round(v * 100)); face('mute', mute || !v ? 'mute' : 'loud', mute ? 'Sound on' : 'Mute'); svg.classList.toggle('muted', mute); },
  };
}

/** The song's sound as fine marks round the ring. */
export function bars(canvas, data, colors, level) {
  const b = canvas.clientWidth, d = Math.min(2, devicePixelRatio || 1); if (canvas.width !== Math.round(b * d)) canvas.width = canvas.height = Math.round(b * d);
  const g = canvas.getContext('2d'), k = canvas.width / 640, N = 132; g.setTransform(k, 0, 0, k, 0, 0); g.clearRect(0, 0, 640, 640); let busy = false;
  g.lineCap = 'round';
  for (let i = 0; i < N; i++) {
    const m = Math.abs(i - (N - 1) / 2) / (N / 2), bin = Math.floor(3 * Math.pow(190, 1 - m)), v = data ? Math.max(0, ((data[bin] + data[bin + 1]) / 510 - .12)) ** 1.5 : 0; // low sounds at the top would jump; they're at the ends
    level[i] = Math.max(v, (level[i] || 0) - .035); if (level[i] > .004) busy = true;
    const a = FROM + 4 + (SPAN - 8) * i / (N - 1), [x, y] = at(a, 215), [u, w] = at(a, 215 + 1.2 + 20 * level[i]);
    g.globalAlpha = .16 + .7 * Math.min(1, level[i] * 1.6); g.strokeStyle = colors[level[i] > .45 ? 1 : 0]; g.lineWidth = 1.5; g.beginPath(); g.moveTo(x, y); g.lineTo(u, w); g.stroke();
  }
  return busy;
}
