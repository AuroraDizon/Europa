// Internet radio: stations found by name, or added by their address. Next and previous go to another station.
import {S, $, own} from './app.js';

let U, all = [], found = null, body = null, asked = '';
export const meet = t => { U ||= t; };
const e = s => U.esc(s);
export const track = s => ({id: s.id, t: s.t, a: s.a || 'Radio', al: '', len: 0, c: true, f: 'radio', live: true, h: own()});
export async function load() { all = await U.api('radio'); for (const s of all) S.by.set(s.id, track(s)); return all; }
export async function changed() { await load().catch(() => { }); if (S.tab === 'radio' && !found && document.activeElement?.id !== 'r-add') paint(); }
export async function draw(b) { body = b; found = null; b.innerHTML = '<p>One moment…</p>'; try { await load(); } catch (x) { b.innerHTML = `${U.top()}<div class="note bad">${e(x.message)}</div>`; b.onclick = U.topped; return; } if (S.tab === 'radio') paint(); }
/** The line under a station: the song that's on, if it says so. */
export const line = s => S.queue[S.i] === s.id && S.onAir[s.id] || s.a || '';
export function said(id) { const x = document.querySelector(`.ep[data-id="${id}"] small`), s = all.find(s => s.id === id); if (x && s) x.textContent = line(s); }

const KINDS = ['jazz', 'classical', 'ambient', 'rock', 'news'].map(k => `<button class="btn" data-k="${k}">${k[0].toUpperCase() + k.slice(1)}</button>`).join('');
export const searching = () => !!found;
/** One step back: from what was found to the stations. */
export function back() { if (!found) return false; found = null; paint(); return true; }

function paint() {
  const b = body, y = b.scrollTop;
  b.innerHTML = `${U.top()}<form class="row" style="flex-wrap:nowrap"><input type="text" id="r-add" placeholder="A station, a kind of music, or an address" aria-label="A station, a kind of music, or an address" autocomplete="off" spellcheck="false"><button class="btn main">Find</button></form>
  ${found ? `<div class="row gap"><button class="btn" data-a="close">${U.icon('back', 17)}My stations</button></div><h2 style="margin-top:14px">Found</h2>${found.map((s, i) => `<div class="line-item"><div class="grow">${e(s.t)}<small>${e(s.a || '')}</small></div>${all.some(x => x.url === s.url) ? '<span style="color:var(--faint)">Added</span>' : `<button class="btn" data-f="${i}">Add</button>`}</div>`).join('') || '<p>Nothing by that name. Try a kind of music, such as “jazz”, or the station’s address.</p>'}`
    : all.length ? `<div style="margin-top:12px">${all.map((s, i) => `<div class="ep${S.queue[S.i] === s.id ? ' on' : ''}" data-e="${i}" data-id="${s.id}" role="button" tabindex="0">${all.length > 1 ? `<span class="grip" title="Drag to move">${U.icon('grip', 18)}</span>` : ''}<span class="cover"><img src="api/cover?id=${s.id}" loading="lazy" alt=""></span><div class="grow"><b>${e(s.t)}</b><small>${e(line(s))}</small></div><button class="icon" data-m="${i}" aria-label="More about ${e(s.t)}">${U.icon('more')}</button></div>`).join('')}</div><h2>Find more</h2><div class="row">${KINDS}</div>`
    : `<div class="empty"><h2>No stations yet</h2><p>Type a station’s name or a kind of music to find some, or paste the address of a stream.</p><div class="row" style="justify-content:center">${KINDS}</div></div>`}`;
  const i = $('#r-add', b), f = $('form', b); i.value = found ? asked : '';
  const find = async s => { const k = $('form button', b); k.disabled = true; k.textContent = 'Looking…'; try { if (/^\S+\.\S+$/.test(s) || /^https?:/i.test(s)) await add({url: s}); else { asked = s; found = await U.api('radio/search?q=' + encodeURIComponent(s)); paint(); body.scrollTop = 0; } } finally { if (k.isConnected) { k.disabled = false; k.textContent = 'Find'; } } };
  f.onsubmit = U.guard(async ev => { ev.preventDefault(); const s = i.value.trim(); if (s) await find(s); });
  b.onclick = U.guard(async ev => {
    if (U.topped(ev) || ev.target.closest('.grip')) return; const x = ev.target.closest('[data-f]'), k = ev.target.closest('[data-k]')?.dataset.k, m = ev.target.closest('[data-m]'), n = ev.target.closest('[data-e]')?.dataset.e;
    if (ev.target.closest('[data-a=close]')) { found = null; paint(); } else if (k) await find(k); else if (x) { x.disabled = true; x.textContent = 'Adding…'; try { await add(found[x.dataset.f], true); x.textContent = 'Added'; } catch (y) { x.disabled = false; x.textContent = 'Add'; throw y; } }
    else if (m) U.menu({type: 'click', currentTarget: m}, menuOf(all[m.dataset.m])); else if (n !== undefined) all[n].id === S.queue[S.i] ? U.act('play') : U.play(all.map(s => s.id), +n);
  });
  if (!found && all.length > 1) b.querySelectorAll('.ep').forEach((r, i) => U.dragRows(r, i, async (k, to) => { all = U.move(all, k, to); paint(); await U.post('radio/order', all.map(s => s.id)); }));
  b.querySelectorAll('.ep').forEach(r => r.onkeydown = ev => { if (ev.key === 'Enter' && ev.target === r) r.click(); }); b.scrollTop = y;
}
async function add(s, stay) { const r = await U.post('radio/add', s); await load(); if (!stay) { found = null; paint(); } U.toast(`“${r.t}” is added.`); }
const menuOf = s => [['Rename…', async () => { const n = await U.ask('Rename', '', {value: s.t, yes: 'Rename'}); if (n) { await U.post(`radio/rename?id=${s.id}&name=${encodeURIComponent(n)}`); await changed(); } }], ['Copy its address', async () => { await navigator.clipboard.writeText(s.url); U.toast('The address is copied.'); }], null, ['Remove…', async () => { if (await U.ask(`Remove “${s.t}”?`, '', {yes: 'Remove'})) { await U.post('radio/remove?id=' + s.id); await changed(); } }]];
