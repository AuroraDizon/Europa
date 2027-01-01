import {native, WebEngine, AppEngine, BANDS} from './player.js';
import {dial, bars, icon, clock} from './dial.js';
import {europa} from './moon.js';
import {sky, SKIES} from './sky.js';
import * as phone from './phone.js';
const {mine} = phone;

export const $ = (q, e = document) => e.querySelector(q);
const $$ = (q, e = document) => [...e.querySelectorAll(q)];
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => '&#' + c.charCodeAt() + ';');
const wait = ms => new Promise(r => setTimeout(r, ms));
const many = (n, w) => `${n.toLocaleString()} ${w}${n === 1 ? '' : 's'}`;
const long = s => { const m = Math.round(s / 60); return m < 60 ? m + ' min' : `${m / 60 | 0} h ${m % 60} min`; };

// ---- talking to Europa itself

const replies = new Map(); let calls = 0;
if (native) { window.europaReply = (id, status, text) => { replies.get(id)?.({status, text}); replies.delete(id); }; window.europaEvent = d => dispatchEvent(new CustomEvent('europa', {detail: d})); }
export class Trouble extends Error { constructor(m, s) { super(m); this.status = s; } }
// On a phone there are two to ask: Europa on the phone, and the computer it may be connected to. The library is the
// computer's (the phone's own songs come from Android); the other pages follow the choice above them.
const atHome = what => !!native && (/^update/.test(what) || own() && !/^(library|playlists|heard|books)/.test(what));
const base64 = async b => { const a = new Uint8Array(b instanceof Blob ? await b.arrayBuffer() : b); let s = ''; for (let i = 0; i < a.length; i += 32768) s += String.fromCharCode(...a.subarray(i, i + 32768)); return btoa(s); };
export async function api(what, body, method = body === undefined ? 'GET' : 'POST', home = atHome(what)) {
  let status, text; const raw = body instanceof Blob || body instanceof ArrayBuffer, send = body === undefined || raw ? body : JSON.stringify(body);
  if (native) ({status, text} = await (async () => { const b = raw ? await base64(body) : ''; return new Promise(r => { replies.set(++calls, r); raw ? native.sendAt(calls, home, 'api/' + what, b) : native.callAt(calls, home, method, 'api/' + what, send ?? ''); }); })());
  else try { const r = await fetch('api/' + what, {method, body: send}); status = r.status; text = await r.text(); } catch { status = 0; }
  if (!status) throw new Trouble(native ? home ? 'This part of Europa isn’t running. Close the app and open it again.' : S.linked ? 'Your music’s computer can’t be reached.' : 'For this, connect to Europa on a computer first. You can do that under More.' : 'Europa isn’t answering. Was it closed?', 0);
  let v = text; try { v = JSON.parse(text); } catch { }
  if (status >= 400) throw new Trouble(v?.error || 'That didn’t work.', status);
  return v;
}
const post = (what, body = {}) => api(what, body);
/** Playlists are kept by the computer, or on the phone when they were made there or hold a song that's only there. */
const saveList = p => native && (p.here || !p.id && (!S.linked || (p.tracks.length ? p.tracks.some(mine) : S.src === 'phone'))) ? phone.save(p) : post('playlists/save', p);
const listsFor = ids => ids.some(mine) ? S.lists.filter(p => p.here) : S.lists; // the computer doesn't know the phone's songs
async function startAgain(ids) { for (const i of ids) delete S.progress[i]; const own = ids.filter(mine), other = ids.filter(x => !mine(x)); if (own.length) phone.restart(own); if (other.length) await api('progress', {clear: other}, 'POST', false); }
async function asBook(ids, on) { if (mine(ids[0])) { phone.book(ids, on); await loadPhone(); } else await post('books', {ids, on}); await load(); }

// ---- what's known

export const THEMES = {
  europa: ['Europa', '#a6dcff', '#3d2280'], amethyst: ['Amethyst', '#d9c2ff', '#4a1583'], aurora: ['Aurora', '#a5f5df', '#14406b'], ember: ['Io', '#ffd9a0', '#7a1f3a'], rose: ['Rose ice', '#ffd0e4', '#5a1d6e'], silver: ['Silver', '#eaf0fa', '#2b3350'],
};
const LOOK = {theme: 'europa', ice: '#a6dcff', deep: '#3d2280', sky: 'stars', many: 1, twinkle: true, spin: 1, bars: true, art: false, plain: false, glass: .62, skin: '', zoom: 2, playlist: true, equalizer: false};
export const S = {tracks: [], by: new Map(), lists: [], queue: [], base: [], i: -1, shuffle: false, repeat: 'off', volume: .8, muted: false, balance: 0, eqOn: false, boost: 1, eq: Array(10).fill(0), pre: 0, look: {...LOOK}, tab: '', browser: '', popout: true, speed: 1, progress: {}, onAir: {}, ctx: '', asked: false, noUpdates: false, ordered: true, vloop: 'off', view: 'songs', sort: 'album', /* only what a phone may do */ remote: false, /* a phone or a browser, not Europa’s own window */ web: false, /* the other Europa whose music this is */ far: null, windows: false, version: '', scanning: false, kept: new Set(), /* on a phone: is there a computer, whose songs the library shows, and the songs of both */ linked: false, /* is that computer the home of this phone’s owner, so that all of theirs is the same here */ home: false, src: 'server', mine: [], theirs: []};
window.S = S;
const REMEMBER = ['queue', 'base', 'i', 'shuffle', 'repeat', 'volume', 'muted', 'balance', 'boost', 'eqOn', 'eq', 'pre', 'look', 'view', 'sort', 'browser', 'popout', 'speed', 'ctx', 'asked', 'noUpdates', 'ordered', 'vloop'];
let saver;
function order() { if (native && engine) native.order(S.shuffle, JSON.stringify(S.base)); }
export function remember() { order(); clearTimeout(saver); saver = setTimeout(keep, 700); }
function keep() { if (S.moving) return; const own = friendPart?.own(), v = Object.fromEntries(REMEMBER.map(k => [k, S[k]])); v.at = engine?.time || 0; if (own) Object.assign(v, own); if (S.web) localStorage.setItem('europa.v1', JSON.stringify(v)); else return post('settings', v).catch(() => { }); }
function recall(v) {
  for (const k of REMEMBER) if (v?.[k] !== undefined && v[k] !== null && typeof v[k] === typeof S[k]) S[k] = v[k];
  if (v && Object.keys(v).length && !v.ordered && S.sort === 'title') S.sort = 'album'; // by title was only the old default
  S.look = {...LOOK, ...v?.look}; if (S.eq.length !== 10) S.eq = Array(10).fill(0);
}

/** A phone that's showing what's its own: Europa runs on it, as on a computer. */
export const own = () => !!native && (S.src === 'phone' || S.home);
export const song = id => S.by.get(id);
export const now = () => song(S.queue[S.i]);
export const who = t => t?.a || t?.aa || t?.al || 'Unknown artist';
const cover = (t, small = true) => t.far && !t.own ? `api/friends/cover?f=${t.id.split('_')[1]}&id=${t.id.split('_')[2]}` : `api/cover?id=${t.id}${small ? '&s=small' : ''}`;
export const isTalk = t => !!(t?.b || t?.r), resumeAt = id => { const p = S.progress[id]; return p && !p.done && p.pos > 15 && isTalk(song(id)) ? Math.max(0, p.pos - 3) : 0; };
const pic = (t, size = 26) => `<span class="cover">${t?.c ? `<img src="${cover(t)}" loading="lazy" alt="">` : icon('library', size)}</span>`;

// ---- small things on the screen

let toastTimer;
/** Something to know; with undo, also a button that takes it back. */
export function toast(s, undo) { const t = $('#toast'); t.textContent = s; if (undo) { const b = document.createElement('button'); b.className = 'btn'; b.textContent = 'Undo'; b.onclick = () => { t.classList.remove('on'); guard(undo)(); }; t.append(b); } t.classList.add('on'); clearTimeout(toastTimer); toastTimer = setTimeout(() => t.classList.remove('on'), 4200); }
const troubles = []; // the last errors, for a report
const noteTrouble = (text, where = '') => { const s = tidy(text + (where ? ' (' + where + ')' : '')); if (troubles.at(-1) !== s) troubles.push(s); if (troubles.length > 5) troubles.shift(); };
/** Without names, addresses and places: a report is public. */
export const tidy = s => String(s).replace(/[“"][^”"]*[”"]/g, '“…”').replace(/https?:\/\/\S+/g, m => /^https?:\/\/[^/]+\/(\w+\.js[\d:]*)/.exec(m)?.[1] || '(address)').replace(/\b\d{1,3}(\.\d{1,3}){3}(:\d+)?\b/g, '(address)').replace(/\b[A-Za-z]:[\\/].*?(?=$|[,;)\n]|: )/g, '(folder)').replace(/(^|[\s(])(\/[^\s/]+){2,}.*?(?=$|[,;)\n]|: )/g, '$1(folder)').slice(0, 220);
addEventListener('error', e => { if (e.message) noteTrouble(e.message, (e.filename || '').split('/').pop() + ':' + e.lineno); }); addEventListener('unhandledrejection', e => noteTrouble(e.reason?.message || e.reason));
const oops = e => { noteTrouble(e.message || e, e instanceof Trouble ? '' : /\w+\.js:\d+/.exec(e.stack || '')?.[0]); toast(e.message || 'That didn’t work.'); };
const guard = fn => async (...a) => { try { return await fn(...a); } catch (e) { oops(e); } };

function menu(e, items) {
  const m = $('#menu'), last = document.activeElement; m.innerHTML = items.map((x, i) => x ? `<button role="menuitem" data-i="${i}">${esc(x[0])}</button>` : '<hr>').join(''); m.hidden = false;
  const b = e.currentTarget?.getBoundingClientRect?.() || {left: e.clientX, bottom: e.clientY, top: e.clientY, right: e.clientX}, x = e.type === 'contextmenu' ? e.clientX : b.right - m.offsetWidth, y = e.type === 'contextmenu' ? e.clientY : b.bottom + 4;
  m.style.left = Math.max(8, Math.min(x, innerWidth - m.offsetWidth - 8)) + 'px'; m.style.top = Math.max(8, y + m.offsetHeight > innerHeight - 8 ? (e.type === 'contextmenu' ? y : b.top) - m.offsetHeight - 4 : y) + 'px';
  const close = () => { m.hidden = true; removeEventListener('pointerdown', out, true); removeEventListener('keydown', key, true); last?.focus?.({preventScroll: true}); };
  const out = e => { if (!m.contains(e.target)) close(); }, key = e => { const all = $$('button', m), i = all.indexOf(document.activeElement); if (e.key === 'Escape') close(); else if (e.key === 'ArrowDown') all[(i + 1) % all.length].focus(); else if (e.key === 'ArrowUp') all[(i + all.length - 1) % all.length].focus(); else return; e.preventDefault(); e.stopPropagation(); };
  m.onclick = ev => { const i = ev.target.dataset.i; if (i !== undefined) { close(); guard(items[i][1])(); } }; setTimeout(() => addEventListener('pointerdown', out, true)); addEventListener('keydown', key, true); $('button', m).focus({preventScroll: true});
}
function ask(title, text, {value, yes = 'OK', plain, long} = {}) {
  const d = $('#ask'), f = $('form', d); f.innerHTML = `<h2>${esc(title)}</h2>${text ? `<p>${esc(text)}</p>` : ''}${long ? `<textarea name="v" rows="5" spellcheck="false" aria-label="${esc(title)}">${esc(value)}</textarea>` : value !== undefined ? `<input type="text" name="v" aria-label="${esc(title)}" value="${esc(value)}" maxlength="400" style="margin-top:12px">` : ''}<div class="row">${plain ? '' : '<button class="btn" value="no" type="button">Cancel</button>'}<button class="btn main" value="yes">${esc(yes)}</button></div>`;
  $('[value=no]', f)?.addEventListener('click', () => d.close('no')); d.returnValue = 'no'; d.showModal(); if (value !== undefined) $('[name=v]', f).select();
  return new Promise(r => d.addEventListener('close', () => r(d.returnValue === 'yes' ? value !== undefined ? $('[name=v]', f).value.trim() || null : true : null), {once: true}));
}
function pick(accept, multiple) { const f = $('#file'); f.accept = accept; f.multiple = !!multiple; f.value = ''; return new Promise(r => { f.onchange = () => r([...f.files]); f.click(); }); }

// ---- playing

export let engine; let ring, winamp = null, heard = null, holdTimer;
const about = id => { const t = song(id); return {id, t: t?.t || '', a: who(t), by: t?.a || t?.aa || '', al: t?.al || '', c: !!t?.c && !S.look.plain, len: Math.round((t?.len || 0) * 1000), f: t?.f || '', r: isTalk(t), h: !!t?.h, at: Math.round(resumeAt(id) * 1000)}; };

const keyOf = ids => ids.length ? `${ids.length} ${ids[0]} ${ids.at(-1)}` : '-';
/** The big Play button of what's on is a Pause button. */
function heads() { const on = engine.playing; $$('#body [data-k3]').forEach(x => { const p = S.shuffle && S.i >= 0 && x.dataset.k3 === S.ctx; x.classList.toggle('lit', p); x.setAttribute('aria-pressed', p); x.title = p ? 'Shuffle is on. Press to play in order.' : 'Play in a mixed order'; }); $$('#body [data-k2]').forEach(x => { const p = on && x.dataset.k2 === S.ctx && !videoPart?.showing()?.playing; if (x.dataset.on !== String(p)) { x.dataset.on = p; x.innerHTML = `${icon(p ? 'pause' : 'play', 15)}${p ? 'Pause' : 'Play'}`; } }); }
export function play(ids, i = 0, from = 0) {
  if (!ids.length) return; if (friendPart?.guest()) { leaveRoom(); toast('You left the room to play your own music.'); } S.ctx = keyOf(ids); S.base = [...ids]; S.queue = [...ids];
  if (S.shuffle) { const first = ids[i]; S.queue.splice(i, 1); mix(S.queue); S.queue.unshift(first); i = 0; }
  S.i = i; engine.set(S.queue, i, true, from); remember(); refresh('queue');
}
const mix = a => { for (let i = a.length - 1; i > 0; i--) { const j = Math.random() * (i + 1) | 0; [a[i], a[j]] = [a[j], a[i]]; } return a; };
function shuffle() {
  S.shuffle = !S.shuffle; const id = S.queue[S.i];
  if (S.shuffle) { const rest = S.queue.filter((_, k) => k !== S.i); if (id) S.queue = [id, ...mix(rest)]; S.i = id ? 0 : -1; }
  else { const have = [...S.queue], order = S.base.filter(x => { const k = have.indexOf(x); if (k < 0) return false; have.splice(k, 1); return true; }); S.queue = [...order, ...have]; S.i = S.queue.indexOf(id); }
  engine.relist(S.queue, S.i); buttons(); remember(); refresh('queue');
}
export function setQueue(q, i) { if (friendPart?.guest()) return toast('Leave the room first. The host chooses what plays.'); S.queue = q; S.i = i; engine.relist(q, i); remember(); refresh('queue'); }
function add(ids, next) {
  if (!S.queue.length) { play(ids); return; }
  const q = [...S.queue]; q.splice(next ? S.i + 1 : q.length, 0, ...ids); S.base.push(...ids); setQueue(q, S.i); toast(`${ids.length === 1 ? '“' + song(ids[0]).t + '”' : many(ids.length, 'song')} ${next ? 'will play next' : 'added to the queue'}.`);
}
export function act(what, v) {
  if (now()?.live && (what === 'seek' || what === 'skip')) return; if (now()?.live && what === 'prev' && S.i > 0) return engine.go(S.i - 1);
  if (isTalk(now()) && !friendPart?.guest()) { if (what === 'shuffle') return act('skip', -15); if (what === 'repeat') return act('skip', 30); }
  if (friendPart?.guest()) { const w = {skip: 'seek', stop: 'pause', play: engine.playing ? 'pause' : 'play'}[what] || what; if (['play', 'pause', 'next', 'prev', 'seek'].includes(w)) { friendPart.steer(w, what === 'skip' ? Math.max(0, engine.time + v) : v || 0); return; } if (w === 'shuffle' || w === 'repeat') return toast('The host decides that.'); }
  if (what === 'play') { if (S.i < 0) { const ids = shown().length ? shown() : songs('title').map(t => t.id); if (ids.length) play(ids); else open('library'); } else engine.playing ? engine.pause() : engine.play(); }
  else if (what === 'pause') engine.pause(); else if (what === 'stop') engine.stop();
  else if (what === 'next') { if (S.i + 1 < S.queue.length) engine.go(S.i + 1); else if (S.queue.length && S.repeat !== 'off') engine.go(0); else engine.stop(); }
  else if (what === 'prev') { if (engine.time > 4 || S.i <= 0 && S.repeat !== 'all') engine.seek(0); else if (S.queue.length) engine.go(S.i > 0 ? S.i - 1 : S.queue.length - 1); }
  else if (what === 'seek') engine.seek(v); else if (what === 'skip') engine.seek(Math.max(0, Math.min(length() - .5, engine.time + v)));
  else if (what === 'shuffle') { shuffle(); toast(S.shuffle ? 'Shuffle is on.' : 'Shuffle is off.'); }
  else if (what === 'repeat') { S.repeat = {off: 'all', all: 'one', one: 'off'}[S.repeat]; engine.repeat(S.repeat); toast({off: 'Repeat is off.', all: 'Repeating all songs.', one: 'Repeating this song.'}[S.repeat]); }
  else if (what === 'volume') { S.volume = v; S.muted = false; engine.volume(v); } else if (what === 'mute') { S.muted = !S.muted; engine.volume(S.muted ? 0 : S.volume); }
  else if (what === 'balance') { S.balance = Math.abs(v) < .08 ? 0 : v; engine.balance(S.balance); }
  buttons(); remember();
}
export const length = () => engine.length || now()?.len || 0;
function boost(v) { S.boost = Math.max(1, Math.min(2, +v || 1)); engine.boost(S.boost); ring.boost(S.boost > 1); }
function equalize() { engine.eq(S.eqOn, S.eq, S.pre); remember(); winamp?.draw(); }

function buttons() {
  heads();
  const p = engine.playing; ring.face('play', p ? 'pause' : 'play', p ? 'Pause' : 'Play'); const k = isTalk(now()); ring.face('shuffle', k ? 'back15' : 'shuffle', k ? 'Back 15 seconds' : 'Shuffle', !k && S.shuffle);
  k ? ring.face('repeat', 'skip30', 'Forward 30 seconds', false) : ring.face('repeat', S.repeat === 'one' ? 'one' : 'repeat', 'Repeat: ' + {off: 'off', all: 'all songs', one: 'this song'}[S.repeat], S.repeat !== 'off'); ring.volume(S.volume, S.muted); $('#mini .go') && ($('#mini .go').innerHTML = icon(p ? 'pause' : 'play', 22)); winamp?.draw();
}
// the small player on top of other windows (Windows only): Europa is told what's on, and draws it itself
let popped = '', popTimer;
function popout() { if (S.web || !S.windows) return; clearTimeout(popTimer); popTimer = setTimeout(() => {
  const v = videoPart?.showing(), t = now(), s = v && (v.playing || !engine.playing) ? {...v, song: '', video: S.look.plain ? '' : v.video} : t ? {title: t.live && S.onAir[t.id] || t.t, who: t.live && S.onAir[t.id] ? t.t : who(t), live: !!t.live, song: t.c && !S.look.plain && (!t.far || t.own) ? t.id : '', video: '', playing: engine.playing, pos: engine.time, len: length()} : {title: ''}, x = {on: S.popout, ice: S.look.ice, deep: S.look.deep, ...s}, k = JSON.stringify({...x, pos: Math.round(x.pos - (x.playing ? performance.now() / 1000 : 0))});
  if (k !== popped) { popped = k; post('popout', x).catch(() => { popped = ''; }); } }, 60); }
function popped_(what) { const v = videoPart?.showing(); if (friendPart?.guest()) return v && what === 'play' ? friendPart.steer(v.playing ? 'pause' : 'play', 0, v.pos) : act(what); if (v && (v.playing || !engine.playing)) videoPart.act(what); else act(what); }
function tell(what, x) {
  noted();
  if (what === 'song') { toldAt = Date.now(); const back = S.i; S.i = engine.i; heard = {id: S.queue[S.i], at: Date.now() / 1000 | 0, sum: 0, last: null, told: false, sent: false}; if (back !== S.i) remember(); songChanged(); }
  else if (what === 'waiting') { engine.waited = true; const t = now(); if (t) ring.song(t.t, 'Connecting…'); }
  else if (what === 'broken') { const t = song(x); toast(`“${t?.t || 'This song'}” can’t be played.`); if (!native) fetch(engine.url(x), {headers: {Range: 'bytes=0-0'}}).then(async r => { if (r.status >= 400) toast((await r.json()).error); }).catch(() => { }); }
  else { if (what === 'state') { buttons(); if (engine.playing) videoPart?.close(); } progress(); listen(); }
  if (what === 'end') { const t = now(); if (isTalk(t) && !native) { const l = length() || t.len || 1; S.progress[t.id] = {pos: l, len: l, done: true}; post('progress', {id: t.id, pos: l, len: l}).catch(() => { }); } buttons(); heard = {id: S.queue[S.i], at: Date.now() / 1000 | 0, sum: 0, last: null, sent: false}; }
}
// Counts what's really been listened to. The Android app does this itself, since it plays on without the page.
let toldAt = 0; function mark_() { const t = now(); if (native || !isTalk(t) || t.far || !engine.time) return; toldAt = Date.now(); const p = {pos: engine.time, len: length()}; S.progress[t.id] = {...p, done: p.len > 0 && p.pos > p.len - Math.max(20, p.len * .015)}; post('progress', {id: t.id, ...p}).catch(() => { }); }
function listen() {
  if (engine.playing ? Date.now() - toldAt > 12000 : toldAt && Date.now() - toldAt > 900) { mark_(); if (!engine.playing) toldAt = 0; }
  if (native || !heard || isTalk(now()) || now()?.live) return; const t = engine.time;
  if (!engine.playing) { heard.last = null; return; }
  if (!heard.told) { heard.told = true; heard.at = Date.now() / 1000 | 0; report({id: heard.id, now: true}); }
  if (heard.last !== null && t > heard.last && t - heard.last < 3) heard.sum += t - heard.last; heard.last = t;
  if (!heard.sent && heard.sum >= Math.min(240, (length() || 1e9) / 2)) { heard.sent = true; report({id: heard.id, at: heard.at}); }
  if (heard.sent && t < 1 && heard.sum > 2) heard = {id: heard.id, at: Date.now() / 1000 | 0, sum: 0, last: t, told: false, sent: false}; // the same song once more
}
async function report(x) {
  let q = []; try { q = JSON.parse(localStorage.getItem('europa.heard') || '[]'); } catch { }
  if (!x.now) { q.push(x); localStorage.setItem('europa.heard', JSON.stringify(q.slice(-500))); }
  try { await post('heard', x.now ? [x] : q); if (!x.now) { const left = JSON.parse(localStorage.getItem('europa.heard') || '[]').filter(y => !q.some(z => z.id === y.id && z.at === y.at)); localStorage.setItem('europa.heard', JSON.stringify(left)); } } catch { }
}
let airTimer; function onAirNow(id) { radioPart?.said(id); const t = now(); if (t?.id !== id) return; ring.song(t.t, S.onAir[id] || t.a); if (!native && navigator.mediaSession?.metadata) navigator.mediaSession.metadata.artist = S.onAir[id] || t.a; noted(); }
const under = t => t?.live && S.onAir[t.id] ? S.onAir[t.id] : t ? who(t) + (t.al && t.al !== who(t) ? ' · ' + t.al : '') : 'Choose something to play';
let slowFor = 0; // half seconds that a song has kept us waiting
function waiting() { const w = engine.waiting; if (!w && slowFor < 2) { slowFor = 0; return; } slowFor = w ? slowFor + 1 : 0; const t = now(); if (!slowFor) ring.song(t ? t.t : 'Europa', under(t)); else if (slowFor === 2) ring.song(t ? t.t : 'Europa', 'Loading…'); else if (slowFor === 20) ring.song(t ? t.t : 'Europa', 'Still loading…'); }
function songChanged() {
  slowFor = 0;
  const t = now(); if (native && t?.c && mine(t.id) && !t.seen) { t.seen = true; const i = new Image(); i.onerror = () => { t.c = false; if (now() === t) songChanged(); }; i.src = cover(t); } clearInterval(airTimer); if (t?.live && S.web) { const f = () => engine.playing && api('radio/now?id=' + t.id, undefined, 'GET', native ? !!t.h : false).then(x => { if (x.title && S.onAir[t.id] !== x.title) { S.onAir[t.id] = x.title; if (now()?.id === t.id) onAirNow(t.id); } }).catch(() => { }); setTimeout(f, 3000); airTimer = setInterval(f, 15000); } engine.rate(isTalk(t) ? S.speed : 1); engine.repeat(isTalk(t) || t?.far ? 'off' : S.repeat); buttons(); ring.song(t ? t.t : 'Europa', under(t));
  const a = $('#art'); const art = !!t?.c && !S.look.plain; a.classList.toggle('has', art); $('.name').classList.toggle('over', art); if (t?.c && S.look.art) a.style.backgroundImage = `url("${cover(t, false)}")`;
  const m = $('#mini'); m.hidden = !t; if (t) { m.innerHTML = `${pic(t, 20)}<button class="txt" style="text-align:left"><b>${esc(t.t)}</b><small>${esc(who(t))}</small></button><button class="icon go" aria-label="Play or pause">${icon(engine.playing ? 'pause' : 'play', 22)}</button><button class="icon nx" aria-label="Next song">${icon('next')}</button>`; $('.go', m).onclick = () => act('play'); $('.nx', m).onclick = () => act('next'); $('.txt', m).onclick = () => open(''); }
  if (t?.far) $('.name').classList.toggle('over', false);
  if (!native && 'mediaSession' in navigator) navigator.mediaSession.metadata = t ? new MediaMetadata({title: t.t, artist: who(t), album: t.al || '', artwork: S.look.plain ? [{src: new URL('icon.png', location.href).href, type: 'image/png'}] : t.c ? [{src: new URL(cover(t), location.href).href, sizes: '256x256', type: 'image/jpeg'}] : []}) : null;
  $$('.song-row').forEach(mark); $$('.ep').forEach(r => r.classList.toggle('on', r.dataset.id === S.queue[S.i])); progress(); winamp?.song();
}
const mark = r => { const on = r.dataset.q !== undefined ? +r.dataset.q === S.i : r.dataset.id === S.queue[S.i]; r.classList.toggle('on', on); if (on) r.setAttribute('aria-current', 'true'); else r.removeAttribute('aria-current'); };
function progress() { ring.time(engine.time, now()?.live ? 0 : length(), now()?.live); winamp?.time(); }

// ---- the panel

const slim = () => innerWidth <= 760;
const sharing_ = () => slim() && !S.web; // Europa's own window made narrow has too many places for one row: podcasts and radio share one
const TABS = () => [['library', 'Library', 'library'], ['lists', 'Playlists', 'lists'], ['queue', 'Queue', 'queue'], ['videos', 'Videos', 'video'], ['podcasts', 'Podcasts', 'cast'], ...(sharing_() ? [] : [['radio', 'Radio', 'radio']]), ['friends', 'Friends', 'friends'], ...(S.remote || S.far ? [] : [['disc', 'CD', 'disc']]), ...(S.remote ? [] : [['phone', 'Phone', 'phone']]), ...(native ? [] : [['eq', 'Sound', 'eq']]), ['look', native ? 'More' : 'Settings', 'look']];
function tabs() { $('#tabs').innerHTML = TABS().map(([k, n, i]) => `<button data-tab="${k}" class="${S.tab === k || k === 'podcasts' && S.tab === 'radio' && sharing_() ? 'on' : ''}" aria-pressed="${S.tab === k}">${icon(i, 24)}<span>${n}</span></button>`).join(''); }
/** One step back inside a page; says whether there was one. */
function stepBack() { const p = {radio: radioPart, podcasts: podPart, friends: friendPart, videos: videoPart}[S.tab]; if (p?.back()) return true; if (S.arg) { open(S.tab); return true; } return false; }
export function open(tab, arg) {
  const v = videoPart?.showing(); if (v && !v.playing && /^(library|lists|queue|podcasts|radio)$/.test(tab) && !friendPart?.inRoom()) videoPart.close(); // back to the music
  S.tab = tab; S.arg = arg; document.body.classList.toggle('open', !!tab); $('#panel').hidden = !tab; tabs(); draw();
  if (native) native.depth(tab ? arg ? 2 : 1 : 0);
}
/** Above the pages of a phone with a computer: whose they are. */
function whose() {
  let w = $('#whose'); if (!native) return; if (!w) { w = document.createElement('div'); w.id = 'whose'; $('#body').before(w); w.onclick = e => { const k = e.target.dataset.src; if (k && k !== S.src) { source(k); S.arg = null; draw(); if (friendPart) friendPart.changed(); } }; }
  w.hidden = !S.linked || !(S.home ? /^library$/ : /^(library|videos|podcasts|radio|friends)$/).test(S.tab) || !!S.arg?.s; w.innerHTML = w.hidden ? '' : `<div class="seg" role="group" aria-label="Whose">${[['phone', 'This phone'], ['server', 'My computer']].map(([k, n]) => `<button data-src="${k}" class="${S.src === k ? 'on' : ''}" aria-pressed="${S.src === k}">${n}</button>`).join('')}</div>`;
}
function draw() {
  if (!S.tab) return; whose(); clearInterval(draw.timer); const b = $('#body'); b.innerHTML = ''; b.onscroll = b.onclick = b.oninput = b.onchange = null; /* what the page before listened to */ b.scrollTop = 0; shownIDs = [];
  $('#title').textContent = {library: 'Library', lists: 'Playlists', queue: 'Queue', videos: 'Videos', friends: 'Friends', podcasts: 'Podcasts', radio: 'Radio', disc: 'CDs', phone: 'Phone & sharing', eq: 'Sound', look: native ? 'More' : 'Settings'}[S.tab];
  ({library: drawLibrary, lists: drawLists, queue: drawQueue, videos: () => drawVideos(b), friends: () => drawFriends(b), podcasts: () => drawPodcasts(b), radio: () => drawRadio(b), disc: () => drawDisc(b), phone: drawPhone, eq: drawSound, look: drawLook})[S.tab](b);
}
const refresh = (...t) => { if (t.includes(S.tab)) { const y = $('#body').scrollTop; draw(); $('#body').scrollTop = y; } if (t.includes('queue')) winamp?.list(); };
let shownIDs = []; const shown = () => shownIDs;

const text = new Intl.Collator(undefined, {numeric: true, sensitivity: 'base'}), bare = s => String(s || '').replace(/^(the|a|an) /i, '');
const inAlbum = (a, b) => (a.d || 0) - (b.d || 0) || (a.n || 1e4) - (b.n || 1e4) || (S.order.get(a.id) ?? 0) - (S.order.get(b.id) ?? 0); // without numbers, the order of the files
export function songs(sort, books) {
  const l = S.tracks.filter(t => !t.loose && !!t.b === !!books);
  return l.sort({title: (a, b) => text.compare(a.t, b.t), artist: (a, b) => text.compare(bare(who(a)), bare(who(b))) || text.compare(a.al, b.al) || inAlbum(a, b), album: (a, b) => text.compare(bare(a.al), bare(b.al)) || inAlbum(a, b), new: (a, b) => (b.at || 0) - (a.at || 0) || text.compare(a.al, b.al) || inAlbum(a, b)}[sort]);
}
const albums = books => { const m = new Map(); for (const t of songs('album', books)) { const k = (t.al || '') + '\0' + (t.aa || (t.al ? '' : who(t))); let a = m.get(k); if (!a) m.set(k, a = {key: k, name: t.al || 'No album', who: t.aa || '', y: t.y, s: []}); a.s.push(t); } for (const a of m.values()) if (!a.who) { const w = new Set(a.s.map(who)); a.who = w.size === 1 ? [...w][0] : 'Various artists'; } return [...m.values()]; };
const artists = () => { const m = new Map(); for (const t of songs('album')) { const w = t.aa && t.aa !== 'Various Artists' ? t.aa : who(t), k = w.toLowerCase(); if (!m.has(k)) m.set(k, {name: w, s: []}); m.get(k).s.push(t); } return [...m.values()].sort((a, b) => text.compare(bare(a.name), bare(b.name))); };

const out = o => o.remove ? `<button class="icon out" aria-label="${o.removeName}" title="${o.removeName}">${icon('close', 18)}</button>` : '';
function row(id, k, o = {}) {
  const t = song(id), r = document.createElement('div'); r.className = 'song-row'; r.tabIndex = 0; r.setAttribute('role', 'button'); r.dataset.id = id; if (o.queue) r.dataset.q = k;
  if (!t) { r.innerHTML = `${o.move ? `<span class="grip" aria-hidden="true">${icon('grip', 18)}</span>` : ''}<span class="txt"><b style="color:var(--faint)">Not in the library now</b></span>${out(o)}<button class="icon more" aria-label="More">${icon('more')}</button>`; }
  else r.innerHTML = `${o.move ? `<span class="grip" title="Drag to move">${icon('grip', 18)}</span>` : ''}${o.numbers ? `<span class="no">${t.n || ''}</span>` : pic(t, 18)}<span class="txt"><b>${esc(t.t)}</b><small>${esc(o.sub ? o.sub(t, k) : [who(t), !o.numbers && t.al !== who(t) && t.al].filter(Boolean).join(' · '))}</small></span>${S.kept.has(id) ? '<span class="kept" title="Kept on this phone">●</span>' : ''}<time>${t.len ? clock(t.len) : ''}</time>${out(o)}<button class="icon more" aria-label="More about ${esc(t.t)}">${icon('more')}</button>`;
  const go = () => o.play ? o.play(k) : t && play(o.ids, k);
  r.onclick = e => { if (e.target.closest('.out')) o.remove(k); else if (!e.target.closest('.more,.grip')) go(); }; r.onkeydown = e => { if (e.key === 'Enter' && e.target === r) go(); else if (e.key === 'Delete' && o.remove) o.remove(k); else if (e.altKey && o.move && /^Arrow(Up|Down)$/.test(e.key)) { e.preventDefault(); const to = k + (e.key === 'ArrowUp' ? -1 : 1); if (to >= 0 && to < o.ids.length) { o.move(k, to); setTimeout(() => $$('.song-row').find(x => +x.dataset.k === to)?.focus()); } } };
  r.dataset.k = k; const m = e => { e.preventDefault(); menu(e, songMenu([id], k, o)); }; $('.more', r).onclick = m; r.oncontextmenu = m; mark(r); return r;
}
/** The editor. A song that's on is let go of while its file is written, and goes on after. */
async function editSongs(ids) {
  const m = await import('./edit.js');
  m.edit(ids, {esc, api, post, toast, many, icon, pick,
    release(l) { const x = S.queue[S.i]; if (!l.includes(x) && !l.includes(engine.next_)) return null; const was = {on: engine.playing, at: engine.time}; engine.letGo(); return moved => { const i = S.i; engine.set(S.queue, i, was.on, was.at); }; },
    async changed(moved) { const f = x => moved[x] || x; S.queue = S.queue.map(f); S.base = S.base.map(f); for (const [a, b] of Object.entries(moved)) if (S.progress[a]) { S.progress[b] = S.progress[a]; delete S.progress[a]; } await load(); if (S.arg?.s) { const n = S.arg.s.map(t => song(f(t.id))).filter(Boolean), a = albums(S.arg.book).find(a => a.s.some(t => t.id === n[0]?.id)); S.arg = a ? {...a, book: S.arg.book} : null; } refresh('library', 'queue', 'lists'); songChanged(); remember(); }});
}
function songMenu(ids, k, o = {}) {
  const t = song(ids[0]), l = [];
  if (t) l.push(['Play next', () => add(ids, true)], ['Add to the queue', () => add(ids)], ['Add to a playlist…', () => toList(ids)]);
  if (native && ids.some(x => song(x) && !mine(x) && !song(x).live)) l.push(ids.every(x => mine(x) || S.kept.has(x)) ? ['Remove from this phone', () => unkeep(ids)] : ['Keep on this phone', () => keepHere(ids)]);
  if (t && !S.remote && !t.r && !t.live && !t.far) l.push([ids.length > 1 ? 'Edit names, cover and tracklist…' : 'Edit song and file name…', () => editSongs(ids)]);
  if (o.remove) l.push(null, [o.removeName || 'Remove', () => o.remove(k)]);
  if (t && ids.length === 1) { l.push(null); if (t.al && S.arg?.key === undefined) l.push(['Go to the album', () => { if (native && !t.r) source(mine(t.id) ? 'phone' : 'server'); const a = albums().find(a => a.s.some(x => x.id === t.id)); if (a) { S.view = 'albums'; open('library', a); } }]); if (!S.remote && !S.far) l.push(['Show the file', () => post('show?id=' + t.id)]); l.push(['About this song', () => ask(t.t, `${who(t)}${t.al && t.al !== who(t) ? ' · ' + t.al : ''}${t.y ? ' (' + t.y + ')' : ''}. ${t.f.toUpperCase()}${t.kbps ? ', ' + t.kbps + ' kbps' : ''}${t.hz ? ', ' + t.hz / 1000 + ' kHz' : ''}.`, {plain: true})]); }
  return l[0] ? l : l.slice(1);
}
async function toList(ids) {
  const items = [['New playlist…', async () => { const n = await ask('New playlist', '', {value: 'My playlist', yes: 'Make it'}); if (n) { await saveList({name: n, tracks: ids}); await loadLists(); toast(`“${n}” is made.`); } }], ...(listsFor(ids).length ? [null] : []), ...listsFor(ids).map(p => [p.name, async () => { await saveList({...p, tracks: [...p.tracks, ...ids]}); await loadLists(); toast(`Added to “${p.name}”.`); }])];
  await wait(0); menu({type: 'contextmenu', clientX: innerWidth / 2, clientY: innerHeight / 3}, items);
}
// a list of any length: only the rows in view are there
/** Rows of a short list are dragged by their grip; moved(from, to) is told when one lies somewhere else. */
export function dragRows(r, k, moved, again) {
  const g = $('.grip', r), body = $('#body');
  g.addEventListener('pointerdown', e => {
    if (e.button) return; e.preventDefault(); const rows = [...r.parentNode.children].filter(x => $('.grip', x)), h = rows.length > 1 ? Math.abs(rows[1].offsetTop - rows[0].offsetTop) : r.offsetHeight, start = e.clientY + body.scrollTop; let y = e.clientY, to = k, over = false;
    r.classList.add('moving'); g.setPointerCapture(e.pointerId); body.classList.add('dragging');
    const go = () => { const d = Math.max(-k * h, Math.min((rows.length - 1 - k) * h, y + body.scrollTop - start)); to = Math.max(0, Math.min(rows.length - 1, Math.round(k + d / h))); rows.forEach((x, i) => { x.style.transform = x === r ? `translateY(${d}px)` : i > k && i <= to ? `translateY(${-h}px)` : i < k && i >= to ? `translateY(${h}px)` : ''; }); };
    const scroll = setInterval(() => { const b = body.getBoundingClientRect(), at = body.scrollTop; if (y < b.top + 44) body.scrollTop -= 9; else if (y > b.bottom - 44) body.scrollTop += 9; if (body.scrollTop !== at) go(); }, 16);
    const end = ok => { if (over) return; over = true; clearInterval(scroll); g.onpointermove = g.onpointerup = g.onpointercancel = null; body.classList.remove('dragging'); r.classList.remove('moving'); if (ok && to !== k) guard(moved)(k, to); else { rows.forEach(x => { x.style.transform = ''; }); again?.(); } };
    g.onpointermove = e => { y = e.clientY; go(); }; g.onpointerup = () => end(true); g.onpointercancel = () => end(false);
  });
  r.addEventListener('keydown', e => { const to = k + (e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0); if (e.altKey && to !== k && to >= 0 && to < r.parentNode.children.length) { e.preventDefault(); guard(moved)(k, to); } });
}
const GRIP = () => `<span class="grip" title="Drag to move">${icon('grip', 18)}</span>`;
function list(ids, o = {}) {
  const el = document.createElement('div'), H = 54, body = $('#body'); el.className = 'list virtual'; el.style.height = ids.length * H + 'px'; o.ids = ids; const have = new Map();
  const fill = () => { if (!el.isConnected) return; const top = body.scrollTop - el.offsetTop, a = Math.max(0, Math.floor(top / H) - 6), b = Math.min(ids.length, Math.ceil((top + body.clientHeight) / H) + 6); for (const [k, r] of have) if ((k < a || k >= b) && !r.classList.contains('moving') && r !== document.activeElement) { r.remove(); have.delete(k); } for (let k = a; k < b; k++) if (!have.has(k)) { const r = row(ids[k], k, o); r.style.top = k * H + 'px'; el.append(r); have.set(k, r); if (o.move) grab(r, k); } };
  const grab = (r, k) => $('.grip', r).addEventListener('pointerdown', e => { e.preventDefault(); const y0 = e.clientY + body.scrollTop; r.classList.add('moving'); r.setPointerCapture(e.pointerId); let to = k, y = e.clientY; const go = () => { const d = y + body.scrollTop - y0; r.style.top = k * H + d + 'px'; to = Math.max(0, Math.min(ids.length - 1, Math.round(k + d / H))); for (const [i, x] of have) if (x !== r) x.style.top = (i + (i > k && i <= to ? -1 : i < k && i >= to ? 1 : 0)) * H + 'px'; }; const scroll = setInterval(() => { const b = body.getBoundingClientRect(); if (y < b.top + 40) body.scrollTop -= 9; else if (y > b.bottom - 40) body.scrollTop += 9; else return; go(); }, 16); r.onpointermove = e => { y = e.clientY; go(); }; r.onpointerup = r.onpointercancel = e => { clearInterval(scroll); r.onpointermove = r.onpointerup = r.onpointercancel = null; r.classList.remove('moving'); if (e.type === 'pointerup' && to !== k) o.move(k, to); else refresh(S.tab); }; });
  body.onscroll = fill; new ResizeObserver(fill).observe(el); setTimeout(fill); return el;
}
const move = (a, k, to) => { const b = [...a]; b.splice(to, 0, ...b.splice(k, 1)); return b; };
const make = h => { const d = document.createElement('div'); d.innerHTML = h; return d; };
const empty = (h, p, buttons = '') => { const d = make(`<h2>${h}</h2><p>${p}</p>${buttons}`); d.className = 'empty'; return d; };

/** No songs of the phone's own: Europa may not look yet, or there are none. */
function noneHere(b) {
  const ok = phone.allowed(), e = ok ? empty('No music on this phone yet', 'Copy songs to the phone, for example into its Music folder. MP3, FLAC, M4A, OGG and WAV all work.', '<button class="btn main" data-p="look">Look again</button>')
    : empty('Play the music on this phone', S.refused ? 'Android didn’t give Europa permission. In the phone’s settings, open Permissions and allow music and audio.' : 'Europa needs your permission to see the songs on it. They stay where they are, and nothing is changed or sent anywhere.', S.refused ? '<button class="btn main" data-p="settings">Open the phone’s settings</button>' : '<button class="btn main" data-p="ask">Allow</button>');
  e.onclick = guard(async x => { const p = x.target.dataset.p; if (p === 'ask') native.phoneAsk(); if (p === 'settings') native.phoneSettings(); if (p === 'look') { await loadPhone(); sources(); draw(); if (!S.mine.length) toast('No songs found yet. Just copied ones can take a minute.'); } }); b.append(e);
}
function drawLibrary(b) {
  if (native && S.src === 'phone' && !S.tracks.length) return noneHere(b);
  if (!S.tracks.some(t => !t.loose)) {
    const e = empty(S.scanning ? 'Looking for your music…' : S.remote ? 'No music yet' : 'Where’s your music?', S.scanning ? 'Songs show up here as soon as they’re found.' : S.remote ? 'Add a music folder in Europa on your computer.' : 'Choose the folder your songs are in. Europa leaves them where they are, and only changes one when you edit it.', S.scanning || S.remote ? '' : `<button class="btn main">${S.far ? 'Add a folder' : 'Choose a folder'}</button>${S.far ? '' : `<button class="btn" data-a="far">${S.known ? 'Go to ' + esc(farName()) + '’s music' : 'Connect to another Europa'}</button>`}`); b.append(e); $('.btn', e)?.addEventListener('click', addFolder); $('[data-a=far]', e)?.addEventListener('click', guard(async () => S.known ? backFar() : connectFar())); return;
  }
  if (S.arg?.s) return drawGroup(b, S.arg);
  const top = make(`<div class="row"><input type="search" placeholder="Search songs, artists and albums" aria-label="Search"></div><div class="seg" role="group" aria-label="Show">${[['songs', 'Songs'], ['albums', 'Albums'], ['artists', 'Artists'], ['new', 'New'], ['played', 'Played'], ...(S.tracks.some(t => t.b) ? [['books', 'Books']] : [])].map(([k, n]) => `<button data-v="${k}" class="${S.view === k ? 'on' : ''}">${n}</button>`).join('')}</div>`), out = document.createElement('div'); b.append(top, out);
  const s = $('input', top); s.value = S.find || ''; let timer; s.oninput = () => { clearTimeout(timer); timer = setTimeout(() => { S.find = s.value; show(); }, 120); };
  top.onclick = e => { const v = e.target.dataset.v; if (v) { S.view = v; remember(); $$('[data-v]', top).forEach(x => x.classList.toggle('on', x.dataset.v === v)); show(); } };
  const show = async () => {
    b.scrollTop = 0; out.innerHTML = ''; b.onscroll = null; const words = (S.find || '').toLowerCase().normalize('NFD').replace(/\p{M}/gu, '').split(/\s+/).filter(Boolean), hit = s => { s = s.toLowerCase().normalize('NFD').replace(/\p{M}/gu, ''); return words.every(w => s.includes(w)); }, view = S.view;
    if (view === 'albums' || view === 'artists') { const l = (view === 'albums' ? albums() : artists()).filter(a => hit(a.name + ' ' + (a.who || ''))); shownIDs = l.flatMap(a => a.s.map(t => t.id)); if (!l.length) return out.append(empty('Nothing found', 'Try fewer letters.')); out.append(groups(l)); return; }
    if (view === 'books') { const l = albums(true).filter(a => hit(a.name + ' ' + (a.who || ''))); if (!l.length) return out.append(empty('No audiobooks', 'Mark a music folder as audiobooks in Settings, or an album with ••• on its page.')); const g = groups(l.map(a => ({...a, book: true}))); g.querySelectorAll('button').forEach((x, i) => { const k = bookPart(l[i]); if (k > .01) x.querySelector('.cover').insertAdjacentHTML('beforeend', `<i class="over" style="width:${k * 100}%"></i>`); }); out.append(g); return; }
    let ids, o = {};
    if (view === 'played') { let p = []; try { p = S.src === 'phone' ? phone.heard() : await api('heard'); } catch { } if (S.view !== 'played' || S.tab !== 'library') return; p = p.filter(x => song(x.id) && hit(all(song(x.id)))); ids = p.map(x => x.id); o.sub = (t, k) => `${who(t)} · ${ago(p[k].at)}`; if (!ids.length) return out.append(empty('Nothing played yet', 'Songs you listen to, here or on your phone, are listed here.')); }
    else ids = songs(view === 'new' ? 'new' : S.sort).filter(t => hit(all(t))).map(t => t.id);
    shownIDs = ids; if (!ids.length) return out.append(empty('Nothing found', 'Try fewer letters.'));
    const bar = make(`<div class="row" style="margin-bottom:6px"><button class="btn" data-a="play">${icon('play', 15)}Play</button><button class="btn" data-a="mix">${icon('shuffle', 17)}Shuffle</button><span class="grow" style="color:var(--faint);text-align:right">${many(ids.length, 'song')}</span>${view === 'songs' ? `<select aria-label="Sort by">${[['album', 'By album'], ['artist', 'By artist'], ['title', 'By title']].map(([k, n]) => `<option value="${k}"${S.sort === k ? ' selected' : ''}>${n}</option>`).join('')}</select>` : ''}</div>`);
    out.append(bar, list(ids, o)); wire(bar, ids); $('select', bar)?.addEventListener('change', e => { S.sort = e.target.value; remember(); show(); });
  }; show();
}
const all = t => [t.t, t.a, t.aa, t.al, t.g].join(' ');
const ago = at => { const m = (Date.now() / 1000 - at) / 60; return m < 2 ? 'just now' : m < 60 ? `${m | 0} minutes ago` : m < 1440 ? `${many(m / 60 | 0, 'hour')} ago` : new Date(at * 1000).toLocaleDateString(undefined, {day: 'numeric', month: 'long'}); };
const inOrder = ids => { S.shuffle = false; play(ids); buttons(); }; // Play is the first song first; Shuffle is the button beside it
function wire(bar, ids) { const big = $('[data-a=play]', bar), mixed = $('[data-a=mix]', bar); if (mixed) mixed.dataset.k3 = keyOf(ids); if (big) { big.dataset.k2 = keyOf(ids); setTimeout(heads); } bar.addEventListener('click', e => { const a = e.target.closest('[data-a]')?.dataset.a; if (a === 'play') S.ctx === keyOf(ids) && S.i >= 0 && S.queue.length ? act('play') : inOrder(ids); else if (a === 'mix') { if (S.shuffle && S.ctx === keyOf(ids) && S.i >= 0) { shuffle(); toast('Shuffle is off. The songs go on in order.'); } else { S.shuffle = true; play(ids, Math.random() * ids.length | 0); buttons(); } } else if (a === 'more') { menu({type: 'click', currentTarget: e.target.closest('button')}, [...songMenu(ids).filter(x => x), ...(S.arg?.who !== undefined ? [null, ['This is an audiobook', async () => { await asBook(ids, true); S.view = 'books'; open('library'); }]] : [])]); } }); }
function groups(l) {
  const g = document.createElement('div'); g.className = 'grid'; let n = 0; const more = () => { const f = document.createDocumentFragment(); for (const a of l.slice(n, n + 120)) { const x = document.createElement('button'); x.innerHTML = `${pic(a.s.find(t => t.c), 34)}<b>${esc(a.name)}</b><small>${esc(a.who ?? many(a.s.length, 'song'))}</small>`; x.onclick = () => open('library', a); f.append(x); } n += 120; g.append(f); };
  more(); if (n < l.length) $('#body').onscroll = () => { const b = $('#body'); if (n < l.length && b.scrollTop + b.clientHeight > b.scrollHeight - 700) more(); }; return g;
}
const bookPart = a => { let all = 0, got = 0; for (const t of a.s) { const l = t.len || 1, p = S.progress[t.id]; all += l; got += p ? p.done ? l : Math.min(l, p.pos) : 0; } return all ? got / all : 0; };
async function drawBook(b, a) {
  const p = await podTools(), ids = a.s.map(t => t.id), t = a.s.find(t => t.c), all = a.s.reduce((n, t) => n + (t.len || 0), 0), k = bookPart(a), last = ids.filter(x => S.progress[x]).sort((x, y) => (S.progress[y].at || 0) - (S.progress[x].at || 0))[0]; if (S.arg !== a) return;
  let from = last ? ids.indexOf(last) : 0; if (last && S.progress[last].done && from + 1 < ids.length) from++;
  const h = make(`<button class="btn" data-a="back" style="margin-bottom:12px">${icon('back', 17)}Books</button><div class="head">${pic(t, 40)}<div class="grow"><h2>${esc(a.name)}</h2><small style="color:var(--soft)">${esc(a.who)}<br>${long(all)}${k > .01 ? `, ${k > .985 ? 'heard' : long(all * (1 - k)) + ' left'}` : ''}</small><div class="row gap"><button class="btn main" data-a="go">${icon('play', 15)}${k > .985 ? 'Start again' : k > .001 ? 'Continue' : 'Start'}</button>${p.speed()}<button class="icon" data-a="bm" aria-label="More">${icon('more')}</button></div></div></div>
  ${a.s.map((t, i) => `<div class="ep${S.progress[t.id]?.done ? ' heard' : ''}${S.queue[S.i] === t.id ? ' on' : ''}" data-id="${t.id}" data-n="${i}" role="button" tabindex="0"><div class="grow"><b>${esc(t.t)}</b><small>${esc(p.left(t))}</small>${p.line(t.id)}</div></div>`).join('')}`);
  h.onchange = e => e.target.dataset.speed !== undefined && setSpeed(+e.target.value);
  h.onclick = guard(async e => { const n = e.target.closest('[data-n]')?.dataset.n, x = e.target.closest('[data-a]'); if (n !== undefined) return play(ids, +n); if (x?.dataset.a === 'back') open('library'); if (x?.dataset.a === 'go') { if (k > .985) { await startAgain(ids); play(ids, 0); } else play(ids, from); }
    if (x?.dataset.a === 'bm') menu({type: 'click', currentTarget: x}, [['Add to the queue', () => add(ids)], ...(native && !mine(ids[0]) ? [['Keep on this phone', () => keepHere(ids)]] : []), ['Start from the beginning', async () => { await startAgain(ids); play(ids, 0); }], null, ['This isn’t an audiobook', async () => { await asBook(ids, false); if (S.tracks.find(t => t.id === ids[0])?.b) toast('Europa knows it’s an audiobook from the file itself or its folder’s name.'); else { S.view = 'albums'; } open('library'); }]]); });
  h.querySelectorAll('.ep').forEach(r => r.onkeydown = e => { if (e.key === 'Enter') r.click(); }); b.append(h);
}
const setSpeed = v => { S.speed = v; engine.rate(isTalk(now()) ? v : 1); remember(); };
let radioPart; const radioTools = async () => { if (!radioPart) { const m = await import('./radio.js'); m.meet({esc, api, post, toast, guard, ask, menu, many, icon, play, act, dragRows, move, ...topTools}); radioPart = m; } return radioPart; };
async function drawRadio(b) { const p = await radioTools(); if (S.tab === 'radio') p.draw(b); }
const topTools = {top: () => sharing_() ? `<div class="seg" style="margin-top:0">${[['podcasts', 'Podcasts'], ['radio', 'Radio']].map(([k, n]) => `<button data-top="${k}" class="${S.tab === k ? 'on' : ''}">${n}</button>`).join('')}</div>` : '', topped: e => { const t = e.target.closest('[data-top]')?.dataset.top; if (t) open(t); return !!t; }};
let podPart; const podTools = async () => { if (!podPart) { const m = await import('./podcasts.js'); m.meet({esc, api, post, toast, guard, ask, menu, many, ago, long, icon, play, act, songMenu, speed: setSpeed, ...topTools}); podPart = m; } return podPart; };
async function drawPodcasts(b) { const p = await podTools(); if (S.tab === 'podcasts') p.draw(b); }
/** Episodes in the queue aren't in the library: what they're called is asked for. */
async function episodes(ids) {
  if (native && S.linked) { const was = S.src; for (const k of ['phone', 'server']) { S.src = k; await episodesOf(ids).catch(() => { }); } S.src = was; } else await episodesOf(ids);
}
async function episodesOf(ids) { if (ids.some(x => x.startsWith('r_') && !song(x))) await (await radioTools()).load(); const l = ids.filter(x => x.startsWith('p_') && !song(x)); if (l.length) { const p = await podTools(); for (const x of await api('podcasts/episodes?ids=' + l.join(','))) S.by.set(x.id, p.track(x)); } }
function drawGroup(b, a) {
  if (a.book) return drawBook(b, a);
  const t = a.s.find(t => t.c), ids = a.s.map(t => t.id); shownIDs = ids;
  const h = make(`<button class="btn" data-a="back" style="margin-bottom:12px">${icon('back', 17)}Back</button><div class="head">${pic(t, 40)}<div class="grow"><h2>${esc(a.name)}</h2><small style="color:var(--soft)">${esc([a.who, a.y].filter(Boolean).join(' · '))}<br>${many(ids.length, 'song')}, ${long(a.s.reduce((n, t) => n + (t.len || 0), 0))}</small><div class="row gap"><button class="btn main" data-a="play">${icon('play', 15)}Play</button><button class="btn" data-a="mix">${icon('shuffle', 17)}Shuffle</button>${S.remote ? '' : '<button class="btn" data-a="edit">Edit</button>'}<button class="icon" data-a="more" aria-label="More">${icon('more')}</button></div></div></div>`); $('[data-a=edit]', h)?.addEventListener('click', guard(() => editSongs(ids)));
  wire(h, ids); $('[data-a=back]', h).onclick = () => open('library'); b.append(h, list(ids, {numbers: a.who !== undefined, sub: a.who !== undefined ? t => who(t) : undefined}));
}

async function loadLists() { const l = native && !S.linked ? [] : await api('playlists'); if (native && S.linked) localStorage.setItem('europa.lists', JSON.stringify(l)); S.lists = native ? [...phone.lists(), ...l] : l; }
function drawLists(b) {
  const p = S.arg && S.lists.find(x => x.id === S.arg);
  if (p) {
    const ids = p.tracks, good = ids.filter(song); shownIDs = good; const save = guard(async t => { p.tracks = t; draw(); await saveList(p); await loadLists(); });
    const h = make(`<div class="row" style="margin-bottom:12px"><button class="btn" data-a="back">${icon('back', 17)}Playlists</button></div><div class="head">${pic(song(good.find(x => song(x).c)), 40)}<div class="grow"><h2>${esc(p.name)}</h2><small style="color:var(--soft)">${many(ids.length, 'song')}, ${long(good.reduce((n, x) => n + (song(x).len || 0), 0))}</small><div class="row gap"><button class="btn main" data-a="play">${icon('play', 15)}Play</button><button class="btn" data-a="mix">${icon('shuffle', 17)}Shuffle</button>${S.web ? '' : '<button class="btn" data-a="give">Share</button>'}<button class="icon" data-a="pm" aria-label="More">${icon('more')}</button></div></div></div>`);
    wire(h, good); $('[data-a=back]', h).onclick = () => open('lists'); $('[data-a=pm]', h).onclick = e => menu(e, listMenu(p)); $('[data-a=give]', h)?.addEventListener('click', guard(async e => (await friendTools()).give('music', p, e.currentTarget))); b.append(h);
    b.append(ids.length ? list(ids, {play: k => song(ids[k]) && play(good, ids.slice(0, k).filter(song).length), move: (k, to) => save(move(p.tracks, k, to)), remove: async k => { const x = p.tracks[k]; await save(p.tracks.filter((_, i) => i !== k)); toast(`“${song(x)?.t || 'The song'}” is out of the playlist.`, async () => { const q = S.lists.find(l => l.id === p.id); if (!q) return; await saveList({...q, tracks: q.tracks.toSpliced(k, 0, x)}); await loadLists(); refresh('lists'); }); }, removeName: 'Remove from this playlist'}) : empty('Empty so far', 'Press ••• next to a song and choose “Add to a playlist”.')); return;
  }
  const h = make(`<div class="row"><button class="btn main" data-a="new">${icon('plus', 17)}New playlist</button>${S.remote ? '' : '<button class="btn" data-a="in">Import</button>'}</div>`); b.append(h);
  $('[data-a=new]', h).onclick = guard(async () => { const n = await ask('New playlist', '', {value: 'My playlist', yes: 'Make it'}); if (n) { const x = await saveList({name: n, tracks: []}); await loadLists(); open('lists', x.id); } });
  $('[data-a=in]', h)?.addEventListener('click', guard(async () => { for (const f of await pick('.m3u,.m3u8,audio/x-mpegurl', true)) { const r = await api('playlists/import?name=' + encodeURIComponent(f.name.replace(/\.m3u8?$/i, '')), f); if (r.missing) toast(`${many(r.missing, 'song')} from that playlist ${r.missing === 1 ? 'isn’t' : 'aren’t'} in your library.`); } await loadLists(); draw(); }));
  if (!S.lists.length) return b.append(empty('No playlists yet', 'Make one here, or press ••• next to any song.'));
  const l = make(''); l.style.marginTop = '10px'; for (const p of S.lists) { const r = document.createElement('div'); r.className = 'song-row'; r.tabIndex = 0; r.setAttribute('role', 'button'); r.innerHTML = `${S.lists.length > 1 ? GRIP() : ''}${pic(song(p.tracks.find(x => song(x)?.c)), 18)}<span class="txt"><b>${esc(p.name)}</b><small>${many(p.tracks.length, 'song')}${p.here && S.linked ? ' · on this phone' : ''}</small></span><button class="icon" aria-label="More about ${esc(p.name)}">${icon('more')}</button>`; r.onclick = e => { if (!e.target.closest('.icon,.grip')) open('lists', p.id); }; if (S.lists.length > 1) dragRows(r, S.lists.indexOf(p), async (k, to) => { S.lists = move(S.lists, k, to); const own = S.lists.filter(x => x.here), other = S.lists.filter(x => !x.here); S.lists = [...own, ...other]; refresh('lists'); if (own.length) phone.order(own.map(x => x.id)); if (other.length) await post('playlists/order', other.map(x => x.id)); }); r.onkeydown = e => { if (e.key === 'Enter' && e.target === r) open('lists', p.id); }; $('.icon', r).onclick = r.oncontextmenu = e => { e.preventDefault(); menu(e, listMenu(p)); }; l.append(r); } b.append(l);
}
const listMenu = p => [...(S.web ? [] : [['Share with friends…', async () => (await friendTools()).give('music', p)]]), ['Play', () => play(p.tracks.filter(song))], ['Add to the queue', () => add(p.tracks.filter(song))], ...(native && p.tracks.some(x => song(x) && !mine(x)) ? [['Keep on this phone', () => keepHere(p.tracks.filter(song))]] : []), ['Rename…', async () => { const n = await ask('Rename', '', {value: p.name, yes: 'Rename'}); if (n) { await saveList({...p, name: n}); await loadLists(); draw(); } }], ...(S.remote || S.far ? [] : [['Burn to a CD…', () => { S.burn = p.id; S.disc = 'burn'; open('disc'); }]]), ...(native ? [] : [['Save as a file (M3U)', () => { const a = document.createElement('a'); a.href = 'api/playlists/export?id=' + p.id; a.download = ''; a.click(); }]]), null, ['Delete…', async () => { if (await ask(`Delete “${p.name}”?`, 'The songs themselves stay.', {yes: 'Delete'})) { p.here ? phone.drop(p.id) : await post('playlists/delete?id=' + p.id); await loadLists(); open('lists'); } }]];

function drawQueue(b) {
  shownIDs = S.queue; if (!S.queue.length) return b.append(empty('Nothing in the queue', 'Play a song, an album or a playlist, and what comes next is listed here.'));
  const left = S.queue.slice(Math.max(0, S.i)).reduce((n, x) => n + (song(x)?.len || 0), 0), h = make(`<div class="row" style="margin-bottom:8px"><span class="grow" style="color:var(--soft)">${many(S.queue.length, 'song')}, ${long(left)} to go</span><button class="btn" data-a="save">Save as a playlist</button><button class="btn" data-a="clear">Clear</button></div>`);
  $('[data-a=save]', h).onclick = guard(async () => { const n = await ask('Save as a playlist', '', {value: 'My playlist', yes: 'Save'}); if (n) { await saveList({name: n, tracks: S.queue}); await loadLists(); toast(`“${n}” is saved.`); } }); $('[data-a=clear]', h).onclick = () => { const id = S.queue[S.i]; S.base = id ? [id] : []; if (engine.playing) setQueue([id], 0); else { engine.stop(); setQueue([], -1); songChanged(); } };
  b.append(h, list(S.queue, {queue: true, play: k => engine.go(k), move: (k, to) => { const i = S.i; setQueue(move(S.queue, k, to), i === k ? to : k < i && to >= i ? i - 1 : k > i && to <= i ? i + 1 : i); }, remove: k => { const q = S.queue.filter((_, i) => i !== k); if (k === S.i) { if (!q.length) { engine.stop(); setQueue([], -1); songChanged(); return; } const p = engine.playing; S.queue = q; S.i = Math.min(k, q.length - 1); engine.set(q, S.i, p); refresh('queue'); } else setQueue(q, k < S.i ? S.i - 1 : S.i); }, removeName: 'Remove from the queue'})); setTimeout(() => { if (S.i > 3) $('#body').scrollTop = S.i * 54 - 60; });
}

const PRESETS = {Flat: [0, 0, 0, 0, 0, 0, 0, 0, 0, 0], 'More bass': [7, 6, 4, 1, 0, 0, 0, 0, 0, 0], 'Clear voices': [-3, -2, 0, 2, 4, 4, 2, 0, 0, -1], Rock: [5, 4, 1, -2, -2, 1, 3, 4, 4, 4], Electronic: [6, 5, 2, 0, -2, 1, 1, 3, 5, 5], Classical: [0, 0, 0, 0, 0, 0, -2, -3, -3, -4], 'Quiet evening': [4, 3, 1, 0, 0, -1, -2, -3, -4, -5]};
function drawSound(b) {
  const d = make(`<label class="set"><span>Equalizer</span><input type="checkbox" data-on ${S.eqOn ? 'checked' : ''}></label><div class="row"><select aria-label="Preset"><option value="">Choose a sound…</option>${Object.keys(PRESETS).map(k => `<option${String(PRESETS[k]) === String(S.eq) ? ' selected' : ''}>${k}</option>`).join('')}</select></div><div class="eq">${BANDS.map((f, i) => `<label><span>${S.eq[i] > 0 ? '+' : ''}${S.eq[i]}</span><input type="range" min="-12" max="12" step="1" value="${S.eq[i]}" data-i="${i}" aria-label="${f} hertz"><span>${f < 1000 ? f : f / 1000 + 'k'}</span></label>`).join('')}</div>${native ? '' : `<label class="set" style="margin-top:14px"><span>Balance</span><input type="range" min="-1" max="1" step=".05" value="${S.balance}" data-bal></label>`}
  <label class="set" style="margin-top:14px"><span>Volume boost <b data-bn></b></span><input type="range" min="1" max="2" step=".05" value="${S.boost}" data-boost aria-label="Volume boost"><small data-bw></small></label>`); b.append(d);
  const words = () => { $('[data-bn]', d).textContent = S.boost > 1 ? Math.round(S.boost * 100) + '%' : 'off'; $('[data-bw]', d).textContent = S.boost > 1.5 ? 'This can get very loud, most of all with headphones. Turn the volume down first, then up slowly.' : 'Makes music louder than its files are, without crackling. Best for quiet songs, podcasts and audiobooks. Videos stay as they are.'; }; words();
  d.oninput = e => { const t = e.target; if (t.dataset.boost !== undefined) { boost(t.value); remember(); words(); } else if (t.dataset.i !== undefined) { S.eq[t.dataset.i] = +t.value; t.previousElementSibling.textContent = (t.value > 0 ? '+' : '') + t.value; S.eqOn = $('[data-on]', d).checked = true; equalize(); } else if (t.dataset.bal !== undefined) act('balance', +t.value); };
  d.onchange = e => { const t = e.target; if (t.dataset.on !== undefined) { S.eqOn = t.checked; equalize(); } else if (t.tagName === 'SELECT' && t.value) { S.eq = [...PRESETS[t.value]]; S.eqOn = true; equalize(); draw(); } };
}

const addFolder = guard(async () => { let r = await post('folders/add'); if (r.type) { const p = await ask('Where’s your music?', `Type the whole place of the folder${S.far ? ' on ' + farName() : ''}, like /home/name/Music`, {value: '', yes: 'Add'}); if (!p) return; r = await post('folders/add?path=' + encodeURIComponent(p)); } if (r.added) { S.scanning = true; refresh('library', 'look'); } });

function drawPhone(b) { b.append(make('<p>One moment…</p>')); paintPhone(b); }
const paintPhone = guard(async b => {
  let s = await api('share'), code = '', full = false, url = s.places[0]?.url || ''; const d = make('');
  const shown = own => `<div class="note">${own ? '<b>Only for your own devices.</b> Whoever uses this can do everything here.' : ''}<div class="row" style="align-items:flex-start;gap:18px;margin-top:6px"><div class="grow"><small>Code</small><div class="code">${code}</div><small>Works once, for ten minutes.</small></div><img class="qr" src="api/share/qr?url=${encodeURIComponent(url + '/#' + code)}" alt="A picture code with the address"></div>${s.places.length > 1 ? `<div class="seg" role="group" aria-label="Which address" style="margin:10px 0">${s.places.map(p => `<button data-at="${esc(p.url)}" class="${p.url === url ? 'on' : ''}">${p.about.startsWith('anywhere') ? 'With Tailscale' : 'At home'}</button>`).join('')}</div>` : ''}<small><b>Phone:</b> install <a href="https://github.com/Nox-Requiem/Europa/releases/latest" target="_blank" rel="noopener">the Europa app</a>, press “Scan the code”, and point it at the picture.${own ? '<br><b>Computer:</b> in Europa there, open Settings, press “Connect to another Europa”, and paste this link:' : '<br><b>Browser:</b> open this link:'}</small><div class="row" style="flex-wrap:nowrap;margin-top:6px"><span class="addr grow" style="overflow-wrap:anywhere">${esc(url + '/#' + code)}</span><button class="btn" data-a="copy">Copy</button></div><small>${s.places.find(p => p.url === url)?.about.startsWith('anywhere') ? 'The device needs Tailscale for this address, and then it works anywhere.' : 'The device has to be on the same network.'}</small></div>`;
  const paint = () => {
    d.innerHTML = `${S.far ? `<p>This is about the music on <b>${esc(farName())}</b>.</p>` : `<label class="set"><span>Share my music with my own devices</span><input type="checkbox" data-on ${s.on ? 'checked' : ''}><small>Listen on your phone, or on another computer. Europa then keeps running when you close its window.</small></label>`}${s.error ? `<div class="note bad">${esc(s.error)}</div>` : ''}
    ${!s.on ? '' : `<h2>Your own devices</h2><p>Your phone or another computer of yours. It gets everything: the music, and your name, friends, podcasts, radio and videos, the same as here.</p>
    ${code && full ? shown(true) : '<div class="row gap"><button class="btn main" data-a="full">Make a code for my device</button></div>'}
    <h2>Someone else</h2><p>For family and guests. They can listen and make playlists, and don’t see or change anything of yours. It also works in the browser of any computer.</p>
    ${code && !full ? shown(false) : '<div class="row gap"><button class="btn" data-a="code">Make a code for someone else</button></div>'}
    <h2>Addresses</h2>${s.places.map(p => `<div class="line-item"><div class="grow"><span class="addr">${esc(p.url)}</span><small>${esc(p.about)}</small></div></div>`).join('') || '<p>This computer isn’t on a network.</p>'}
    ${s.places.some(p => p.about.startsWith('anywhere')) ? '' : `<div class="note">These work at home. To listen from anywhere, install <b>Tailscale</b> (free) on this computer and on the phone, and sign in on both with the same account. An address that works everywhere then shows up here.</div>`}
    <p style="margin-top:10px">Windows may ask whether Europa may use the network: choose “Allow”. Your music can only be reached while this computer is on and awake.</p>
    ${s.devices.length ? `<h2>Connected devices</h2>${s.devices.map(x => `<div class="line-item"><div class="grow">${esc(x.name)}<small>Last here ${ago(new Date(x.seen) / 1000)}${x.full ? ' · your own' : ''}</small></div><button class="btn" data-x="${x.id}">Remove</button></div>`).join('')}` : ''}`}`;
  }; paint(); b.innerHTML = ''; b.append(d);
  S.sharePing = guard(async () => { s = await api('share'); if (code && s.devices.length) code = ''; paint(); toast('A device is connected.'); });
  d.onchange = guard(async e => { if (e.target.dataset.on !== undefined) { try { s = await post('share?on=' + (e.target.checked ? 1 : 0)); url = s.places[0]?.url || ''; } finally { code = ''; paint(); } } });
  d.onclick = guard(async e => { const t = e.target.closest('button'); if (!t) return; if (t.dataset.at) { url = t.dataset.at; paint(); } if (t.dataset.a === 'copy') { await navigator.clipboard.writeText(url + '/#' + code); toast('The link is copied.'); } if (t.dataset.a === 'code' || t.dataset.a === 'full') { full = t.dataset.a === 'full'; code = (await post('share/code?full=' + (full ? 1 : 0))).code; paint(); } if (t.dataset.x && await ask('Remove this device?', 'It can’t play your music any more, until you connect it again.', {yes: 'Remove'})) { s = await post('share/remove?id=' + t.dataset.x); paint(); } });
});

function drawLook(b) {
  const L = S.look, d = make(`${native ? '<div class="row" style="margin-bottom:6px"><button class="btn" data-a="sound">Sound and equalizer</button><button class="btn" data-a="widget">Put Europa on the home screen</button></div>' : ''}<h2>Moon and colors</h2><div class="swatches">${Object.entries(THEMES).map(([k, [n, i, p]]) => `<button class="sw ${L.theme === k ? 'on' : ''}" data-theme="${k}" style="--a:${i};--b:${p}"><i></i>${n}</button>`).join('')}</div>
  <div class="set"><span>Your own colors</span><span class="row"><input type="color" value="${L.ice}" data-c="ice" aria-label="Color of the ice"><input type="color" value="${L.deep}" data-c="deep" aria-label="Color of the shadows"></span></div>
  <label class="set"><span>Europa turns</span><select data-n="spin">${[[0, 'Not at all'], [.4, 'Slowly'], [1, 'Calmly'], [2.5, 'Quickly']].map(([v, n]) => `<option value="${v}"${L.spin === v ? ' selected' : ''}>${n}</option>`).join('')}</select><small>You can also turn it with your finger or mouse.</small></label>
  <label class="set"><span>Show the album’s cover on the moon</span><input type="checkbox" data-b="art" ${L.art ? 'checked' : ''}></label><label class="set"><span>Hide covers and other pictures</span><input type="checkbox" data-b="plain" ${L.plain ? 'checked' : ''}><small>Shows the Europa logo instead, for albums, podcasts, stations and videos. Your friends keep their pictures.</small></label>${native ? '' : `<label class="set"><span>Show the sound around the ring</span><input type="checkbox" data-b="bars" ${L.bars ? 'checked' : ''}></label>`}
  <h2>Sky</h2><label class="set"><span>Background</span><select data-k="sky">${Object.entries(SKIES).map(([k, n]) => `<option value="${k}"${L.sky === k ? ' selected' : ''}>${n}</option>`).join('')}</select></label><label class="set"><span>How many stars</span><input type="range" min=".2" max="2.5" step=".1" value="${L.many}" data-n="many"></label><label class="set"><span>Stars twinkle</span><input type="checkbox" data-b="twinkle" ${L.twinkle ? 'checked' : ''}></label><label class="set"><span>How solid the panels are</span><input type="range" min=".3" max=".95" step=".05" value="${L.glass}" data-n="glass"></label>
  ${native ? '' : `<h2>Classic Winamp skins</h2><p>Turns Europa into the little classic player. Any classic skin (a .wsz file) works.</p><div class="row gap"><select data-skin aria-label="Skin"><option value="">Europa’s own look</option><option value="*">Europa Classic</option></select>${S.web ? '' : '<button class="btn" data-a="skin">Add a skin</button><button class="btn" data-a="unskin" hidden>Delete</button>'}</div>`}
  <div data-more></div>`); b.append(d);
  const paintSkins = guard(async () => { if (native) return; const l = await api('skins'), s = $('[data-skin]', d); s.innerHTML = '<option value="">Europa’s own look</option><option value="*">Europa Classic</option>' + l.map(n => `<option>${esc(n)}</option>`).join(''); s.value = L.skin; const x = $('[data-a=unskin]', d); if (x) x.hidden = !L.skin || L.skin === '*'; }); paintSkins();
  d.oninput = e => { const t = e.target; if (t.dataset.c) { L[t.dataset.c] = t.value; L.theme = 'own'; $$('.sw', d).forEach(x => x.classList.remove('on')); } else if (t.dataset.n) L[t.dataset.n] = +t.value; else if (t.dataset.b) { L[t.dataset.b] = t.checked; if (t.dataset.b === 'art' || t.dataset.b === 'plain') { songChanged(); popout(); if (native && t.dataset.b === 'plain' && S.queue.length) engine.relist(S.queue, S.i); } } else if (t.dataset.k) L[t.dataset.k] = t.value; else return; dress(); remember(); };
  $('[data-skin]', d)?.addEventListener('change', e => { L.skin = e.target.value; remember(); classic(); paintSkins(); });
  d.onclick = guard(async e => {
    const t = e.target.closest('button'); if (!t) return;
    if (t.dataset.theme) { L.theme = t.dataset.theme; [, L.ice, L.deep] = THEMES[L.theme]; $$('.sw', d).forEach(x => x.classList.toggle('on', x === t)); $('[data-c=ice]', d).value = L.ice; $('[data-c=deep]', d).value = L.deep; dress(); remember(); }
    if (t.dataset.a === 'sound') open('eq'); if (t.dataset.a === 'widget' && !native.widget()) toast('Hold a finger on your home screen, choose Widgets, and find Europa there.');
    if (t.dataset.a === 'skin') { for (const f of await pick('.wsz,.zip')) { const n = f.name.replace(/\.(wsz|zip)$/i, ''); await api('skins/add?name=' + encodeURIComponent(n), f); toast(`“${n}” is added. Choose it in the list.`); } paintSkins(); }
    if (t.dataset.a === 'unskin' && await ask(`Delete “${L.skin}”?`, '', {yes: 'Delete'})) { await post('skins/delete?name=' + encodeURIComponent(L.skin)); L.skin = ''; remember(); paintSkins(); }
  });
  paintMore($('[data-more]', d));
}
const updateWords = () => { const u = S.update || {}; return u.stage === 'getting' ? `Getting Europa ${u.version}… ${u.percent || 0}%` : u.stage === 'ready' ? `Europa ${u.version} is ready. It’s put in place when you close Europa.` : u.error || `This is Europa ${S.version}. New versions are fetched from GitHub, checked, and put in place when you close Europa.`; };
// ListenBrainz is set up in the window, and on a phone: there for its owner's computer, or for the phone alone. An older Europa elsewhere doesn't have it.
const lbHome = () => native ? !S.home : undefined;
const lbState = () => api('listenbrainz', undefined, 'GET', lbHome()).catch(e => e.status === 404 ? {old: true} : {problem: e.message, away: true});
const lbForm = yes => `<p><button class="addr" data-a="lbpage" style="text-decoration:underline">Open your ListenBrainz settings</button>, sign in or make a free account, copy your user token and paste it here.</p><div style="display:grid;gap:8px;margin-top:10px"><input type="password" name="lbtoken" placeholder="User token" aria-label="ListenBrainz user token" autocomplete="off" spellcheck="false"></div><div class="row gap"><button class="btn main" data-a="lbgo">${yes}</button>`;
const lbWords = (b, what) => `<h2>ListenBrainz</h2>${b.old ? '<p>The Europa with this music is an older version. Update it to use ListenBrainz.</p>' : b.away ? `<div class="note bad">${esc(b.problem)}</div>` : b.user ? `<p>Connected as <b>${esc(b.user)}</b>. ${what} is added to your profile.${b.waiting ? ` ${many(b.waiting, 'song')} waiting to be sent.` : ''}</p>${b.problem ? `<div class="note bad">${esc(b.problem)}</div>` : ''}${/connect again/.test(b.problem) ? lbForm('Connect again') : '<div class="row gap">'}<button class="btn" data-a="lbleave">Disconnect</button></div>` : `<p>Free and open. Shows what you’re listening to on your ListenBrainz profile, and keeps your history there. Profiles are public.</p>${lbForm('Connect')}</div>`}`;
async function lbDo(a, t, d) {
  if (a === 'lbpage') { if (native) location.href = 'https://listenbrainz.org/settings/'; else await post('listenbrainz/page'); }
  if (a === 'lbgo') { const k = $('[name=lbtoken]', d); if (!k.value.trim()) return toast('Paste your token from ListenBrainz first.'); t.disabled = true; try { await api('listenbrainz/connect', {token: k.value}, 'POST', lbHome()); } finally { t.disabled = false; } toast('ListenBrainz is connected.'); return true; }
  if (a === 'lbleave') { const b = await lbState(); if (b.waiting && !await ask('Disconnect ListenBrainz?', `${many(b.waiting, 'song')} waiting to be sent will be left out.`, {yes: 'Disconnect'})) return; await api('listenbrainz/leave', {}, 'POST', lbHome()); return true; }
}
// Nothing is painted over while a key or a token is being filled in.
const filling = d => $$('input[name=key],input[name=secret],input[name=lbtoken]', d).some(x => x === document.activeElement || x.value);
const paintMore = guard(async d => {
  if (S.web) {
    const c = native ? JSON.parse(native.connection()) : null, kept = [...S.kept].filter(song);
    d.innerHTML = `${native ? `<h2>On this phone</h2><p>${S.mine.length ? `${many(S.mine.length, 'song')} of the phone’s own.` : phone.allowed() ? 'No songs of the phone’s own.' : 'Europa hasn’t been allowed to see the phone’s own songs. Open Library to change that.'}</p><p>${kept.length ? `${many(kept.length, 'song')} kept here. They play without a connection.` : S.linked ? 'Press ••• next to a song of your computer’s, an album or a playlist and choose “Keep on this phone”. It then plays without a connection.' : ''}</p>${kept.length ? '<div class="row gap"><button class="btn" data-a="play">Play them</button><button class="btn" data-a="drop">Remove all</button></div>' : ''}<div data-lb></div><h2>${S.linked ? 'Connection' : 'Your computer’s music'}</h2><p>${S.linked ? esc(c.url) + (S.home ? '<br>This is your home Europa: your name, friends, podcasts, radio and videos are the same on all your devices.' : '<br>This phone only listens there. If that Europa is yours, scan a code for your own devices: then your name, friends, podcasts, radio and videos are the same here.') : 'Europa on a Windows or Linux computer can play its music here too, with its podcasts, videos, radio and friends too. This phone works without it.'}</p><div class="row gap"><button class="btn" data-a="link">${S.linked ? 'Connect to another computer' : 'Connect to a computer'}</button>${S.linked ? '<button class="btn" data-a="leave">Disconnect</button>' : ''}</div>` : ''}<h2>About</h2><p>Europa ${esc(native ? native.version() : S.version)}, by Solless.</p><div class="row gap"><button class="btn" data-a="report">Report a problem</button></div>`;
    const lb = $('[data-lb]', d), paintLb = async () => { const b = await lbState(); lb.innerHTML = lbWords(b, S.home ? 'What you play here and on your computer' : S.linked ? 'What you play of this phone’s own songs' : 'What you play'); };
    if (lb) { paintLb(); S.fmPing = () => { if (d.isConnected && !filling(d)) paintLb(); }; }
    d.onclick = guard(async e => { const a = e.target.dataset.a; if (/^lb/.test(a) && await lbDo(a, e.target, d)) await paintLb(); if (a === 'report') writeReport(); if (a === 'link') connect('', '', '', true); if (a === 'play') play(kept); if (a === 'drop' && await ask('Remove all songs from this phone?', 'They stay on your computer.', {yes: 'Remove'})) unkeep([...S.kept]); if (a === 'leave' && await ask('Disconnect from this computer?', `The copies of its songs are removed from this phone. The phone’s own songs and playlists stay${S.home ? ', and so do your podcasts, stations and videos. Your name and friends stay on that computer' : ''}. To connect again you’ll need a new code.`, {yes: 'Disconnect'})) native.leave(); }); return;
  }
  const paint = async () => {
    const [folders, f, lb] = S.remote ? [] : await Promise.all([api('folders'), api('lastfm'), lbState()]);
    d.innerHTML = `<h2>Another Europa</h2>${S.far ? `<p>This is the music of Europa on <b>${esc(farName())}</b>${S.far.name ? ` (${esc(S.far.url)})` : ''}. This computer’s own songs and playlists are kept, and come back when you press the button below. ${S.remote ? ' With the code you used, you can play everything and make playlists. If that Europa is yours, connect again with a code for your own devices.' : ''}</p><div class="row gap"><button class="btn" data-a="farleave">Use this computer’s music</button>${S.remote ? '<button class="btn" data-a="far">Connect again</button>' : ''}</div>` : S.known ? `<p>This is this computer’s own music. The music on <b>${esc(farName())}</b> (${esc(S.known.url)}) is one press away.</p><div class="row gap"><button class="btn main" data-a="farback">Go to ${esc(farName())}’s music</button><button class="btn" data-a="far">Connect to another one</button><button class="btn" data-a="farforget">Forget it</button></div>` : '<p>Is your music on another computer, such as a server? Play it here, in this window.</p><div class="row gap"><button class="btn" data-a="far">Connect to another Europa</button></div>'}
  ${S.known?.full ? S.known.all ? `<div class="note" style="margin-top:10px"><b>${esc(farName())}</b> is your home Europa. Your name, friends, podcasts, radio and videos live there and are the same on all your own devices.</div>` : `<div class="note" style="margin-top:10px">Your name, friends, podcasts, radio and videos are still this computer’s own. <div class="row gap"><button class="btn main" data-a="farall">Use ${esc(farName())} for everything</button></div></div>` : ''}
    ${S.remote ? '' : `<h2>Music folders${S.far ? ' on ' + esc(farName()) : ''}</h2>${folders.map(x => `<div class="line-item"><span class="grow" style="overflow-wrap:anywhere">${esc(x.path)}${x.note || S.scanning ? `<small>${S.scanning ? 'Looking through it…' : esc(x.note)}</small>` : ''}<label class="row" style="margin-top:6px;color:var(--soft);font-size:13px"><input type="checkbox" data-book="${esc(x.path)}" ${x.book ? 'checked' : ''}>These are audiobooks</label></span><button class="btn" data-rm="${esc(x.path)}">Remove</button></div>`).join('') || '<p>None yet.</p>'}<div class="row gap"><button class="btn main" data-a="add">Add a folder</button>${folders.length ? `<button class="btn" data-a="scan">${S.scanning ? 'Looking…' : 'Look for new songs'}</button>` : ''}</div>
    <h2>Last.fm</h2>${f.user ? `<p>Connected as <b>${esc(f.user)}</b>. What you play, here and on your phone, is added to your profile.${f.waiting ? ` ${many(f.waiting, 'song')} waiting to be sent.` : ''}</p>${f.problem ? `<div class="note bad">${esc(f.problem)}</div>` : ''}<div class="row gap">${/connect again/.test(f.problem) ? '<button class="btn main" data-a="fmgo">Connect again</button>' : ''}<button class="btn" data-a="fmleave">Disconnect</button></div>` : f.connecting ? `<p>Last.fm has opened in your browser. Press “Yes, allow access” there, then come back here.</p><div class="row gap"><button class="btn main" data-a="fmdone">I’ve allowed it</button><button class="btn" data-a="fmleave">Cancel</button></div>` : `<p>Shows what you’re listening to on your Last.fm profile, and keeps your history there. Making a new key now needs Last.fm Pro, which costs money; a key you already have still works. ListenBrainz, below, is the free choice.</p>${f.ready ? '<div class="row gap"><button class="btn main" data-a="fmgo">Connect</button></div>' : `<p>Copy the two codes of your key to here. With Last.fm Pro you can <button class="addr" data-a="fmpage" style="text-decoration:underline">make a key at Last.fm</button>: type any name, and leave the callback address empty.</p><div style="display:grid;gap:8px;margin-top:10px"><input type="text" name="key" placeholder="API key" aria-label="API key" autocomplete="off" spellcheck="false"><input type="password" name="secret" placeholder="Shared secret" aria-label="Shared secret" autocomplete="off"></div><div class="row gap"><button class="btn main" data-a="fmgo">Connect</button></div>`}`}
    ${lbWords(lb, 'What you play, here and on your phone,')}`}
    <h2>Europa</h2><label class="set"><span>Update by itself</span><input type="checkbox" data-upd ${S.noUpdates ? '' : 'checked'}><small data-ust>${esc(updateWords())}</small></label><div class="row" style="margin-bottom:8px"><button class="btn" data-a="look">Look for a new version</button></div>${S.browsers.length > 1 ? `<label class="set"><span>Draw Europa’s window with</span><select data-browser><option value="">${S.browsers[0].id === 'brave' ? 'Brave (chosen by itself)' : 'Whatever is there'}</option>${S.browsers.map(x => `<option value="${x.id}"${x.id === S.browser ? ' selected' : ''}>${esc(x.name)}</option>`).join('')}</select><small>Brave keeps most advertisements out of the videos. Takes effect the next time you open Europa.</small></label>` : ''}${S.canAutostart ? `<label class="set"><span>Small player on top of other windows</span><input type="checkbox" data-pop ${S.popout ? 'checked' : ''}><small>Shows up while something plays and Europa isn’t in front. Drag it where you like; double-click it to come back.</small></label><label class="set"><span>Start with Windows</span><input type="checkbox" data-auto ${S.autostart ? 'checked' : ''}><small>Without a window, so that your phone can reach your music. Turn on sharing under Phone as well.</small></label>` : ''}<div class="row gap"><button class="btn" data-a="report">Report a problem</button><button class="btn" data-a="quit">Close Europa completely</button></div><p style="margin-top:14px">Europa ${esc(S.version)}, by Solless. <a href="licenses.txt" target="_blank">Licenses</a> · <a href="CREDITS.txt" target="_blank">Where the pictures come from</a></p>`;
  }; await paint(); S.updatePing = () => { const x = $('[data-ust]', d); if (x) x.textContent = updateWords(); }; S.fmPing = () => { if (d.isConnected && !filling(d)) paint(); };
  d.onchange = guard(async e => { if (e.target.dataset.book !== undefined) { e.stopPropagation(); await post('books', {folder: e.target.dataset.book, on: e.target.checked}); toast(e.target.checked ? 'They’re in the Library now, under Books.' : 'They’re ordinary music again.'); } if (e.target.dataset.upd !== undefined) { e.stopPropagation(); S.noUpdates = !e.target.checked; keep(); } if (e.target.dataset.pop !== undefined) { e.stopPropagation(); S.popout = e.target.checked; remember(); popout(); } if (e.target.dataset.browser !== undefined) { e.stopPropagation(); S.browser = e.target.value; keep(); toast('Close Europa’s window and open it again to use it.'); } if (e.target.dataset.auto !== undefined) { e.stopPropagation(); await post('autostart?on=' + (e.target.checked ? 1 : 0)); S.autostart = e.target.checked; } });
  d.onclick = guard(async e => {
    const t = e.target.closest('button'), a = t?.dataset.a; if (!t) return;
    if (t.dataset.rm && await ask('Remove this folder from Europa?', 'The music itself stays where it is.', {yes: 'Remove'})) { await post('folders/remove?path=' + encodeURIComponent(t.dataset.rm)); await paint(); }
    if (a === 'report') writeReport(); if (a === 'far') connectFar(); if (a === 'farall') await useForAll(); if (a === 'farleave') await leaveFar(); if (a === 'farback') await backFar(); if (a === 'farforget' && await ask(`Forget ${farName()}?`, `To go there again you’ll need a new code.${S.known.all ? ' Your name and friends stay there; podcasts, stations and videos stay here as well.' : ''}`, {yes: 'Forget'})) { await post('far/forget'); S.known = null; await paint(); }
    if (a === 'add') { await addFolder(); await paint(); } if (a === 'scan') { S.scanning = true; await post('scan'); await paint(); }
    if (a === 'look') { t.disabled = true; try { S.update = await post('update/look'); S.updatePing(); updateCard(); if (!S.update.newer) toast(S.update.version ? 'This is the newest version.' : 'No newer version can be seen on GitHub.'); } finally { t.disabled = false; } }
    if (/^lb/.test(a) && await lbDo(a, t, d)) await paint();
    if (a === 'fmpage') await post('lastfm/page'); if (a === 'fmgo') { const k = $('[name=key]', d); if (k && (!k.value.trim() || !$('[name=secret]', d).value.trim())) return toast('Fill in both codes from Last.fm.'); t.disabled = true; try { await post('lastfm/connect', k ? {key: k.value, secret: $('[name=secret]', d).value} : {}); } finally { t.disabled = false; } await paint(); }
    if (a === 'fmdone') { await post('lastfm/finish'); await paint(); toast('Last.fm is connected.'); } if (a === 'fmleave') { await post('lastfm/leave'); await paint(); }
    if (a === 'quit' && await ask('Close Europa completely?', 'Your phone can’t play your music until you open Europa again.', {yes: 'Close'})) { engine.pause(); keep(); await wait(200); await post('quit'); }
  });
});

// ---- a report about something that doesn't work

function writeReport() {
  const d = $('#ask'), f = $('form', d), agent = navigator.userAgent, v = native ? native.version() : S.version, on = native ? 'Android app' : S.web ? 'a browser' : S.windows ? 'Windows' : 'Linux', kind = /Android [\d.]+|iPhone|iPad|Windows NT|Mac OS X|Linux/.exec(agent)?.[0] || '';
  const facts = [`Europa ${v}, ${on}${kind && !(on === kind) ? ' (' + kind + ')' : ''}`, `Page drawn by ${/(Edg|Chrome|Firefox|Version)\/\d+/.exec(agent)?.[0] || 'something else'}`, ...(S.far ? [`Playing another Europa’s music, ${S.far.full ? 'with a computer’s code' : 'with an ordinary code'}`] : []), `${S.tracks.length} songs, open: ${S.tab || 'nothing'}`, ...(troubles.length ? ['Last errors:', ...troubles.map(x => '- ' + x)] : [])].join('\n');
  f.innerHTML = `<h2>Report a problem</h2><p>What went wrong, and what were you doing?</p><textarea name="v" rows="5" maxlength="2000" aria-label="What went wrong" style="word-break:normal"></textarea><p style="margin-top:12px">This is added:</p><p class="note" style="font-size:12px;max-height:22vh" data-facts></p><p style="font-size:13px">The report opens on GitHub, where you can read it once more before you send it. You need a free GitHub account, and everybody can read it there, so leave out names and passwords.</p><div class="row"><button class="btn" value="no" type="button">Cancel</button><button class="btn" value="copy" type="button">Copy</button><button class="btn main" value="yes">Go to GitHub</button></div>`;
  $('[data-facts]', f).textContent = facts; const box = $('textarea', f), text = () => `${box.value.trim()}\n\n---\n${facts}`, copy = () => navigator.clipboard?.writeText(text()).then(() => true, () => false) ?? Promise.resolve(false);
  $('[value=no]', f).onclick = () => d.close('no'); $('[value=copy]', f).onclick = async () => toast(await copy() ? 'The report is copied.' : 'It couldn’t be copied.'); d.returnValue = 'no'; d.showModal(); box.focus();
  d.addEventListener('close', guard(async () => {
    if (d.returnValue !== 'yes') return; if (!box.value.trim()) return toast('Write a few words about what went wrong first.');
    const title = box.value.trim().split('\n')[0].slice(0, 70), long = encodeURIComponent(title + text()).length > 1700; let body = text(); // longer addresses don't open everywhere
    if (long) { const ok = await copy(); body = ok ? '(The report is copied already: press Ctrl+V here to put it in.)' : body.slice(0, 400); }
    if (S.web) { const u = `https://github.com/Nox-Requiem/Europa/issues/new?title=${encodeURIComponent(title)}&body=${encodeURIComponent(body)}`; if (native) location.href = u; else window.open(u, '_blank', 'noopener'); } else await post('report', {title, body});
    if (long) toast('The report is copied. Paste it on the page that opens.');
  }), {once: true});
}

// ---- friends

let friendPart; const friendTools = async () => { if (!friendPart) { const m = await import('./friends.js'); m.meet({esc, api, post, toast, guard, ask, menu, many, ago, icon, pick, loadLists, remember, open, videos: videoTools, current, drive, stash, unstash, followSong, followVideo, followNothing: () => { if (!engine.playing) return; engine.pause(); }}); friendPart = m; } return friendPart; };
async function drawFriends(b) { const p = await friendTools(); if (S.tab === 'friends') p.draw(b); }
const leaveRoom = () => friendPart?.leave();
/** What's on now, for the others in the room. */
function current() {
  const v = videoPart?.showing(); if (v && (v.playing || !engine.playing)) return {kind: 'video', id: v.video, t: v.title, by: v.who, playing: v.playing, pos: v.pos, len: v.len};
  const t = now(); return t && !t.far && !t.r && !t.live ? {kind: 'music', id: t.id, t: t.t, by: t.a || t.aa || '', al: t.al || '', len: length(), c: !!t.c, f: t.f, playing: engine.playing, pos: engine.time, next: S.queue[engine.after?.() - 1] || ''} : null;
}
function drive(what, v, at) { // someone in our room pressed something
  const c = current(); if (!c) return; if (c.kind === 'video') { if (at !== undefined && Math.abs(at - c.pos) > 2) videoPart.drive('seek', at); videoPart.drive(what, v); return; }
  if (what === 'play' ? !engine.playing : what === 'pause' ? engine.playing : true) act(what === 'pause' ? 'play' : what, v);
}
const stash = () => { const o = {queue: S.queue, base: S.base, i: S.i, at: engine.time}; engine.pause(); return o; };
function unstash(o) { engine.pause(); engine.repeat(S.repeat); videoPart?.close(); S.queue = o.queue; S.base = o.base; S.i = o.i; if (S.queue.length) engine.set(S.queue, S.i, false, o.at); else { engine.stop(); engine.relist([], -1); } songChanged(); buttons(); refresh('queue'); }
let settled = 0;
function followSong(t, on, pos) {
  videoPart?.close(); S.by.set(t.id, t); if (S.queue[S.i] !== t.id) { S.queue = [t.id]; S.base = [t.id]; S.i = 0; settled = Date.now() + 2500; engine.repeat('off'); engine.set(S.queue, 0, on, pos); refresh('queue'); return; }
  if (on !== engine.playing && !(on && t.len && pos > t.len - 1)) { on ? engine.play() : engine.pause(); if (!on) engine.seek(pos); } if (on && Math.abs(engine.time - pos) > 1.2 && Date.now() > settled && !(t.len && pos > t.len - 2)) { settled = Date.now() + 2500; engine.seek(pos); }
}
async function followVideo(v, on, pos) { engine.pause(); (await videoTools()).follow(v, on, pos); }
// friends see what's on; the others in the room follow it
let onAir = ''; function noted() {
  popout(); if (S.web && !own()) return; friendPart?.state(); const v = videoPart?.showing(), t = now(), x = v?.playing ? {kind: 'video', title: v.title, by: v.who, left: v.len - v.pos} : engine.playing && t ? {kind: 'music', note: !!S.far && !t.live && !t.far && !isTalk(t), title: t.live && S.onAir[t.id] || t.t, by: t.live ? t.t : t.a || t.aa || '', left: length() - engine.time} : {kind: '', title: '', by: '', left: 0}, k = x.kind + x.title;
  if (k !== onAir) { onAir = k; post('friends/now', {...x, left: Number.isFinite(x.left) ? x.left : 0}).catch(() => { onAir = ''; }); }
}
let videoPart; const videoTools = async () => { videoPart ||= await import('./videos.js'); videoPart.meet({dragRows, move, esc, api, post, toast, guard, ask, menu, make, many, ago, icon, open, native, remember, told: noted, guest: () => !!friendPart?.guest(), steer: (...a) => friendPart?.steer(...a), leaveRoom: () => friendPart?.guest() ? (leaveRoom(), true) : false, shared: id => friendPart?.sharing('video', id), give: async (...a) => (await friendTools()).give(...a), pauseMusic: () => engine.playing && engine.pause()}); return videoPart; };
async function drawVideos(b) { const p = await videoTools(); if (S.tab === 'videos') p.draw(b); }
let discPart; async function drawDisc(b) { discPart ||= await import('./cd.js'); if (S.tab === 'disc') discPart.draw(b, {esc, api, post, toast, guard, many, ask, make, long, open, refresh, loadLists, icon}); }

// ---- songs kept on the phone

const keepHere = ids => { const l = ids.filter(x => !mine(x) && !S.kept.has(x)); native.keep(songsFor(l)); toast(`Copying ${many(l.length, 'song')} to this phone…`); };
const songsFor = l => JSON.stringify(l.map(about));
const unkeep = ids => { native.unkeep(JSON.stringify(ids)); for (const x of ids) S.kept.delete(x); refresh(S.tab); };

// ---- how it looks

let paintSky, drawMoon, turn = .36, tip = .12, speed = 0, level = [], beat = 0, lastFrame = 0;
function dress() {
  const L = S.look, r = document.documentElement.style, blend = (a, b, k) => '#' + [1, 3, 5].map(i => Math.round(parseInt(a.slice(i, i + 2), 16) * (1 - k) + parseInt(b.slice(i, i + 2), 16) * k).toString(16).padStart(2, '0')).join('');
  r.setProperty('--ice', L.ice); r.setProperty('--deep', L.deep); r.setProperty('--deep2', blend(L.deep, L.ice, .24)); r.setProperty('--deep3', blend(L.deep, L.ice, .46)); r.setProperty('--glass', L.glass);
  native?.look(L.ice, L.deep); document.body.classList.toggle('art', L.art); document.body.classList.toggle('plain', L.plain); paintSky({kind: L.sky, ice: L.ice, deep: L.deep, many: L.many, move: L.twinkle}); redraw = true;
}
let redraw = true;
function frame(t) {
  requestAnimationFrame(frame); if (document.hidden || !drawMoon || winamp || t - lastFrame < 31 || !$('#screen').hidden) return; const dt = Math.min(.1, (t - lastFrame) / 1000); lastFrame = t;
  if (innerWidth <= 760 && S.tab) return; // it's covered
  const L = S.look, data = L.bars ? engine.bars() : null; let low = 0; if (data) for (let i = 2; i < 10; i++) low += data[i] / 255 / 8; beat += ((data ? Math.max(0, low - .45) * 1.1 : 0) - beat) * .25;
  speed *= .955; const calm = matchMedia('(prefers-reduced-motion:reduce)').matches ? 0 : L.spin; turn = (turn - dt * calm / 95 + speed) % 1;
  const c = $('#moon'), size = Math.round(Math.min(1400, c.clientWidth * Math.min(2, devicePixelRatio || 1)));
  if (size && (calm || Math.abs(speed) > 1e-5 || beat > .002 || redraw || c.width !== size)) { drawMoon({turn, tip, size, ice: L.ice, deep: L.deep, beat}); redraw = false; }
  if (L.bars && !native) bars($('#bars'), data, [getComputedStyle(document.documentElement).getPropertyValue('--deep3'), L.ice], level); else if (level.length) { $('#bars').width = 0; level = []; }
  if (engine.playing) progress();
}
function handle() { // turned by hand
  const c = $('#moon'); c.addEventListener('pointerdown', e => { c.setPointerCapture(e.pointerId); let x = e.clientX, y = e.clientY; const k = 1 / (c.clientWidth / 1.5 * Math.PI); speed = 0; c.onpointermove = e => { speed = (x - e.clientX) * k; turn = turn + speed; tip = Math.max(-1.1, Math.min(1.1, tip + (e.clientY - y) * k * 5)); x = e.clientX; y = e.clientY; redraw = true; }; c.onpointerup = c.onpointercancel = () => { c.onpointermove = null; }; });
}

async function classic() {
  const n = S.look.skin; if (winamp && (!n || n !== winamp.name)) { winamp.close(); winamp = null; $('#winamp').hidden = true; $('#app').hidden = false; }
  if (n && !winamp) try { const m = await import('./skin.js'); const r = await fetch(n === '*' ? 'europa.wsz' : 'api/skin?name=' + encodeURIComponent(n)); if (!r.ok) throw new Error('That skin is gone.'); winamp = await m.wear($('#winamp'), await r.arrayBuffer(), n, {S, act, engine, song, now, who, length, setQueue, equalize, remember, clock, leave: () => { S.look.skin = ''; remember(); classic(); refresh('look'); }, files: () => { S.look.skin = ''; classic(); open('library'); }}); $('#winamp').hidden = false; $('#app').hidden = true; winamp.start(); }
    catch (e) { oops(e); S.look.skin = ''; remember(); }
}

// ---- updates

const newerThan = (a, b) => { const x = String(a).split('.').map(Number), y = String(b).split('.').map(Number); for (let i = 0; i < 3; i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) > (y[i] || 0); return false; };
const top_ = TopUpdate({app: 'Europa', button: $('#topup'), text: native ? 'It’s downloaded, and then Android asks you to install it. Your music and playlists stay.' : 'It’s fetched and checked already. Europa closes for a moment and opens again. Your music and playlists stay.', what: native ? 'Update' : 'Restart now', colors: {main: '#a6dcff', back: '#0a1020'},
  async look() { S.update = await post('update/look'); S.updatePing?.(); updateCard(); const v = usable(); if (!v && S.update.newer) { toast(`Europa ${S.update.version} is being fetched.`); return ''; } if (!v && !S.update.version) throw new Error('No version can be seen on GitHub. Is this device online?'); return v; },
  async go() { if (native) { toast('Downloading…'); native.update(); } else { keep(); await wait(200); await post('update/now'); } }});
const usable = () => { const u = S.update || {}; return native && u.app && u.version && newerThan(u.version, native.version()) || !S.web && !native && u.stage === 'ready' ? u.version : ''; };
function updateCard() { $('#topup').hidden = !!S.web && !native; top_.is(usable()); }

// ---- starting

const loadPhone = async () => { S.mine = await phone.songs(f => new Promise((ok, no) => { replies.set(++calls, r => r.status === 200 ? ok(r.text) : no(new Error('The phone’s songs couldn’t be read.'))); f(calls); })); };
/** Which songs the library shows. All of them can be played, whichever it is. */
function sources() { S.tracks = native && S.src === 'phone' ? S.mine : S.theirs; const l = [...S.mine, ...S.theirs]; S.order = new Map(l.map((t, i) => [t.id, i])); const apart = [...S.by].filter(([k]) => /^[pfrl]_/.test(k)); S.by = new Map([...l.map(t => [t.id, t]), ...apart]); }
function source(k) { if (!S.linked) return; S.src = k; native.here(k === 'phone'); localStorage.setItem('europa.src', k); sources(); }
const take = l => { S.theirs = l.tracks; sources(); S.scanning = l.scanning; S.folders = l.folders; };
async function load() { if (native && !S.linked) { take({tracks: [], scanning: false, folders: []}); S.progress = {...await api('progress').catch(() => ({})), ...phone.progress()}; return loadLists(); } const l = await api('library'); if (native) native.store('library', JSON.stringify(l)); S.away = false; take(l); if (!native) S.progress = await api('progress').catch(() => S.progress); else { const [a, c] = await Promise.all([false, true].map(home => api('progress', undefined, 'GET', home).catch(() => S.progress))); S.progress = {...c, ...a, ...phone.progress()}; } await loadLists(); }
function loadKept() { // a phone keeps a copy of the list, so that it opens at once and also without a connection
  const l = S.linked && native?.stored('library'); if (!l) return false; try { take(JSON.parse(l)); S.progress = phone.progress(); S.lists = [...phone.lists(), ...JSON.parse(localStorage.getItem('europa.lists') || '[]')]; } catch { return false; }
  load().then(() => { refresh('library', 'lists', 'queue'); songChanged(); }).catch(e => { if (e.status === 401) { native.forget(); sessionStorage.setItem('europa.why', '1'); location.reload(); } else { S.away = true; toast('Your computer can’t be reached. Songs on this phone still play.'); } }); return true;
}
function live() {
  if (native) addEventListener('europa', guard(async e => { // what Europa on this phone tells
    const {kind, name, data} = e.detail; if (kind !== 'live') return; if (name === 'update') { S.update = data; updateCard(); return; } if (name === 'listenbrainz') { if (S.tab === 'look' && !S.home) S.fmPing?.(); return; } if (name === 'ready') { api('update').then(x => { S.update = x; updateCard(); }).catch(() => { }); return; } if (!own()) return;
    if (name === 'videos') videoPart?.changed(); if (name === 'podcasts') podPart?.changed(); if (name === 'radio') { if (data?.id) { S.onAir[data.id] = data.title; onAirNow(data.id); } else radioPart?.changed(); } if (name === 'friends' && (friendPart || data?.new)) await (await friendTools()).changed(data);
  }));
  if (S.remote && !native) addEventListener('focus', () => load().then(() => refresh('library', 'lists')).catch(() => { })); if (S.web) return;
  const e = new EventSource('api/live'); let lost;
  const on = (n, fn) => e.addEventListener(n, x => guard(fn)(JSON.parse(x.data)));
  on('scan', async d => { S.scanning = d.busy; if (d.error) toast(d.error); if (d.busy && d.found) { const p = $('.empty p'); if (p && S.tab === 'library') p.textContent = `${d.found.toLocaleString()} songs so far.`; } if (d.busy && !d.found) S.had = S.tracks.length; if (d.more) { await load(); if (S.tab === 'library' && !S.arg && $('#body').scrollTop < 60 && !document.activeElement?.closest('#body input')) refresh('library'); } if (!d.busy) { const n = S.had ?? S.tracks.length; S.had = undefined; await load(); if (!(S.arg && S.tab === 'library')) refresh('library'); refresh('lists', 'queue'); songChanged(); if (S.tab === 'look') S.fmPing?.(); if (S.tracks.length > n) toast(`${many(S.tracks.length - n, 'new song')}.`); } });
  on('playlists', async () => { await loadLists(); if (S.tab === 'lists' && !S.arg) refresh('lists'); }); on('opened', opened); on('far', async x => { if (x.gone) return location.reload(); if (!x.ok) return toast(`${farName()} can’t be reached. Europa keeps trying.`); await load(); refresh('library', 'lists', 'queue'); friendPart?.changed(); toast(`${farName()} is back.`); }); on('disc', d => discPart?.job(d)); on('videos', () => videoPart?.changed()); on('do', w => popped_(w)); on('podcasts', () => podPart?.changed()); on('radio', x => { if (x?.id) { S.onAir[x.id] = x.title; onAirNow(x.id); } else radioPart?.changed(); }); on('update', x => { S.update = x; updateCard(); S.updatePing?.(); }); on('bye', () => { e.close(); engine.pause(); keep(); toast('Europa is updating, and opens again in a moment.'); setTimeout(() => window.close(), 900); }); on('friends', async x => (friendPart || x?.new) && (await friendTools()).changed(x)); on('friend', async x => (await friendTools()).hear(x)); on('share', () => S.tab === 'phone' && S.sharePing?.()); for (const n of ['lastfm', 'listenbrainz']) on(n, () => S.tab === 'look' && S.fmPing?.()); on('played', () => S.view === 'played' && S.tab === 'library' && !S.arg && refresh('library'));
  on('quit', () => { e.close(); engine.pause(); window.close(); setTimeout(() => { document.body.innerHTML = '<div class="empty" style="position:fixed;inset:0;place-content:center"><h1>Europa is closed.</h1><p>You can close this window.</p></div>'; }, 300); });
  e.onerror = () => { clearTimeout(lost); lost = setTimeout(() => e.readyState !== 1 && toast('Europa stopped. Close this window and open Europa again.'), 4000); }; e.onopen = () => clearTimeout(lost);
}
async function opened() { let ids = await api('opened'); if (ids?.length) { if (S.far) ids = ids.map(t => { S.by.set(t.id, {...t, far: true, own: true}); return t.id; }); await load(); play(ids); } }

// ---- another Europa's music in this window

/** A whole link has the address and the code in it. */
const linkOf = s => /^\s*(https?:\/\/[\w.:[\]-]+)\/?#([A-Za-z0-9]{4}-?[A-Za-z0-9]{4})\s*$/.exec(s);
const splitLink = f => { f.url.addEventListener('input', () => { const m = linkOf(f.url.value); if (m) { f.url.value = m[1]; f.code.value = m[2]; } }); };
/** Makes the connected Europa the home of everything that's personal. */
async function useForAll() {
  const n = farName(), h = await api('far/home'), taken = h.home || h.friends || h.owner;
  if (!await ask(taken ? `Does ${n} belong to ${h.owner ? '“' + h.owner + '”' : 'you'}?` : `Use ${n} for everything?`, taken ? `${n} already has ${h.owner ? `the name “${h.owner}”` : 'a profile'} and ${many(h.friends, 'friend')}. Only go on if that’s you: this computer then uses that name and friends list. If it’s someone else’s computer, press Cancel.${h.own ? `\n\nThe ${many(h.own, 'friend')} on this computer will need a new invite.` : ''}` : `Your name, friends, podcasts, radio stations and videos then live on ${n}, and are the same on all your own devices. What you have on this computer goes along. Only do this if ${n} is yours.`, {yes: taken ? 'That’s me' : 'Use it for everything'})) return;
  toast('Moving…'); await post('far/everything'); sessionStorage.setItem('europa.note', `Everything is on ${n} now, and the same on all your devices.`); S.moving = true; location.reload();
}
const farName = () => S.known?.name || S.known?.url.replace(/^https?:\/\//, '') || 'The other Europa';
async function goOver(what, body) { // the page starts again with the other music
  await leaveRoom(); clearTimeout(saver); await keep(); const was = S.moving; S.moving = true; try { await post(what, body); } catch (e) { S.moving = was; throw e; } engine?.pause(); location.reload();
}
const leaveFar = async () => { if (await ask('Use this computer’s music?', `You can go back to the music on ${farName()} at any time, in Settings.`, {yes: 'Go on'})) await goOver('far/leave'); };
const backFar = () => goOver('far/back');
function connectFar() {
  const c = $('#connect'), was = !$('#app').hidden, shut = () => { c.hidden = true; $('#app').hidden = false; }; $('#app').hidden = true; c.hidden = false;
  c.innerHTML = `<form><img src="icon.png" alt=""><h1>EUROPA</h1><p>On the other computer, open Europa, choose <b>Phone</b>, then “Make a code for my device”. On a server without a window, run <b class="addr">europa --pair-own</b>. Paste the link it gives you, or type the address and the code.</p><label>Address<input name="url" type="text" inputmode="url" autocomplete="off" spellcheck="false" placeholder="http://192.168.1.20:47960" value="${esc(S.known?.url || '')}" required></label><label>Code<input name="code" type="text" autocomplete="off" spellcheck="false" placeholder="ABCD-EFGH" required></label><div class="err" role="alert"></div><button class="btn main">Connect</button><button class="btn" type="button">Cancel</button></form>`;
  const f = $('form', c), [go, no] = $$('button', f); splitLink(f); f.url.focus(); no.onclick = () => was ? shut() : location.reload(); f.onkeydown = e => { e.stopPropagation(); if (e.key === 'Escape') no.click(); };
  f.onsubmit = async e => { e.preventDefault(); go.disabled = true; $('.err', f).textContent = ''; try { sessionStorage.setItem('europa.offer', '1'); await goOver('far/connect', {url: f.url.value, code: f.code.value}); } catch (x) { $('.err', f).textContent = x.message; go.disabled = false; } };
}
function farAway(e) { // it can't be reached, or doesn't know this computer any more
  const c = $('#connect'), gone = e.status === 410; document.body.classList.remove('loading'); $('#app').hidden = true; c.hidden = false; const line = new EventSource('api/live'); for (const n of ['bye', 'quit']) line.addEventListener(n, () => { line.close(); window.close(); });
  c.innerHTML = `<form><img src="icon.png" alt=""><h1>EUROPA</h1><p>${esc(e.message)}</p><p class="addr">${esc(S.far.name ? S.far.name + ', ' + S.far.url : S.far.url)}</p><button class="btn main">${gone ? 'Connect again' : 'Try again'}</button><button class="btn" type="button" data-a="own">Use this computer’s music</button></form>`;
  const f = $('form', c); f.onsubmit = x => { x.preventDefault(); gone ? connectFar() : location.reload(); }; $('[data-a=own]', f).onclick = guard(async () => { S.moving = true; await post('far/leave'); location.reload(); });
  if (!gone) setInterval(() => f.isConnected && api('playlists').then(() => location.reload()).catch(() => { }), 8000);
}

// ---- a picture code: the phone's camera opens the address in a browser, and from there it's one press to the app

const appLink = (url, code) => `intent://connect?url=${encodeURIComponent(url)}&code=${encodeURIComponent(code)}#Intent;scheme=europa;package=app.europa;S.browser_fallback_url=${encodeURIComponent('https://github.com/Nox-Requiem/Europa/releases/latest')};end`;
const pairApp = async (url, code) => { const r = await new Promise(r => { replies.set(++calls, r); native.pair(calls, url, code); }); if (r.status === 200) { try { const x = JSON.parse(r.text); if (x.note) sessionStorage.setItem('europa.note', x.note); else if (x.own) sessionStorage.setItem('europa.note', 'This phone is yours now: your name, friends, podcasts, radio and videos are the same here.'); } catch { } } else throw new Error(r.status ? (() => { try { return JSON.parse(r.text).error; } catch { return 'That address isn’t Europa.'; } })() : 'Europa can’t be reached there. Check the address, and that the phone is on the same network or Tailscale is on.'); };
/** The app's own camera: finds a picture code of Europa's and gives its address and code, or null. */
function scan() {
  const o = document.createElement('div'); o.id = 'scan'; o.innerHTML = '<video playsinline muted></video><div class="aim"></div><p role="status">Point the phone at the picture in Europa, under Phone.</p><button class="btn">Cancel</button>'; document.body.append(o); const v = $('video', o), say = s => { $('p', o).textContent = s; }; let stream, over = false;
  return new Promise(async done => {
    const end = x => { if (over) return; over = true; stream?.getTracks().forEach(t => t.stop()); o.remove(); removeEventListener('europa', away); document.removeEventListener('visibilitychange', gone); native.depth?.(S.tab ? 1 : 0); done(x); }, away = e => e.detail.kind === 'back' && end(null), gone = () => { if (document.hidden && stream) end(null); };
    $('button', o).onclick = () => end(null); addEventListener('europa', away); document.addEventListener('visibilitychange', gone); native.depth?.(1);
    try {
      if (!window.jsQR) await new Promise((ok, no) => { const s = document.createElement('script'); s.src = 'jsQR.js'; s.onload = ok; s.onerror = no; document.head.append(s); });
      stream = await navigator.mediaDevices.getUserMedia({audio: false, video: {facingMode: 'environment', width: {ideal: 1280}, height: {ideal: 720}}}); if (over) return stream.getTracks().forEach(t => t.stop()); v.srcObject = stream; await v.play();
    } catch (e) { if (!over) say(e?.name === 'NotAllowedError' ? 'Europa isn’t allowed to use the camera. You can allow it in the phone’s settings, or type the address and the code.' : 'The camera can’t be used now. Type the address and the code instead.'); return; }
    const c = document.createElement('canvas'), g = c.getContext('2d', {willReadFrequently: true}); let other = 0;
    while (!over) {
      if (v.videoWidth) { const k = Math.min(1, 900 / Math.max(v.videoWidth, v.videoHeight)); c.width = v.videoWidth * k; c.height = v.videoHeight * k; g.drawImage(v, 0, 0, c.width, c.height); const r = window.jsQR(g.getImageData(0, 0, c.width, c.height).data, c.width, c.height, {inversionAttempts: 'attemptBoth'}), m = r && /^(https?:\/\/[\w.:[\]-]+)\/#([A-Za-z0-9]{4}-?[A-Za-z0-9]{4})$/.exec(r.data); if (m) return end({url: m[1], code: m[2]}); if (r?.data && !other++) say('That’s a code of something else. In Europa on your computer, open Phone and make a code.'); }
      await wait(120);
    }
  });
}
async function scanIn() { // scanning it is a yes; only when kept songs would go is there a question
  const x = await scan(); if (!x) return; const now = JSON.parse(native.connection()).url;
  if (now && now !== x.url && S.kept.size && !await ask('Connect to this Europa?', `${x.url}\n\nSongs kept on this phone are removed.`, {yes: 'Connect'})) return;
  toast('Connecting…'); await pairApp(x.url, x.code); native.moved(!!now && now !== x.url);
}
const linked = guard(async () => { // the app was opened with one
  const l = native?.link?.(); if (!l) return false; const {url, code} = JSON.parse(l), now = JSON.parse(native.connection()).url;
  if (!now) { connect('', url, code, true); return true; }
  if (!await ask('Connect to this Europa?', `${url}\n\n${now === url ? 'You’re connected to it already. This renews the connection.' : 'This phone then plays the music from there. Songs kept on this phone are removed.'}`, {yes: 'Connect'})) return true;
  await pairApp(url, code); native.moved(now !== url); return true;
});

/** The first time on a phone: its own music, a computer's, or both. */
function welcome() {
  const c = $('#connect'); document.body.classList.remove('loading'); $('#app').hidden = true; c.hidden = false; native.depth(0);
  c.innerHTML = '<form><img src="icon.png" alt=""><h1>EUROPA</h1><p>Where’s your music? You can always add the other one later.</p><button class="btn main" type="button" data-w="phone">On this phone</button><button class="btn" type="button" data-w="far">On my computer</button><p style="font-size:13px">Videos, podcasts, radio and friends work either way. For music on a computer, Europa has to be installed there too, on Windows or Linux.</p></form>';
  $('form', c).onclick = e => { const w = e.target.dataset.w; if (w === 'far') connect('', '', '', true); if (w === 'phone') onlyPhone(); };
}
const onlyPhone = () => { localStorage.setItem('europa.phone', '1'); if (!phone.allowed()) sessionStorage.setItem('europa.ask', '1'); location.reload(); };
function connect(why, at = '', code = '', back = false) { // on a phone or another computer, the first time; back: there's something to go back to
  const c = $('#connect'), running = !!engine; document.body.classList.remove('loading'); $('#app').hidden = true; c.hidden = false; const hash = code || decodeURIComponent(location.hash.slice(1)), phoneWeb = !native && /Android/.test(navigator.userAgent) && hash;
  c.innerHTML = `<form><img src="icon.png" alt=""><h1>EUROPA</h1>${phoneWeb ? `<a class="btn main" href="${esc(appLink(location.origin, hash))}">Open in the Europa app</a><p>Don’t have it yet? <a href="https://github.com/Nox-Requiem/Europa/releases/latest" target="_blank" rel="noopener">Get Europa.apk</a>, then scan the picture again.</p><p>Or listen in this browser:</p>` : at ? '<p>Connect this phone to the music at this address?</p>' : `<p>On your computer, open Europa and choose <b>Phone</b>. For your own phone, press “Make a code for my device”.</p>${native ? '<button class="btn main" type="button" data-scan>Scan the code</button><p>Or type it here:</p>' : ''}`}${native ? `<label>Address<input name="url" type="text" inputmode="url" autocapitalize="none" autocomplete="off" spellcheck="false" placeholder="http://192.168.1.20:47960" value="${esc(at)}" required></label>` : ''}<label>Code<input name="code" type="text" autocapitalize="characters" autocomplete="off" spellcheck="false" placeholder="ABCD-EFGH" value="${esc(hash)}" required></label><div class="err" role="alert">${esc(why || '')}</div><button class="btn${phoneWeb ? '' : ' main'}">${phoneWeb ? 'Use this browser' : 'Connect'}</button>${native ? `<button class="btn" type="button" data-back>${back ? 'Back' : 'Play the music on this phone'}</button>` : ''}</form>`;
  const f = $('form', c), eye = $('[data-scan]', f), no = $('[data-back]', f); if (native) native.depth(back ? 1 : 0);
  const away = e => { if (e.detail.kind === 'back' && f.isConnected && !$('#scan')) leave(); }, leave = () => { removeEventListener('europa', away); if (!back) return onlyPhone(); if (!running) return localStorage.getItem('europa.phone') ? location.reload() : welcome(); c.hidden = true; c.innerHTML = ''; $('#app').hidden = false; native.depth(S.tab ? 1 : 0); }; if (no) { no.onclick = leave; if (back) addEventListener('europa', away); }
  if (native) splitLink(f);
  if (eye) { $('.btn:not([data-scan])', f).classList.remove('main'); eye.onclick = async () => { $('.err', f).textContent = ''; try { await scanIn(); } catch (e) { $('.err', f).textContent = e.message; } }; }
  f.onsubmit = async e => {
    e.preventDefault(); const b = $('button.btn:not([data-scan])', f); b.disabled = true; $('.err', f).textContent = '';
    try { if (native) { let u = f.url.value.trim().replace(/\/+(#.*)?$/, ''); if (!/^https?:\/\//.test(u)) u = 'http://' + u; if (!/:\d+$/.test(u) && u.startsWith('http://')) u += ':47960'; const was = JSON.parse(native.connection()).url; if (was && was !== u && S.kept.size && !await ask('Connect to this computer?', 'The copies of the other computer’s songs are removed from this phone.', {yes: 'Connect'})) { b.disabled = false; return; } await pairApp(u, f.code.value); native.moved(!!was && was !== u); return; }
      else await post('pair', {code: f.code.value, name: /iPhone|iPad|Android|Windows|Mac|Linux/.exec(navigator.userAgent)?.[0] + ' browser', cookie: true}); history.replaceState(null, '', location.pathname); location.reload(); } catch (e) { $('.err', f).textContent = e.message; b.disabled = false; }
  };
}

const began = Date.now();
async function start() {
  paintSky = sky($('#sky')); $('#shut').innerHTML = icon('close'); if (matchMedia('(pointer:coarse)').matches) document.body.classList.add('touch');
  S.remote = S.web = !!native; let v = {};
  if (native) { S.kept = new Set(JSON.parse(native.kept())); { const c = JSON.parse(native.connection()); S.linked = !!c.url; S.home = !!c.own; } S.src = S.linked ? localStorage.getItem('europa.src') || 'server' : 'phone'; native.here(S.src === 'phone');
    if (!S.linked) { const why = sessionStorage.getItem('europa.why'); sessionStorage.removeItem('europa.why'); if (why || !localStorage.getItem('europa.phone')) { dress(); addEventListener('europa', e => e.detail.kind === 'link' && linked()); return await linked() || (why ? connect('This phone was disconnected. Make a new code.') : welcome()); } }
    await loadPhone().catch(oops); recall(JSON.parse(localStorage.getItem('europa.v1') || '{}')); }
  else try { v = await api('settings'); S.web = !!v.remote; S.known = v.far || null; S.far = S.known?.off ? null : S.known; S.remote = S.web || !!S.far && !S.far.full; S.version = v.version; S.windows = v.windows; S.autostart = v.autostart; S.canAutostart = v.canAutostart; S.browsers = v.browsers || []; recall(S.web ? JSON.parse(localStorage.getItem('europa.v1') || '{}') : v.settings); } catch (e) { dress(); if (e.status === 401 && !/icon/.test(e.message)) return connect(); document.body.classList.remove('loading'); $('#app').hidden = true; $('#connect').hidden = false; $('#connect').innerHTML = `<p>${esc(e.message)}</p>`; return; }
  dress(); try { if (!loadKept()) await load(); } catch (e) { if (S.far && !S.web) { S.moving = true; return farAway(e); } if (S.remote && e.status === 401) { if (native) native.forget(); return connect('This device was disconnected. Make a new code.'); } if (!native) throw e; S.progress = phone.progress(); S.lists = phone.lists(); toast(e.message); }
  engine = native ? new AppEngine(tell, about) : new WebEngine(tell); window.engine = engine; ring = dial($('#dial'), act); engine.repeat(S.repeat); engine.volume(S.muted ? 0 : S.volume); engine.balance(S.balance); boost(S.boost); engine.eq(S.eqOn, S.eq, S.pre);
  const old = native ? {at: 0} : S.web ? JSON.parse(localStorage.getItem('europa.v1') || '{}') : v.settings;
  await episodes(S.queue).catch(() => { }); engine.resume = resumeAt;
  const still = native ? JSON.parse(native.state()) : null;
  if (still?.id) { S.queue = still.queue; S.i = still.i; S.shuffle = still.shuffle; S.repeat = still.repeat; engine.repeat(S.repeat); if (still.base?.length) S.base = still.base; await episodes(S.queue).catch(() => { }); engine.hear(still); }
  else { const id = S.queue[S.i]; S.queue = S.queue.filter(song); S.i = S.queue.indexOf(id); if (S.i < 0 && S.queue.length) S.i = 0; if (S.queue.length) engine.set(S.queue, S.i, false, song(id) ? old?.at || 0 : 0); else S.i = -1; }
  tabs(); buttons(); songChanged(); handle(); live(); document.body.classList.remove('loading');
  if (native) api('update').then(x => { S.update = x; updateCard(); }).catch(() => { }); document.addEventListener('error', e => { const c = e.target.tagName === 'IMG' && e.target.closest('.cover'); if (c) { c.innerHTML = icon('library', 22); const t = native && song(/[?&]id=(m_\w+)/.exec(e.target.src)?.[1]); if (t) t.c = false; } }, true); addEventListener('resize', () => { if (S.slim !== slim()) { S.slim = slim(); tabs(); } }); S.slim = slim();
  $('#tabs').onclick = e => { const t = e.target.closest('[data-tab]')?.dataset.tab; if (t) open(t === S.tab && !S.arg ? '' : t); }; $('#shut').onclick = () => { const p = {radio: radioPart, podcasts: podPart}[S.tab]; p?.searching() ? p.back() : open(''); };
  if (!S.web && innerWidth > 760 || !S.tracks.length) open('library');
  if (!S.web) opened().catch(() => { });
  if (!native && 'mediaSession' in navigator) for (const [k, fn] of [['play', () => engine.play()], ['pause', () => engine.pause()], ['stop', () => act('stop')], ['nexttrack', () => act('next')], ['previoustrack', () => act('prev')], ['seekto', d => act('seek', d.seekTime)], ['seekforward', () => act('skip', 10)], ['seekbackward', () => act('skip', -10)]]) try { navigator.mediaSession.setActionHandler(k, fn); } catch { }
  addEventListener('keydown', e => {
    if (e.target.closest('input,select,dialog,#menu') || e.ctrlKey || e.metaKey || e.altKey) return; const onButton = e.target.closest('button,[role=button]');
    const k = {ArrowRight: ['skip', 5], ArrowLeft: ['skip', -5], n: ['next'], p: ['prev'], s: ['shuffle'], r: ['repeat'], m: ['mute']}[e.key]; if (e.key === ' ' && !onButton) act('play'); else if (e.key === 'ArrowUp' && !S.tab) act('volume', Math.min(1, S.volume + .05)); else if (e.key === 'ArrowDown' && !S.tab) act('volume', Math.max(0, S.volume - .05)); else if (e.key === '/' ) { open('library'); $('#body input')?.focus(); } else if (videoPart?.key(e)) { } else if (e.key === 'Escape' && S.tab) { if (!stepBack()) open(''); } else if (k) act(...k); else return; e.preventDefault();
  });
  $('#stage').addEventListener('wheel', e => { if (!native) act('volume', Math.max(0, Math.min(1, S.volume - Math.sign(e.deltaY) * .04))); }, {passive: true});
  addEventListener('europa', e => { const d = e.detail; if (d.kind === 'link') linked(); else if (d.kind === 'phone') { S.refused = !d.ok; loadPhone().then(() => { sources(); refresh('library', 'lists', 'queue', 'look'); }).catch(oops); } else if (d.kind === 'kept') { S.kept.add(d.id); $$(`.song-row[data-id="${d.id}"]`).forEach(r => { if (!$('.kept', r)) r.querySelector('time').insertAdjacentHTML('beforebegin', '<span class="kept">●</span>'); }); if (!d.left) toast('Copied to this phone.'); } else if (d.kind === 'keepfailed') toast(d.text); else if (d.kind === 'updatefailed') { toast(d.text); updateCard(); } else if (d.kind === 'back') { if ($('#connect').hidden && !$('#scan') && !stepBack()) open(''); } else if (d.kind === 'order') { S.queue = d.queue; S.i = d.i; S.shuffle = d.shuffle; S.repeat = d.repeat; S.base = d.base.length ? d.base : [...d.queue]; engine.i = d.i; remember(); buttons(); refresh('queue'); } else if (d.kind === 'shown' && Date.now() - began > 5000) loadPhone().then(load).then(() => refresh('library', 'lists')).catch(() => { }); });
  document.addEventListener('visibilitychange', () => { if (document.hidden && !native) keep(); }); addEventListener('pagehide', () => { if (S.moving) return; if (!S.web) navigator.sendBeacon?.('api/settings', JSON.stringify({...Object.fromEntries(REMEMBER.map(k => [k, S[k]])), at: engine.time})); else keep(); });
  setInterval(() => engine.playing && keep(), 20000); if (!native) setInterval(waiting, 500);
  try { drawMoon = await europa($('#moon')); } catch (e) { console.error(e); }
  requestAnimationFrame(frame); classic(); if (!S.web) friendTools().then(async p => { await p.load(); if (!$('dialog[open]')) await p.welcome(); await p.changed(); }).catch(() => { }); api('update').then(x => { S.update = x; updateCard(); }).catch(() => { }); window.ready = true; if (native) linked();
  const note = sessionStorage.getItem('europa.note'); if (note) { sessionStorage.removeItem('europa.note'); toast(note); }
  if (!S.web && S.known?.full && !S.known.all && sessionStorage.getItem('europa.offer')) { sessionStorage.removeItem('europa.offer'); setTimeout(guard(useForAll), 900); }
  if (native && sessionStorage.getItem('europa.ask')) { sessionStorage.removeItem('europa.ask'); native.phoneAsk(); }
}
start().catch(e => { document.body.classList.remove('loading'); console.error(e); oops(e); });
