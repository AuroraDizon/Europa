// Classic Winamp skins: the main window, the equalizer and the playlist, drawn from a skin's own pictures.

const LETTERS = ['abcdefghijklmnopqrstuvwxyz"@ ', "0123456789\u2026.:()-'!_+\\/[]^&%,=$#", '\u00e5\u00f6\u00e4?* '];
const VIS = '0,0,0 24,33,41 239,49,16 206,41,16 214,90,0 214,102,0 214,115,0 198,123,8 222,165,24 214,181,33 189,222,41 148,222,33 41,206,16 50,190,16 57,181,16 49,156,8 41,148,0 24,132,8 255,255,255 214,214,222 181,189,189 160,170,175 148,156,165 150,150,150'.split(' ').map(s => `rgb(${s})`);

async function unzip(buffer) {
  const v = new DataView(buffer), out = new Map(); let e = buffer.byteLength - 22; while (e >= 0 && v.getUint32(e, true) !== 0x06054b50) e--; if (e < 0) throw new Error('That skin is damaged.');
  let at = v.getUint32(e + 16, true);
  for (let n = v.getUint16(e + 10, true); n > 0 && v.getUint32(at, true) === 0x02014b50; n--) {
    const how = v.getUint16(at + 10, true), size = v.getUint32(at + 20, true), nl = v.getUint16(at + 28, true), place = v.getUint32(at + 42, true), name = new TextDecoder().decode(new Uint8Array(buffer, at + 46, nl)).toLowerCase().split(/[\\/]/).pop();
    const from = place + 30 + v.getUint16(place + 26, true) + v.getUint16(place + 28, true), raw = buffer.slice(from, from + size);
    if (/\.(bmp|png|txt)$/.test(name) && !out.has(name)) try { out.set(name, how ? await new Response(new Blob([raw]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer() : raw); } catch { }
    at += 46 + nl + v.getUint16(at + 30, true) + v.getUint16(at + 32, true);
  }
  return out;
}
async function pictures(buffer) {
  const files = await unzip(buffer), img = {}, txt = {};
  for (const [n, b] of files) { const k = n.replace(/\.\w+$/, ''); if (n.endsWith('.txt')) txt[k] = new TextDecoder('latin1').decode(b); else try { img[k] = await createImageBitmap(new Blob([b], {type: n.endsWith('png') ? 'image/png' : 'image/bmp'})); } catch { } }
  return {img, txt};
}

let plain; // our own skin fills in what another one leaves out
export async function wear(root, buffer, name, U) {
  const {S, act, engine} = U, mine = await pictures(buffer); plain ||= await pictures(await (await fetch('europa.wsz')).arrayBuffer());
  if (!mine.img.main) throw new Error('That skin has no pictures Europa can read.');
  const P = {...plain.img, ...mine.img}; if (!mine.img.nums_ex && mine.img.numbers) delete P.nums_ex; if (!mine.img.balance && mine.img.volume) P.balance = mine.img.volume;
  const vis = (mine.txt.viscolor || '').split('\n').map(l => l.match(/(\d+)\D+(\d+)\D+(\d+)/)).filter(Boolean).map(m => `rgb(${m[1]},${m[2]},${m[3]})`), V = vis.length >= 24 ? vis : VIS;
  const ini = k => { const m = new RegExp('^\\s*' + k + '\\s*=\\s*#?([0-9a-f]{6})', 'im').exec(mine.txt.pledit || (mine.img.pledit ? '' : plain.txt.pledit) || ''); return m && '#' + m[1]; }, color = {text: ini('Normal') || '#00ff00', now: ini('Current') || '#ffffff', bg: ini('NormalBG') || '#000000', on: ini('SelectedBG') || '#0000c6'};
  root.innerHTML = ''; root.style.background = '#05060d'; const box = document.createElement('div'); root.append(box);
  let k = Math.max(1, S.look.zoom || 2), wide = 275, tall = 232, raf = 0, down = null, scrollText = 0, dragText = '', peaks = Array(19).fill(0), drop = Array(19).fill(0), first = 0, chosen = -1, closed = false;
  const window_ = (w, h, label) => { const c = document.createElement('canvas'); c.width = w; c.height = h; c.tabIndex = 0; c.setAttribute('aria-label', label); c.style.width = w * k + 'px'; c.style.height = h * k + 'px'; box.append(c); const g = c.getContext('2d'); g.imageSmoothingEnabled = false; return {c, g}; };
  const main = window_(275, 116, 'Player'), eq = window_(275, 116, 'Equalizer'), pl = window_(wide, tall, 'Playlist');
  const put = (g, sheet, sx, sy, w, h, x, y) => { const p = P[sheet]; if (p) { const W = Math.min(w, p.width - sx), H = Math.min(h, p.height - sy); if (W > 0 && H > 0) g.drawImage(p, sx, sy, W, H, x, y, W, H); } };
  const write = (g, s, x, y, room, off = 0) => { g.save(); g.beginPath(); g.rect(x, y, room, 6); g.clip(); const l = s.toLowerCase(); for (let i = 0; i < l.length; i++) { const X = x + i * 5 - off; if (X > x + room || X < x - 5) continue; let ch = l[i], r = LETTERS.findIndex(t => t.includes(ch)); if (r < 0) { ch = ch.normalize('NFD')[0]; r = LETTERS.findIndex(t => t.includes(ch)); } if (r < 0) { ch = '?'; r = 2; } if (ch === ' ') { put(g, 'text', 150, 0, 5, 6, X, y); continue; } put(g, 'text', LETTERS[r].indexOf(ch) * 5, r * 6, 5, 6, X, y); } g.restore(); };
  const held = id => down?.id === id && down.over;
  const kind = () => !U.now() || !engine.playing && engine.time === 0 ? 'stop' : engine.playing ? 'play' : 'pause';
  const caption = () => { const t = U.now(); return t ? `${S.i + 1}. ${U.who(t)} - ${t.t} (${U.clock(U.length())})` : 'Europa'; };

  // what can be pressed in the main window: place, size, sheet, where it's drawn from, and pressed
  const KEYS = {prev: [16, 88, 23, 18, 0, 0, 0, 18], play: [39, 88, 23, 18, 23, 0, 23, 18], pause: [62, 88, 23, 18, 46, 0, 46, 18], stop: [85, 88, 23, 18, 69, 0, 69, 18], next: [108, 88, 22, 18, 92, 0, 92, 18], eject: [136, 89, 22, 16, 114, 0, 114, 16]};
  function drawMain() {
    const g = main.g; put(g, 'main', 0, 0, 275, 116, 0, 0); put(g, 'titlebar', 27, 0, 275, 14, 0, 0);
    put(g, 'titlebar', 0, held('menu') ? 9 : 0, 9, 9, 6, 3); put(g, 'titlebar', 9, held('min') ? 9 : 0, 9, 9, 244, 3); put(g, 'titlebar', held('zoom') ? 9 : 0, 18, 9, 9, 254, 3); put(g, 'titlebar', 18, held('close') ? 9 : 0, 9, 9, 264, 3);
    for (const [id, [x, y, w, h, a, b, c, d]] of Object.entries(KEYS)) put(g, 'cbuttons', held(id) ? c : a, held(id) ? d : b, w, h, x, y);
    put(g, 'shufrep', 28, (S.shuffle ? 30 : 0) + (held('shuffle') ? 15 : 0), 47, 15, 164, 89); put(g, 'shufrep', 0, (S.repeat !== 'off' ? 30 : 0) + (held('repeat') ? 15 : 0), 28, 15, 210, 89);
    put(g, 'shufrep', held('eqwin') ? 46 : 0, S.look.equalizer ? 73 : 61, 23, 12, 219, 58); put(g, 'shufrep', held('plwin') ? 69 : 23, S.look.playlist ? 73 : 61, 23, 12, 242, 58);
    const v = S.muted ? 0 : S.volume; put(g, 'volume', 0, Math.round(v * 27) * 15, 68, 13, 107, 57); if (P.volume?.height > 424) put(g, 'volume', held('volume') ? 0 : 15, 422, 14, 11, 107 + Math.round(v * 51), 58);
    const b = S.balance; put(g, 'balance', 9, Math.round(Math.abs(b) * 27) * 15, 38, 13, 177, 57); if (P.balance?.height > 424) put(g, 'balance', held('balance') ? 0 : 15, 422, 14, 11, 177 + Math.round((b + 1) * 12), 58);
    const t = U.now(), on = kind(); put(g, 'monoster', 29, on === 'stop' ? 12 : 12, 27, 12, 212, 41); put(g, 'monoster', 0, on === 'stop' ? 12 : 0, 29, 12, 239, 41); put(g, 'playpaus', {play: 0, pause: 9, stop: 18}[on], 0, 9, 9, 26, 28);
    if (t) { write(g, String(t.kbps || '').padStart(3).slice(-3), 111, 43, 15); write(g, String(Math.round((t.hz || 44100) / 1000)).padStart(2), 156, 43, 10); }
    drawTime(); drawText();
  }
  function drawTime() {
    const g = main.g, l = U.length(), p = down?.id === 'pos' ? down.value : l ? engine.time / l : 0; put(g, 'posbar', 0, 0, 248, 10, 16, 72); if (l) put(g, 'posbar', down?.id === 'pos' ? 278 : 248, 0, 29, 10, 16 + Math.round(p * 219), 72);
    put(g, 'main', 36, 26, 63, 13, 36, 26); if (kind() === 'stop') return; if (kind() === 'pause' && Date.now() % 1600 > 800) return;
    const s = Math.floor(S.left ? l - engine.time : engine.time), m = Math.min(99, s / 60 | 0), d = [m / 10 | 0, m % 10, (s % 60) / 10 | 0, s % 10], sheet = P.nums_ex ? 'nums_ex' : 'numbers'; d.forEach((n, i) => put(g, sheet, Math.max(0, n) * 9, 0, 9, 13, [48, 60, 78, 90][i], 26));
    if (S.left) P.nums_ex ? put(g, sheet, 99, 0, 9, 13, 36, 26) : put(g, sheet, 20, 6, 5, 1, 40, 32);
  }
  function drawText() { const g = main.g, s = dragText || caption(); put(g, 'main', 111, 27, 154, 6, 111, 27); if (s.length * 5 <= 154) write(g, s, 111, 27, 154); else { const all = s + '  ***  '; write(g, all + all, 111, 27, 154, dragText ? 0 : scrollText % (all.length * 5)); } }
  function drawVis() {
    const g = main.g, d = S.vis === 'off' ? null : engine.bars(); g.fillStyle = V[0]; g.fillRect(24, 43, 76, 16); g.fillStyle = V[1]; for (let y = 43; y < 59; y += 2) for (let x = 24 + (y >> 1) % 2; x < 100; x += 2) g.fillRect(x, y, 1, 1);
    if (S.vis === 'wave') { const w = engine.wave(); if (!w) return; let last; for (let x = 0; x < 76; x++) { const y = Math.max(0, Math.min(15, Math.round(8 + (w[x * 8] - 128) / 128 * 11))); g.fillStyle = V[18 + Math.min(4, Math.abs(y - 8) >> 1)]; g.fillRect(24 + x, 43 + Math.min(y, last ?? y), 1, Math.abs(y - (last ?? y)) + 1); last = y; } return; }
    for (let i = 0; i < 19; i++) { const a = Math.floor(2 * 1.36 ** i), b = Math.max(a + 1, Math.floor(2 * 1.36 ** (i + 1))); let v = 0; if (d) for (let j = a; j < b && j < 1024; j++) v = Math.max(v, d[j]); const h = Math.round((v / 255) ** 1.7 * 16); if (h >= peaks[i]) { peaks[i] = h; drop[i] = 0; } else peaks[i] = Math.max(0, peaks[i] - (drop[i] += .02)); for (let y = 0; y < h; y++) { g.fillStyle = V[Math.min(17, 2 + 15 - y)]; g.fillRect(24 + i * 4, 58 - y, 3, 1); } if (peaks[i] > .5) { g.fillStyle = V[23]; g.fillRect(24 + i * 4, 58 - Math.round(peaks[i]), 3, 1); } }
  }
  function drawEq() {
    if (!S.look.equalizer) return; const g = eq.g; put(g, 'eqmain', 0, 0, 275, 116, 0, 0); put(g, 'eqmain', 0, 134, 275, 14, 0, 0); put(g, 'eqmain', held('eqclose') ? 0 : 0, held('eqclose') ? 125 : 116, 9, 9, 264, 3);
    put(g, 'eqmain', (S.eqOn ? 69 : 10) + (held('eqon') ? 118 : 0), 119, 26, 12, 14, 18); put(g, 'eqmain', 36, 119, 32, 12, 40, 18); put(g, 'eqmain', 224, held('presets') ? 176 : 164, 44, 12, 217, 18);
    const bar = (v, x, id) => { const n = Math.round((v + 12) / 24 * 27); put(g, 'eqmain', 13 + n % 14 * 15, 164 + (n > 13 ? 65 : 0), 14, 63, x, 38); put(g, 'eqmain', 0, down?.id === id ? 176 : 164, 11, 11, x + 1, 38 + Math.round((12 - v) / 24 * 51)); };
    bar(S.pre, 21, 'pre'); S.eq.forEach((v, i) => bar(v, 78 + 18 * i, 'band' + i));
    put(g, 'eqmain', 0, 294, 113, 19, 86, 17); put(g, 'eqmain', 0, 314, 113, 1, 86, 17 + Math.round((12 - S.pre) / 24 * 18)); let last; for (let x = 0; x < 109; x++) { const p = x / 12.1, i = Math.min(9, p | 0), f = p - i, e = (1 - Math.cos(f * Math.PI)) / 2, y = Math.round((12 - (S.eq[i] * (1 - e) + (S.eq[Math.min(9, i + 1)]) * e)) / 24 * 18), t = Math.min(y, last ?? y), h = Math.abs(y - (last ?? y)) + 1; for (let q = t; q < t + h; q++) put(g, 'eqmain', 115, 294 + q, 1, 1, 88 + x, 17 + q); last = y; }
  }
  const rows = () => Math.floor((tall - 58) / 13);
  function drawList() {
    if (!S.look.playlist) return; const g = pl.g, n = S.queue.length, r = rows(); first = Math.max(0, Math.min(first, n - r)); g.fillStyle = color.bg; g.fillRect(0, 0, wide, tall);
    put(g, 'pledit', 0, 0, 25, 20, 0, 0); for (let x = 25; x < wide - 25; x += 25) put(g, 'pledit', 127, 0, 25, 20, x, 0); put(g, 'pledit', 26, 0, 100, 20, Math.floor((wide - 100) / 2), 0); put(g, 'pledit', 153, 0, 25, 20, wide - 25, 0); if (held('plclose')) put(g, 'pledit', 52, 42, 9, 9, wide - 11, 3);
    for (let y = 20; y < tall - 38; y += 29) { const h = Math.min(29, tall - 38 - y); put(g, 'pledit', 0, 42, 12, h, 0, y); put(g, 'pledit', 31, 42, 20, h, wide - 20, y); }
    for (let x = 125; x < wide - 150; x += 25) put(g, 'pledit', 179, 0, 25, 38, x, tall - 38); put(g, 'pledit', 0, 72, 125, 38, 0, tall - 38); put(g, 'pledit', 126, 72, 150, 38, wide - 150, tall - 38);
    put(g, 'pledit', down?.id === 'plscroll' ? 61 : 52, 53, 8, 18, wide - 15, 20 + Math.round((n > r ? first / (n - r) : 0) * (tall - 58 - 18)));
    let total = 0; for (const x of S.queue) total += U.song(x)?.len || 0; write(g, `${U.clock(U.song(S.queue[chosen])?.len || 0)}/${U.clock(total)}`, wide - 143, tall - 28, 90);
  }
  // the names are drawn sharp, in a layer over the enlarged pictures
  const names = document.createElement('div'); names.style.cssText = `position:absolute;overflow:hidden;pointer-events:none;font-family:Arial,"Segoe UI",sans-serif`;
  function drawNames() {
    names.hidden = !S.look.playlist; if (names.hidden) return; const n = S.queue.length; names.style.left = pl.c.offsetLeft + 12 * k + 'px'; names.style.top = pl.c.offsetTop + 21 * k + 'px'; names.style.width = (wide - 32) * k + 'px'; names.style.height = (tall - 58) * k + 'px'; names.style.fontSize = 9 * k + 'px'; names.style.lineHeight = 13 * k + 'px'; names.innerHTML = '';
    for (let i = first; i < Math.min(n, first + rows()); i++) { const t = U.song(S.queue[i]), d = document.createElement('div'), a = document.createElement('span'), b = document.createElement('span'); d.style.cssText = `display:flex;height:${13 * k}px;padding:0 ${2 * k}px;color:${i === S.i ? color.now : color.text};background:${i === chosen ? color.on : 'none'}`; a.style.cssText = 'flex:1;overflow:hidden;white-space:nowrap;text-overflow:ellipsis'; a.textContent = `${i + 1}. ${t ? U.who(t) + ' - ' + t.t : 'Not in the library now'}`; b.textContent = t?.len ? U.clock(t.len) : ''; b.style.paddingLeft = 4 * k + 'px'; d.append(a, b); names.append(d); }
  }
  function layout() { for (const [w, x, y] of [[main, 275, 116], [eq, 275, 116], [pl, wide, tall]]) { if (w.c.width !== x) w.c.width = x; if (w.c.height !== y) w.c.height = y; w.g.imageSmoothingEnabled = false; w.c.style.width = x * k + 'px'; w.c.style.height = y * k + 'px'; } eq.c.hidden = !S.look.equalizer; pl.c.hidden = !S.look.playlist;
    const left = S.look.equalizer ? 232 : 116, beside = S.look.playlist && (left + tall) * k > innerHeight && (275 + wide) * k <= innerWidth; // no room below: next to it
    pl.c.style.position = beside ? 'absolute' : ''; pl.c.style.left = beside ? 275 * k + 'px' : ''; pl.c.style.top = beside ? 0 : ''; box.style.width = beside ? (275 + wide) * k + 'px' : ''; box.style.minHeight = beside ? Math.max(left, tall) * k + 'px' : ''; draw(); }
  const resized = () => closed ? removeEventListener('resize', resized) : layout(); addEventListener('resize', resized);
  const draw = () => { if (closed) return; drawMain(); drawVis(); drawEq(); drawList(); drawNames(); };

  // pressing: each window says what's under the mouse
  const hits = (w, x, y) => {
    const is = (a, b, c, d) => x >= a && x < a + c && y >= b && y < b + d;
    if (w === main) { if (is(264, 3, 9, 9)) return 'close'; if (is(254, 3, 9, 9)) return 'zoom'; if (is(244, 3, 9, 9)) return 'min'; if (is(6, 3, 9, 9)) return 'menu'; for (const [id, [a, b, c, d]] of Object.entries(KEYS)) if (is(a, b, c, d)) return id; if (is(164, 89, 46, 15)) return 'shuffle'; if (is(210, 89, 28, 15)) return 'repeat'; if (is(219, 58, 23, 12)) return 'eqwin'; if (is(242, 58, 23, 12)) return 'plwin'; if (is(107, 57, 68, 13)) return 'volume'; if (is(177, 57, 38, 13)) return 'balance'; if (is(16, 72, 248, 10)) return 'pos'; if (is(36, 26, 63, 13)) return 'time'; if (is(24, 43, 76, 16)) return 'vis'; }
    if (w === eq) { if (is(264, 3, 9, 9)) return 'eqclose'; if (is(14, 18, 26, 12)) return 'eqon'; if (is(217, 18, 44, 12)) return 'presets'; if (is(21, 38, 14, 63)) return 'pre'; for (let i = 0; i < 10; i++) if (is(78 + 18 * i, 38, 14, 63)) return 'band' + i; }
    if (w === pl) { if (is(wide - 11, 3, 9, 9)) return 'plclose'; if (is(wide - 15, 20, 8, tall - 58)) return 'plscroll'; if (is(wide - 20, tall - 20, 20, 20)) return 'plsize'; if (is(12, 20, wide - 32, tall - 58)) return 'row'; if (is(11, tall - 30, 25, 18)) return 'pladd'; if (is(40, tall - 30, 25, 18)) return 'plrem'; if (is(wide - 44, tall - 30, 22, 18)) return 'pllist'; const b = [['prev', 0], ['play', 9], ['pause', 18], ['stop', 27], ['next', 36], ['eject', 45]].find(([, d]) => is(wide - 144 + d, tall - 16, 9, 9)); if (b) return b[0]; }
  };
  const slide = { // things that are dragged
    volume: x => { act('volume', Math.max(0, Math.min(1, (x - 107 - 7) / 51))); dragText = `Volume: ${Math.round(S.volume * 100)}%`; }, balance: x => { act('balance', Math.max(-1, Math.min(1, (x - 177 - 7) / 12 - 1))); dragText = S.balance ? `Balance: ${Math.round(Math.abs(S.balance) * 100)}% ${S.balance < 0 ? 'left' : 'right'}` : 'Balance: center'; },
    pos: x => { down.value = Math.max(0, Math.min(1, (x - 16 - 14) / 219)); dragText = `Seek to: ${U.clock(down.value * U.length())}/${U.clock(U.length())}`; }, plscroll: (x, y) => { const r = rows(); first = Math.round(Math.max(0, Math.min(1, (y - 29) / (tall - 76))) * Math.max(0, S.queue.length - r)); },
    plsize: (x, y) => { wide = 275 + 25 * Math.max(0, Math.min(16, Math.round((x + 10 - 275) / 25))); tall = 116 + 29 * Math.max(0, Math.min(16, Math.round((y + 10 - 116) / 29))); layout(); },
  };
  const band = (id, y) => { let v = Math.max(-12, Math.min(12, Math.round((12 - (y - 38 - 5) / 51 * 24) * 2) / 2)); if (Math.abs(v) < .8) v = 0; if (id === 'pre') S.pre = v; else S.eq[+id.slice(4)] = v; dragText = `${id === 'pre' ? 'Preamp' : ['60 Hz', '170 Hz', '310 Hz', '600 Hz', '1 kHz', '3 kHz', '6 kHz', '12 kHz', '14 kHz', '16 kHz'][+id.slice(4)]}: ${v > 0 ? '+' : ''}${v} dB`; U.equalize(); };
  const doIt = {
    eject: U.files, close: U.leave, min: U.leave, menu: U.leave, zoom: () => { k = k >= 4 ? 1 : k + 1; S.look.zoom = k; U.remember(); layout(); }, eqwin: () => { S.look.equalizer = !S.look.equalizer; U.remember(); layout(); }, plwin: () => { S.look.playlist = !S.look.playlist; U.remember(); layout(); }, eqclose: () => doIt.eqwin(), plclose: () => doIt.plwin(),
    eqon: () => { S.eqOn = !S.eqOn; U.equalize(); }, presets: () => { S.eq = Array(10).fill(0); S.pre = 0; U.equalize(); }, time: () => { S.left = !S.left; }, vis: () => { S.vis = {undefined: 'wave', wave: 'off', off: undefined}[S.vis]; }, pladd: U.files, pllist: U.files, plrem: () => remove(), pause: () => act('play'), play: () => engine.playing ? act('seek', 0) : act('play'),
  };
  const remove = () => { if (chosen < 0) return; if (chosen === S.i) { act('next'); if (chosen === S.i) return; } U.setQueue(S.queue.filter((_, i) => i !== chosen), chosen < S.i ? S.i - 1 : S.i); chosen = Math.min(chosen, S.queue.length - 1); draw(); };
  for (const w of [main, eq, pl]) {
    const spot = e => { const b = w.c.getBoundingClientRect(); return [(e.clientX - b.left) / k, (e.clientY - b.top) / k]; };
    w.c.addEventListener('pointerdown', e => {
      if (e.button) return; const [x, y] = spot(e), id = hits(w, x, y); if (!id) return; w.c.setPointerCapture(e.pointerId); down = {id, over: true}; if (id === 'row') { const i = first + Math.floor((y - 21) / 13); chosen = i < S.queue.length ? i : -1; }
      const go = (x, y) => { if (slide[id]) slide[id](x, y); else if (id === 'pre' || id.startsWith('band')) band(id, y); }; go(x, y); draw();
      w.c.onpointermove = e => { const [x, y] = spot(e); down.over = hits(w, x, y) === id; go(x, y); draw(); };
      w.c.onpointerup = w.c.onpointercancel = e => { w.c.onpointermove = w.c.onpointerup = w.c.onpointercancel = null; const d = down; down = null; dragText = ''; if (e.type === 'pointerup') { if (id === 'pos') act('seek', d.value * U.length()); else if (d.over && !slide[id] && id !== 'pre' && !id.startsWith('band') && id !== 'row') (doIt[id] || (() => act(id)))(); } draw(); };
    });
  }
  pl.c.addEventListener('dblclick', e => { const b = pl.c.getBoundingClientRect(), i = first + Math.floor(((e.clientY - b.top) / k - 21) / 13); if (hits(pl, (e.clientX - b.left) / k, (e.clientY - b.top) / k) === 'row' && i < S.queue.length) engine.go(i); });
  pl.c.addEventListener('wheel', e => { first += Math.sign(e.deltaY) * 3; draw(); }, {passive: true}); main.c.addEventListener('wheel', e => act('volume', Math.max(0, Math.min(1, S.volume - Math.sign(e.deltaY) * .04))), {passive: true});
  pl.c.addEventListener('keydown', e => { const n = S.queue.length; if (e.key === 'Delete') remove(); else if (e.key === 'ArrowDown') chosen = Math.min(n - 1, chosen + 1); else if (e.key === 'ArrowUp') chosen = Math.max(0, chosen - 1); else if (e.key === 'Enter' && chosen >= 0) engine.go(chosen); else return; if (chosen < first) first = chosen; if (chosen >= first + rows()) first = chosen - rows() + 1; e.preventDefault(); e.stopPropagation(); draw(); });
  box.style.cssText = 'position:relative;margin:auto'; box.append(names);
  let last = 0, textAt = 0; const tick = t => { if (closed) return; raf = requestAnimationFrame(tick); if (document.hidden || t - last < 40) return; last = t; drawVis(); drawTime(); if (t - textAt > 200) { textAt = t; scrollText += 5; drawText(); } };
  return {name, draw, start() { layout(); if (S.i > rows() - 2) first = S.i - 2; draw(); raf = requestAnimationFrame(tick); }, song() { scrollText = 0; if (S.i >= 0 && (S.i < first || S.i >= first + rows())) first = S.i; draw(); }, time() { }, list() { draw(); }, close() { closed = true; cancelAnimationFrame(raf); root.innerHTML = ''; }};
}
