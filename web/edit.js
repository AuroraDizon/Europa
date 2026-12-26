// The small window for changing what's written in songs: one of them, or a whole album at once.
import {S, $, song, who} from './app.js';

/** "TheEarthSpinsRoundTheSun" becomes "The Earth Spins Round The Sun". */
export const split = s => /\s/.test(s) ? s : s.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2').replace(/([a-z])(\d)/g, '$1 $2').replace(/(\d)([A-Z])/g, '$1 $2').replace(/_+/g, ' ').trim();
const shrink = async f => { // covers don't need to be larger than this
  const m = await createImageBitmap(f), k = Math.min(1, 1000 / Math.max(m.width, m.height)), c = document.createElement('canvas'); c.width = Math.round(m.width * k); c.height = Math.round(m.height * k); const g = c.getContext('2d'); g.fillStyle = '#fff'; g.fillRect(0, 0, c.width, c.height); g.drawImage(m, 0, 0, c.width, c.height);
  return c.toDataURL('image/jpeg', .9);
};

export async function edit(ids, U) {
  const l = ids.map(song).filter(t => t && !t.r && !t.live && !t.far); if (!l.length) return; const e = U.esc, one = l.length === 1 ? l[0] : null, d = $('#edit'), f = $('form', d), info = one ? await U.api('edit?id=' + one.id) : null; let cover = null;
  const same = k => { const v = new Set(l.map(t => t[k] ?? '')); return v.size === 1 ? String([...v][0] || '') : null; }, FIELDS = [['a', 'Artist'], ['al', 'Album'], ['aa', 'Album artist'], ['y', 'Year'], ['g', 'Genre']], field = (k, n, v, x = '') => `<label class="${x}"><span>${n}</span><input type="text" data-k="${k}" value="${e(v ?? '')}" data-was="${e(v ?? '')}" ${v === null ? 'placeholder="(different ones; leave empty to keep them)" data-mixed' : ''} maxlength="400" autocomplete="off" spellcheck="false"></label>`;
  const pic = l.find(t => t.c), joined = l.some(t => split(t.t) !== t.t);
  f.innerHTML = `<h2>${one ? 'Edit song' : `Edit ${l.length} songs`}</h2><div class="top"><button type="button" class="cover" data-e="cover" title="Choose a cover" aria-label="Choose a cover">${pic ? `<img src="api/cover?id=${pic.id}&s=small&v=${Date.now()}" alt="">` : U.icon('library', 34)}<em>Change</em></button><div class="fields">${one ? field('t', 'Title', one.t, 'wide') : ''}${FIELDS.map(([k, n]) => field(k, n, same(k), k === 'a' || k === 'al' ? 'wide' : '')).join('')}${one ? field('n', 'Track number', one.n || '') + field('d', 'Disc', one.d || '') : ''}${one ? `<label class="wide"><span>File name</span><span class="file"><input type="text" data-file value="${e(info.file)}" data-was="${e(info.file)}" maxlength="180" autocomplete="off" spellcheck="false">${e(info.ext)}</span></label>` : ''}</div></div>
  ${one ? '' : `<div class="row" style="margin:14px 0 6px;justify-content:flex-start"><b class="grow" style="font-weight:400">Tracklist</b><button type="button" class="btn" data-e="number">Number from the top</button>${joined ? '<button type="button" class="btn" data-e="split">Split joined words</button>' : ''}</div><div class="tracks">${l.map((t, i) => `<div data-i="${i}"><span class="grip" title="Drag to move">${U.icon('grip', 18)}</span><input type="text" class="n" inputmode="numeric" value="${t.n || ''}" aria-label="Track number" maxlength="4"><input type="text" class="t" value="${e(t.t)}" aria-label="Title" maxlength="400" spellcheck="false"></div>`).join('')}</div>`}
  ${one && joined ? '<div class="row" style="justify-content:flex-start;margin-top:10px"><button type="button" class="btn" data-e="split">Split joined words in the title</button></div>' : ''}
  <p class="hint">${one ? info.inside ? 'This is written into the file itself. The sound stays exactly the same.' : 'This kind of file can’t hold these names, so Europa remembers them. Only the file’s name changes on your computer.' : 'For MP3 and FLAC this is written into the files themselves; for other kinds, Europa remembers it. The sound stays exactly the same.'}</p><div class="err" role="alert"></div><div class="row"><button type="button" class="btn" data-e="no">Cancel</button><button class="btn main" data-e="yes">Save</button></div>`;
  const list = $('.tracks', f), rows = () => [...list.children];
  f.onclick = async ev => {
    const a = ev.target.closest('[data-e]')?.dataset.e; if (a === 'no') d.close();
    if (a === 'cover') { const [x] = await U.pick('image/*'); if (x) try { cover = await shrink(x); $('.cover', f).innerHTML = `<img src="${cover}" alt=""><em>Change</em>`; } catch { $('.err', f).textContent = 'That picture can’t be read.'; } }
    if (a === 'split') f.querySelectorAll('.t,[data-k=t]').forEach(i => i.value = split(i.value)); if (a === 'number') rows().forEach((r, i) => $('.n', r).value = i + 1);
  };
  if (list) list.onpointerdown = ev => { // rows are dragged into order, and numbered as they lie
    const g = ev.target.closest('.grip'); if (!g) return; ev.preventDefault(); const r = g.parentNode; r.classList.add('moving'); g.setPointerCapture(ev.pointerId);
    g.onpointermove = m => { const o = rows().find(x => x !== r && m.clientY > x.getBoundingClientRect().top && m.clientY < x.getBoundingClientRect().bottom); if (o) { const all = rows(); all.indexOf(o) > all.indexOf(r) ? o.after(r) : o.before(r); } const b = list.getBoundingClientRect(); if (m.clientY < b.top + 24) list.scrollTop -= 10; else if (m.clientY > b.bottom - 24) list.scrollTop += 10; };
    g.onpointerup = g.onpointercancel = () => { g.onpointermove = g.onpointerup = g.onpointercancel = null; r.classList.remove('moving'); rows().forEach((x, i) => $('.n', x).value = i + 1); };
  };
  f.onsubmit = async ev => {
    ev.preventDefault(); const all = {}, shared = {}, files = {}; f.querySelectorAll('[data-k]').forEach(i => { const v = i.value.trim(); if (v !== i.dataset.was && !(i.dataset.mixed !== undefined && !v)) shared[i.dataset.k] = v; });
    for (const t of l) all[t.id] = {...shared}; if (list) for (const r of rows()) { const t = l[r.dataset.i], n = $('.n', r).value.trim(), x = $('.t', r).value.trim(); if (n !== String(t.n || '')) all[t.id].n = n; if (x && x !== t.t) all[t.id].t = x; } if (one) { const x = $('[data-file]', f); if (x.value.trim() !== x.dataset.was) files[one.id] = x.value; if (all[one.id].t === '') { $('.err', f).textContent = 'The song needs a title.'; return; } }
    const songs = Object.fromEntries(Object.entries(all).filter(([k, v]) => cover || files[k] !== undefined || Object.keys(v).length)); if (!Object.keys(songs).length) return d.close();
    const b = $('[data-e=yes]', f); b.disabled = true; b.textContent = 'Saving…'; $('.err', f).textContent = ''; const back = U.release(Object.keys(songs)); let r;
    try { if (back) await new Promise(x => setTimeout(x, 350)); r = await U.post('edit', {songs, files, ...(cover ? {cover: cover.split(',')[1]} : {})}); } catch (x) { $('.err', f).textContent = x.message; b.disabled = false; b.textContent = 'Save'; back?.({}); return; }
    await U.changed(r.moved); back?.(r.moved);
    if (r.problems.length) { $('.err', f).textContent = r.problems.slice(0, 4).join('\n') + (r.problems.length > 4 ? `\n…and ${r.problems.length - 4} more.` : ''); b.disabled = false; b.textContent = 'Try again'; if (!r.done) return; } else { d.close(); U.toast(one ? 'Saved.' : `${U.many(r.done, 'song')} saved.`); }
  };
  d.showModal(); $(one ? '[data-k=t]' : '[data-k=a]', f)?.focus();
}
