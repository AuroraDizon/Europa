// Podcasts: added by their address or found by name. Episodes play like songs do, and go on where they were left.
import {S, $, own} from './app.js';
import {clock} from './dial.js';

let U, d = {shows: [], fresh: []}, view = '', body = null, found = null, one = null;
export const meet = t => { U ||= t; };
const e = s => U.esc(s), pic = id => `<span class="cover"><img src="api/cover?id=p_${e(id)}" loading="lazy" alt=""></span>`;
export const track = x => ({id: x.id, t: x.t, a: x.a, al: x.a, len: x.len || 0, c: true, f: 'podcast', at: x.at, r: true, about: x.about, h: own()});
const learn = l => l.map(x => { const t = track(x); if (!S.by.get(t.id)?.about || t.about || S.by.get(t.id).h !== t.h) S.by.set(t.id, t); return t.id; });
export async function changed() { if (S.tab !== 'podcasts') return; await load().catch(() => { }); if (S.tab === 'podcasts' && !found && document.activeElement?.id !== 'p-add') view ? open(view) : paint(); }
async function load() { d = await U.api('podcasts'); learn(d.fresh); }
export async function draw(b) { body = b; b.innerHTML = '<p>One moment…</p>'; try { await load(); } catch (x) { b.innerHTML = `${U.top()}<div class="note bad">${e(x.message)}</div>`; b.onclick = U.topped; return; } if (S.tab === 'podcasts') { view = ''; found = null; paint(); } }

const day = at => at ? new Date(at * 1000).toLocaleDateString(undefined, {day: 'numeric', month: 'short', year: new Date(at * 1000).getFullYear() === new Date().getFullYear() ? undefined : 'numeric'}) : '';
/** How far something has been heard, in words. */
export const left = t => { const p = S.progress[t.id]; if (!p) return t.len ? U.long(t.len) : ''; if (p.done) return 'Heard'; const l = p.len || t.len; return p.pos > 20 && l ? U.long(l - p.pos) + ' left' : t.len ? U.long(t.len) : ''; };
export const line = id => { const p = S.progress[id], k = p && !p.done && p.len ? p.pos / p.len : 0; return k > .01 ? `<i class="far" style="width:${Math.min(100, k * 100)}%"></i>` : ''; };
export const speed = () => `<select data-speed aria-label="Speed">${[.8, 1, 1.1, 1.2, 1.3, 1.5, 1.75, 2].map(v => `<option value="${v}"${v === S.speed ? ' selected' : ''}>${v}× speed</option>`).join('')}</select>`;
function row(id, who) { const t = S.by.get(id), on = S.queue[S.i] === id; return `<div class="ep${on ? ' on' : ''}${S.progress[id]?.done ? ' heard' : ''}" data-e="${id}" data-id="${id}" role="button" tabindex="0">${who ? pic(id.slice(2)) : ''}<div class="grow"><b>${e(t.t)}</b><small>${e([who ? t.a : '', day(t.at), left(t)].filter(Boolean).join(' · '))}</small>${line(id)}</div>${S.kept.has(id) ? '<span class="kept" title="Kept on this phone">●</span>' : ''}<button class="icon" data-m="${id}" aria-label="More about ${e(t.t)}">${U.icon('more')}</button></div>`; }

export function back() { if (!found && !view) return false; found = null; view = ''; paint(); return true; }
export const searching = () => !!found;
function paint() {
  const b = body, y = b.scrollTop; b.onchange = null;
  b.innerHTML = `${U.top()}<form class="row" style="flex-wrap:nowrap"><input type="text" id="p-add" placeholder="Address of a podcast, or its name" aria-label="Address of a podcast, or its name" autocomplete="off" spellcheck="false"><button class="btn main">Add</button></form>
  ${found ? `<div class="row gap"><button class="btn" data-a="close">${U.icon('back', 17)}My podcasts</button></div><h2 style="margin-top:14px">Found</h2>${found.map((f, i) => `<div class="line-item"><div class="grow">${e(f.t)}<small>${e(f.by)}</small></div><button class="btn" data-f="${i}">Add</button></div>`).join('') || '<p>Nothing by that name. Try its address (RSS feed) instead.</p>'}`
    : d.shows.length ? `<h2>My podcasts</h2><div class="grid">${d.shows.map(s => `<button data-s="${s.id}">${pic(s.id)}<b>${e(s.t)}</b><small>${e(s.problem ? 'Can’t be reached now' : s.last ? 'New ' + U.ago(s.last) : U.many(s.count, 'episode'))}</small></button>`).join('')}</div><h2>Newest episodes</h2>${d.fresh.map(x => row(x.id, true)).join('')}`
    : `<div class="empty"><h2>No podcasts yet</h2><p>Type a podcast’s name to find it, or paste its address (its RSS feed, or its page at Apple Podcasts).</p></div>`}`;
  const i = $('#p-add', b); $('form', b).onsubmit = U.guard(async ev => {
    ev.preventDefault(); const s = i.value.trim(), k = $('form button', b); if (!s) return; k.disabled = true; k.textContent = 'Looking…';
    try { if (/^\S+\.\S+$/.test(s) || /^(https?|feed|podcast|pcast):/i.test(s)) await add(s); else { found = await U.api('podcasts/search?q=' + encodeURIComponent(s)); paint(); } } finally { if (k.isConnected) { k.disabled = false; k.textContent = 'Add'; } }
  });
  b.onclick = U.guard(async ev => {
    if (U.topped(ev)) return; const s = ev.target.closest('[data-s]')?.dataset.s, f = ev.target.closest('[data-f]'); if (ev.target.closest('[data-a=close]')) { found = null; return paint(); }
    if (f) { f.disabled = true; f.textContent = 'Adding…'; try { await add(found[f.dataset.f].url); } catch (x) { f.disabled = false; f.textContent = 'Add'; throw x; } } else if (s) open(s, true); else clicked(ev, d.fresh.map(x => x.id));
  }); keys(b); b.scrollTop = y;
}
async function add(u) { const r = await U.post('podcasts/add', {url: u}); found = null; await load(); U.toast(`“${r.t}” is added, with ${U.many(r.count, 'episode')}.`); await open(r.id, true); }
const keys = b => b.querySelectorAll('.ep').forEach(r => r.onkeydown = ev => { if (ev.key === 'Enter' && ev.target === r) r.click(); });
function clicked(ev, ids) { // an episode plays, and after it the newer ones
  const m = ev.target.closest('[data-m]'), x = ev.target.closest('[data-e]')?.dataset.e; if (m) return U.menu({type: 'click', currentTarget: m}, menuOf(m.dataset.m)); if (!x) return; if (S.queue[S.i] === x) return U.act('play');
  const show = S.by.get(x).a, l = ids.filter(i => S.by.get(i)?.a === show), k = l.indexOf(x); U.play([x, ...l.slice(0, k).reverse()].slice(0, 50), 0);
}
const menuOf = id => [...U.songMenu([id]).filter((x, i, l) => !x || !/^(Go to|Show the file)/.test(x[0])), null, [S.progress[id]?.done ? 'Mark as not heard' : 'Mark as heard', async () => { const t = S.by.get(id); if (S.progress[id]?.done) { delete S.progress[id]; await U.post('progress', {clear: [id]}); } else { const l = t.len || 1; S.progress[id] = {pos: l, len: l, done: true}; await U.post('progress', {id, pos: l, len: l}); } view ? open(view) : paint(); }]];

async function open(id, top) {
  view = id; const y = body.scrollTop; if (top) { body.innerHTML = '<p>One moment…</p>'; } if (top || one?.show.id !== id || one.show.checked !== d.shows.find(s => s.id === id)?.checked) { try { one = await U.api('podcasts/show?id=' + id); } catch (x) { view = ''; paint(); throw x; } } if (S.tab !== 'podcasts' || view !== id) return;
  const s = one.show, ids = learn(one.episodes), b = body; let n = 60;
  const fill = () => { $('#eps', b).innerHTML = ids.slice(0, n).map(x => row(x)).join('') + (n < ids.length ? `<div class="row gap"><button class="btn" data-a="more">Older episodes</button></div>` : ''); keys(b); };
  b.innerHTML = `<div class="row" style="margin-bottom:12px"><button class="btn" data-a="back">${U.icon('back', 17)}Podcasts</button></div><div class="head">${pic(s.id)}<div class="grow"><h2>${e(s.t)}</h2><small style="color:var(--soft)">${e([s.by, U.many(ids.length, 'episode')].filter(Boolean).join(' · '))}</small><div class="row gap">${speed()}<button class="icon" data-a="menu" aria-label="More">${U.icon('more')}</button></div></div></div>${s.problem ? `<div class="note bad">New episodes can’t be fetched now. ${e(s.problem)}</div>` : ''}${s.about ? `<p class="blurb">${e(s.about)}</p>` : ''}<div id="eps" style="margin-top:10px"></div>`; fill();
  b.onchange = ev => { if (ev.target.dataset.speed !== undefined) U.speed(+ev.target.value); };
  b.onclick = U.guard(async ev => {
    const a = ev.target.closest('[data-a]'); if (ev.target.closest('.blurb')) return ev.target.classList.toggle('all'); if (!a) return clicked(ev, ids); if (a.dataset.a === 'back') { view = ''; await load(); b.scrollTop = 0; paint(); } if (a.dataset.a === 'more') { n += 200; fill(); }
    if (a.dataset.a === 'menu') U.menu({type: 'click', currentTarget: a}, [['Look for new episodes', async () => { U.toast('Looking…'); await U.post('podcasts/refresh'); await load(); await open(id); U.toast('Up to date.'); }], ['Copy its address', async () => { await navigator.clipboard.writeText(s.url); U.toast('The address is copied.'); }], null, ['Remove…', async () => { if (await U.ask(`Remove “${s.t}”?`, 'You can add it again at any time.', {yes: 'Remove'})) { await U.post('podcasts/remove?id=' + id); view = ''; await load(); paint(); } }]]);
  }); b.scrollTop = top ? 0 : y;
}
