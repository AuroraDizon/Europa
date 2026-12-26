// Music videos from YouTube, watched in YouTube's own player where the moon is. Europa keeps the links,
// the small pictures, the playlists, and where you were.
import {S, $} from './app.js';
import {clock} from './dial.js';

let U, all = [], lists = [], view = 'recent', inside = '', now = null, line = [], frame = null, at = 0, len = 0, state = -1, ready = false, hello = 0, saved = 0, refused = false, body = null;
export const meet = t => { U ||= t; };
const get = id => all.find(v => v.id === id), link = id => 'https://www.youtube.com/watch?v=' + id;
async function load() { const d = await U.api('videos'); all = d.videos; lists = d.lists; }
export async function changed() { await load().catch(() => { }); if (S.tab === 'videos') paint(); }

export async function draw(b) { body = b; try { await load(); } catch (e) { b.innerHTML = `<div class="note bad">${U.esc(e.message)}</div>`; return; } if (S.tab === 'videos') paint(); }

const recent = () => all.filter(v => v.seen).sort((a, b) => b.seen - a.seen), byNew = () => [...all].sort((a, b) => b.at - a.at);
function paint() {
  const b = body, e = U.esc, y = b.scrollTop, typed = $('#v-link', b)?.value || '', typing = document.activeElement?.id === 'v-link', p = lists.find(l => l.id === inside); if (inside && !p) inside = '';
  b.innerHTML = `<form class="row" id="v-add" style="flex-wrap:nowrap"><input type="text" id="v-link" inputmode="url" placeholder="Paste a YouTube link" aria-label="YouTube link" autocomplete="off" spellcheck="false"><button class="btn main">Add</button></form>
  <div class="row" style="margin-top:8px"><button class="btn" data-a="browse">${U.icon('out', 17)}Find videos on YouTube</button>${U.native ? '' : `<button class="btn" data-a="import">${U.icon('lists', 17)}Import a playlist</button>`}</div>
  ${p ? `<div class="row" style="margin-top:12px"><button class="btn" data-a="back">${U.icon('back', 17)}Playlists</button></div><div class="head" style="margin-top:14px"><div class="grow"><h2>${e(p.name)}</h2><small style="color:var(--soft)">${U.many(p.tracks.length, 'video')}</small><div class="row gap"><button class="btn main" data-a="play" data-vl="${p.id}">${U.icon('play', 15)}Play</button><button class="btn" data-a="mix">${U.icon('shuffle', 17)}Shuffle</button>${S.remote ? '' : '<button class="btn" data-a="give">Share</button>'}<button class="icon" data-a="more" aria-label="More">${U.icon('more')}</button></div></div></div>`
    : `<div class="seg" role="group" aria-label="Show">${[['recent', 'Recently watched'], ['all', 'All'], ['lists', 'Playlists']].map(([k, n]) => `<button data-v="${k}" class="${view === k ? 'on' : ''}">${n}</button>`).join('')}</div>`}<div id="v-list"></div>`;
  const i = $('#v-link', b); i.value = typed; if (typing) i.focus();
  $('#v-add', b).onsubmit = U.guard(async ev => { ev.preventDefault(); if (!i.value.trim()) return; if (playlistIn(i.value) && !/[?&]v=|youtu\.be\//.test(i.value)) { const u = i.value; i.value = ''; return bring(u, $('#v-add button', b)); } const k = $('#v-add button', b); k.disabled = true; try { const v = await U.post('videos/add', {url: i.value, list: inside}); i.value = ''; if (!inside) view = 'all'; await load(); paint(); U.toast(`“${v.t}” is added.`); } finally { k.disabled = false; } });
  b.onclick = U.guard(async ev => {
    const t = ev.target.closest('[data-a],[data-v]'); if (!t || t.closest('.v-row')) return; const a = t.dataset.a;
    if (t.dataset.v) { view = t.dataset.v; paint(); } if (a === 'back') { inside = ''; view = 'lists'; paint(); } if (a === 'browse') go(''); if (a === 'import') { const u = await U.ask('Import a playlist', 'Open the playlist on YouTube, copy its link and paste it here. It has to be public or unlisted.', {value: '', yes: 'Import'}); if (u) await bring(u, t); }
    if (a === 'give') U.give('video', p, t); if (a === 'play' && p.tracks.length) { if (now && lineOf === p.id && !U.native) { state === 1 || state === 3 ? say('pauseVideo') : say('playVideo'); } else { play(p.tracks[0], p.tracks); lineOf = p.id; heads(); } } if (a === 'mix' && p.tracks.length) { const l = [...p.tracks]; for (let i = l.length - 1; i > 0; i--) { const j = Math.random() * (i + 1) | 0; [l[i], l[j]] = [l[j], l[i]]; } play(l[0], l); lineOf = p.id; heads(); }
    if (a === 'more') U.menu({type: 'click', currentTarget: t}, listMenu(p)); if (a === 'new') await make();
  });
  const o = $('#v-list', b);
  if (!p && view === 'lists') {
    o.innerHTML = `<div class="row" style="margin-bottom:8px"><button class="btn" data-a="new">${U.icon('plus', 17)}New playlist</button></div>`;
    for (const l of lists) { const r = row(l.name, U.many(l.tracks.length, 'video'), l.tracks[0]); r.onclick = ev => { if (ev.target.closest('.more')) U.menu({type: 'click', currentTarget: $('.more', r)}, listMenu(l)); else { inside = l.id; body.scrollTop = 0; paint(); } }; o.append(r); }
    if (!lists.length) o.append(U.make('<p>Make playlists for your music videos, such as “Live” or “Eighties”. Add videos with ••• next to them.</p>'));
  } else {
    const l = p ? p.tracks.map(get).filter(Boolean) : view === 'recent' ? recent() : byNew(), ids = l.map(v => v.id);
    if (!l.length) o.append(Object.assign(U.make(`<h2>${p ? 'Empty so far' : view === 'recent' ? 'Nothing watched yet' : 'No videos yet'}</h2><p>${p ? 'Paste a link above to add a video here.' : view === 'recent' && all.length ? 'Videos you watch show up here, the newest first.' : 'Find a video on YouTube, copy its link and paste it above.'}</p>`), {className: 'empty'}));
    l.forEach((v, k) => {
      const r = row(v.t, [v.by, view === 'recent' && !p ? U.ago(v.seen) : ''].filter(Boolean).join(' · '), v.id, v, !!p); r.dataset.id = v.id; r.classList.toggle('on', now?.id === v.id);
      r.onclick = ev => { if (ev.target.closest('.grip')) return; if (ev.target.closest('.out')) U.guard(takeOut)(v, p); else if (ev.target.closest('.more')) U.menu({type: 'click', currentTarget: $('.more', r)}, videoMenu(v, p)); else { play(v.id, p ? ids : [v.id]); lineOf = p?.id || ''; heads(); } }; r.oncontextmenu = ev => { ev.preventDefault(); U.menu(ev, videoMenu(v, p)); };
      if (p) { $('.more', r).insertAdjacentHTML('beforebegin', `<button class="icon out" aria-label="Remove from this playlist" title="Remove from this playlist">${U.icon('close', 18)}</button>`); drag(r, k, p); r.addEventListener('keydown', ev => { const to = k + (ev.key === 'ArrowUp' ? -1 : ev.key === 'ArrowDown' ? 1 : 0); if (ev.altKey && to !== k && to >= 0 && to < l.length) { ev.preventDefault(); moveTo(p, k, to).then(() => body.querySelectorAll('.v-row')[to]?.focus()); } }); }
      o.append(r);
    });
  }
  heads(); b.scrollTop = y;
}
function row(name, sub, pic, v, grip) {
  const r = document.createElement('div'), part = v?.len && v.pos ? Math.min(1, v.pos / v.len) : 0; r.className = 'v-row'; r.tabIndex = 0; r.setAttribute('role', 'button');
  r.innerHTML = `${grip ? `<span class="grip" title="Drag to move">${U.icon('grip', 18)}</span>` : ''}<span class="shot">${pic ? `<img src="api/thumb?id=${U.esc(pic)}" loading="lazy" alt="">` : U.icon('video', 26)}${v?.len ? `<time>${clock(v.len)}</time>` : ''}${part > .02 && part < .97 ? `<i style="width:${part * 100}%"></i>` : ''}</span><span class="txt"><b>${U.esc(name)}</b><small>${U.esc(sub)}</small></span><button class="icon more" aria-label="More about ${U.esc(name)}">${U.icon('more')}</button>`;
  $('img', r)?.addEventListener('error', ev => ev.target.remove()); r.addEventListener('keydown', ev => { if (ev.key === 'Enter' && ev.target === r) r.click(); }); return r;
}
async function moveTo(p, k, to) { const l = [...p.tracks]; l.splice(to, 0, ...l.splice(k, 1)); p.tracks = l; if (now && line.length > 1 && [...line].sort().join() === [...l].sort().join()) line = l; paint(); await U.post('videos/list', p); }
function drag(r, k, p) {
  $('.grip', r).addEventListener('pointerdown', e => {
    e.preventDefault(); const rows = [...r.parentNode.children], h = r.offsetHeight, y0 = e.clientY + body.scrollTop; let to = k; r.classList.add('moving'); r.setPointerCapture(e.pointerId);
    r.onpointermove = e => { const d = e.clientY + body.scrollTop - y0; r.style.transform = `translateY(${d}px)`; to = Math.max(0, Math.min(rows.length - 1, Math.round(k + d / h))); rows.forEach((x, i) => { if (x !== r) x.style.transform = i > k && i <= to ? `translateY(${-h}px)` : i < k && i >= to ? `translateY(${h}px)` : ''; }); };
    r.onpointerup = r.onpointercancel = e => { r.onpointermove = r.onpointerup = r.onpointercancel = null; if (e.type === 'pointerup' && to !== k) U.guard(moveTo)(p, k, to); else paint(); };
  });
}

const playlistIn = s => /[?&]list=([A-Za-z0-9_-]{10,80})/.exec(s)?.[1];
/** YouTube's own player says which videos are in a playlist (up to 200). */
function videosOf(list) {
  return new Promise((yes, no) => {
    const f = document.createElement('iframe'); f.referrerPolicy = 'strict-origin-when-cross-origin'; f.tabIndex = -1; f.setAttribute('aria-hidden', 'true'); f.style.cssText = 'position:fixed;left:-2000px;width:400px;height:240px;border:0'; f.src = `https://www.youtube-nocookie.com/embed/videoseries?list=${list}&enablejsapi=1&origin=${encodeURIComponent(location.origin)}`;
    const end = (fn, x) => { clearInterval(ask); clearTimeout(late); removeEventListener('message', hear); f.remove(); fn(x); }, gone = () => end(no, new Error('That playlist can’t be read. It may be private, empty, or not there any more.'));
    const hear = e => { if (e.source !== f.contentWindow || e.origin !== 'https://www.youtube-nocookie.com') return; let d; try { d = JSON.parse(e.data); } catch { return; } if (Array.isArray(d.info?.playlist) && d.info.playlist.length) end(yes, d.info.playlist.filter(x => /^[\w-]{11}$/.test(x))); else if (d.event === 'onError') gone(); };
    const ask = setInterval(() => f.contentWindow?.postMessage(JSON.stringify({event: 'listening', id: 1, channel: 'widget'}), '*'), 300), late = setTimeout(() => end(no, new Error('YouTube couldn’t be reached. Is there an internet connection?')), 20000); addEventListener('message', hear); document.body.append(f);
  });
}
async function bring(u, button) {
  if (U.native) throw new Error('Import playlists in Europa on your computer. They show up here too.');
  const id = playlistIn(u); if (!id) throw new Error('That isn’t a link to a YouTube playlist. It has “list=” in it.'); if (/^RD|^WL$|^LL$/.test(id)) throw new Error('YouTube makes that list just for you, so it can’t be imported. Save its videos in a playlist of your own first.');
  if (button) button.disabled = true; U.toast('Reading the playlist…');
  try { const ids = await videosOf(id), r = await U.post('videos/import', {list: id, ids}); await load(); inside = r.id; view = 'lists'; if (S.tab === 'videos') { body.scrollTop = 0; paint(); } U.toast(r.added ? `“${r.name}”: ${U.many(r.added, 'video')} added.${r.missing ? ` ${r.missing} can’t be seen on YouTube any more.` : ''}${ids.length === 200 ? ' YouTube gives the first 200 of a list.' : ''}` : `“${r.name}” is up to date.`); } finally { if (button?.isConnected) button.disabled = false; }
}

async function make(ids = []) { const n = await U.ask('New playlist', '', {value: 'Music videos', yes: 'Make it'}); if (!n) return; await U.post('videos/list', {name: n, tracks: ids}); await load(); paint(); U.toast(`“${n}” is made.`); }
async function takeOut(v, p) { const k = p.tracks.indexOf(v.id); await U.post('videos/list', {...p, tracks: p.tracks.filter(x => x !== v.id)}); await load(); paint(); U.toast(`“${v.t}” is out of the playlist.`, async () => { const q = lists.find(l => l.id === p.id); if (!q || q.tracks.includes(v.id)) return; await U.post('videos/list', {...q, tracks: q.tracks.toSpliced(k, 0, v.id)}); await load(); if (S.tab === 'videos') paint(); }); }
const videoMenu = (v, p) => [['Play', () => play(v.id, p ? p.tracks : [v.id])], ['Add to a playlist…', () => choose(v)], ['Watch on YouTube', () => go(v.id)], ['Copy the link', async () => { await navigator.clipboard.writeText(link(v.id)); U.toast('The link is copied.'); }], null,
  ...(p ? [['Remove from this playlist', () => takeOut(v, p)]] : []), ['Delete from Europa…', async () => { if (await U.ask(`Delete “${v.t}”?`, 'It goes from your list and playlists. It stays on YouTube.', {yes: 'Delete'})) { if (now?.id === v.id) close(); await U.post('videos/remove?id=' + v.id); await load(); paint(); } }]];
function choose(v) { setTimeout(() => U.menu({type: 'contextmenu', clientX: innerWidth / 2, clientY: innerHeight / 3}, [['New playlist…', () => make([v.id])], ...(lists.length ? [null] : []), ...lists.map(l => [l.name, async () => { if (l.tracks.includes(v.id)) return U.toast(`It’s already in “${l.name}”.`); await U.post('videos/list', {...l, tracks: [...l.tracks, v.id]}); await load(); paint(); U.toast(`Added to “${l.name}”.`); }])])); }
const listMenu = l => [...(S.remote ? [] : [['Share with friends…', () => U.give('video', l)]]), ...(l.from && !U.native ? [['Look for new videos on YouTube', () => bring('?list=' + l.from)]] : []), ['Rename…', async () => { const n = await U.ask('Rename', '', {value: l.name, yes: 'Rename'}); if (n) { await U.post('videos/list', {...l, name: n}); await load(); paint(); } }], ['Delete…', async () => { if (await U.ask(`Delete “${l.name}”?`, 'The videos stay in your list.', {yes: 'Delete'})) { await U.post('videos/unlist?id=' + l.id); inside = ''; await load(); paint(); } }]];

function go(id) { if (id && now?.id === id) pause(); if (U.native) location.href = id ? link(id) : 'https://www.youtube.com/'; else if (S.web) window.open(id ? link(id) : 'https://www.youtube.com/', '_blank', 'noopener'); else U.post('videos/open?id=' + id).catch(e => U.toast(e.message)); }

// ---- watching

const say = (func, args = []) => frame?.contentWindow?.postMessage(JSON.stringify({event: 'command', func, args, id: 1, channel: 'widget'}), '*');
/** Off, the whole playlist, or this video: its own switch, apart from the music's. */
const LOOPS = {off: ['repeat', 'Loop: off'], all: ['repeat', 'Loop: all videos'], one: ['one', 'Loop: this video']};
function loop(next) { if (next) { S.vloop = {off: 'all', all: 'one', one: 'off'}[S.vloop] || 'all'; U.remember(); U.toast({off: 'Loop is off.', all: line.length > 1 ? 'Looping all videos of this list.' : 'Looping this video.', one: 'Looping this video.'}[S.vloop]); } const b = $('#screen [data-s=loop]'); if (!b) return; const [i, n] = LOOPS[S.vloop] || LOOPS.off; b.innerHTML = U.icon(i); b.classList.toggle('lit', S.vloop !== 'off'); b.title = n; b.setAttribute('aria-label', n); b.setAttribute('aria-pressed', S.vloop !== 'off'); }
const extra = new Map(); let quiet = 0, lineOf = '';
/** The big button of a playlist that's on pauses it. */
export function heads() { const x = document.querySelector('#body [data-vl]'); if (!x) return; const on = !!now && lineOf === x.dataset.vl && (state === 1 || state === 3); if (x.dataset.on !== String(on)) { x.dataset.on = on; x.innerHTML = `${U.icon(on ? 'pause' : 'play', 15)}${on ? 'Pause' : 'Play'}`; } }
/** Plays a video that needn't be in the list: from a friend's profile. */
export function watch(v) { extra.set(v.id, v); play(v.id, [v.id]); }
/** Follows a friend's video. */
export function follow(v, on, pos) {
  extra.set(v.id, v); if (now?.id !== v.id) { quiet = Date.now() + 5000; play(v.id, [v.id], {pos}); return; } if (!ready) return;
  if (Math.abs(at - pos) > 1.7) { quiet = Date.now() + 2500; at = pos; say('seekTo', [pos, true]); } if (on && state !== 1 && state !== 3) { quiet = Date.now() + 2500; say('playVideo'); } else if (!on && state === 1) { quiet = Date.now() + 1500; say('pauseVideo'); }
}
/** Someone in the room pressed something. */
export function drive(what, v) { if (!now) return; if (what === 'seek') { at = v; say('seekTo', [v, true]); } else if (what === 'play') say('playVideo'); else if (what === 'pause') say('pauseVideo'); else step(what === 'next' ? 1 : -1); }
function play(id, ids, by) {
  const v = get(id) || extra.get(id); if (!v) return; if (!by) { if (U.leaveRoom()) U.toast('You left the room.'); } line = ids;
  if (U.native) { U.post('videos/seen', {id, pos: 0}).catch(() => { }); go(id); return; } // the phone has YouTube's own app
  U.pauseMusic(); note(); const from = by ? Math.floor(by.pos) : v.pos && v.len && v.pos < v.len * .95 && v.pos > 8 ? Math.floor(v.pos) : 0; now = v; at = from; len = v.len || 0; state = -1; ready = refused = false; saved = Date.now(); clearInterval(hello);
  const o = $('#screen'), k = line.indexOf(id), many = line.length > 1; o.hidden = false; $('#face').style.visibility = 'hidden';
  o.innerHTML = `<div class="film"></div><div class="under"><div class="grow"><b>${U.esc(v.t)}</b><small>${U.esc([v.by, many ? `${k + 1} of ${line.length}` : ''].filter(Boolean).join(' · '))}</small></div>${many ? `<button class="icon" data-s="prev" aria-label="Previous video" title="Previous video">${U.icon('prev')}</button><button class="icon" data-s="next" aria-label="Next video" title="Next video">${U.icon('next')}</button>` : ''}${U.guest() ? '' : '<button class="icon" data-s="loop"></button>'}<button class="icon" data-s="out" aria-label="Watch on YouTube" title="Watch on YouTube">${U.icon('out')}</button><button class="icon" data-s="close" aria-label="Back to the moon" title="Back to the moon">${U.icon('close')}</button></div>`;
  frame = document.createElement('iframe'); frame.title = v.t; frame.allow = 'autoplay; encrypted-media; fullscreen; picture-in-picture'; frame.allowFullscreen = true; frame.referrerPolicy = 'strict-origin-when-cross-origin'; // YouTube wants to know who shows it
  frame.src = `https://www.youtube-nocookie.com/embed/${id}?enablejsapi=1&autoplay=1&playsinline=1&rel=0&start=${from}&origin=${encodeURIComponent(location.origin)}`; $('.film', o).append(frame);
  loop(); hello = setInterval(() => { if (ready) clearInterval(hello); else frame?.contentWindow?.postMessage(JSON.stringify({event: 'listening', id: 1, channel: 'widget'}), '*'); }, 400);
  o.onclick = ev => { const s = ev.target.closest('[data-s]')?.dataset.s; if (s === 'close') { if (U.leaveRoom()) return; close(); } else if (s === 'out') go(now.id); else if (s === 'loop') loop(true); else if (s) step(s === 'next' ? 1 : -1); };
  U.post('videos/seen', {id, pos: from, len}).catch(() => { }); if (innerWidth <= 760) U.open(''); else document.querySelectorAll('.v-row').forEach(r => r.classList.toggle('on', r.dataset.id === id));
}
addEventListener('message', e => {
  if (!frame || e.source !== frame.contentWindow || e.origin !== 'https://www.youtube-nocookie.com') return; let d; try { d = typeof e.data === 'string' ? JSON.parse(e.data) : e.data; } catch { return; }
  if (d.event === 'onReady' || d.event === 'initialDelivery') ready = true;
  if (d.event === 'onError' && !refused) { refused = true; const why = document.createElement('div'); why.className = 'refused'; why.innerHTML = `<div><h2>${d.info === 100 ? 'This video is gone' : 'This one only plays on YouTube'}</h2><p>${d.info === 100 ? 'It was removed, or made private.' : 'Its owner doesn’t allow it in other apps.'}</p><button class="btn main" data-s="out">Watch on YouTube</button></div>`; $('#screen .film').append(why); }
  const i = d.info || {}; if (typeof i.duration === 'number' && i.duration) len = i.duration; if (typeof i.currentTime === 'number') { const jump = Math.abs(i.currentTime - at) > 3 && state === 1 && ready; at = i.currentTime; if (jump) { U.told(); if (Date.now() > quiet) U.steer('seek', at); } }
  if (typeof i.playerState === 'number' && i.playerState !== state) { const was = state; state = i.playerState; ready = true; heads(); U.told(); if ((state === 1 || state === 2) && (was === 1 || was === 2) && Date.now() > quiet) U.steer(state === 1 ? 'play' : 'pause', 0, at); if (state === 1) U.pauseMusic(); if (state === 2) note(); if (state === 0) { at = 0; note(); if (U.guest()) { } else if (S.vloop === 'one' || S.vloop === 'all' && line.length < 2) { say('seekTo', [0, true]); say('playVideo'); } else step(1, true); } }
  if (Date.now() - saved > 20000 && state === 1) note();
});
function note() { if (!now || !ready) return; saved = Date.now(); Object.assign(now, {pos: at, len}); U.post('videos/seen', {id: now.id, pos: at, len}).catch(() => { }); }
function step(by, alone) { let k = line.indexOf(now.id) + by; if (k < 0 || k >= line.length) { if (alone && S.vloop !== 'all') return; k = (k + line.length) % line.length; } play(line[k], line); }
/** What's on, for the small player on top of other windows; and its buttons. */
export const showing = () => now && {title: now.t, who: now.by || '', video: now.id, playing: state === 1 || state === 3, pos: at, len};
export function act(what) { if (!now) return; if (what === 'play') { state === 1 ? say('pauseVideo') : say('playVideo'); } else step(what === 'next' ? 1 : -1); }
/** Stops the picture, because music starts. */
export function pause() { if (frame && state === 1) { say('pauseVideo'); note(); } }
export function close() { if (!now) return; setTimeout(heads); note(); setTimeout(() => U.told()); clearInterval(hello); frame = null; now = null; line = []; const o = $('#screen'); o.innerHTML = ''; o.hidden = true; $('#face').style.visibility = ''; document.querySelectorAll('.v-row.on').forEach(r => r.classList.remove('on')); }
/** Keys, while a video is on. */
export function back() { if (!inside) return false; inside = ''; view = 'lists'; paint(); return true; }
export function key(e) { if (!now) return false; if (e.key === 'Escape' && !S.tab) { close(); return true; } return false; }
addEventListener('pagehide', () => { if (now && ready) navigator.sendBeacon('api/videos/seen', JSON.stringify({id: now.id, pos: at, len})); });
