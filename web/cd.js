// The CD panel: copying a CD to the library, and burning songs to an empty one.
import {S, $, song, who} from './app.js';
import {clock} from './dial.js';

let U, job = {busy: false}, disc = null, body, folder = '', kind = localStorage.getItem('europa.kind') || 'flac', room = null;

export async function draw(b, tools) {
  U = tools; body = b; b.innerHTML = '<p>Looking for a CD drive…</p>';
  let drives; try { [drives, job] = await Promise.all([U.api('disc/drives'), U.api('disc/job')]); } catch (e) { b.innerHTML = `<div class="note bad">${U.esc(e.message)}</div>`; return; }
  if (S.tab !== 'disc') return; b.innerHTML = '';
  if (!drives.length) { b.append(Object.assign(U.make('<h2>No CD drive</h2><p>Plug in a CD drive (a USB one is fine), then press the button. To burn CDs it has to be able to write them.</p><button class="btn main">Look again</button>'), {className: 'empty'})); b.querySelector('.btn').onclick = () => draw(b, U); return; }
  if (!drives.some(d => d.id === S.drive)) S.drive = drives[0].id; S.disc ||= 'copy';
  const top = U.make(`${drives.length > 1 ? `<select aria-label="CD drive" style="width:100%">${drives.map(d => `<option value="${U.esc(d.id)}"${d.id === S.drive ? ' selected' : ''}>${U.esc(d.name)}</option>`).join('')}</select>` : ''}<div class="seg"><button data-m="copy" class="${S.disc === 'copy' ? 'on' : ''}">Copy a CD</button><button data-m="burn" class="${S.disc === 'burn' ? 'on' : ''}">Burn a CD</button></div>`), out = U.make(''); out.id = 'cd'; b.append(top, out);
  top.onclick = e => { const m = e.target.dataset.m; if (m && m !== S.disc) { S.disc = m; draw(b, U); } }; top.onchange = e => { S.drive = e.target.value; disc = null; draw(b, U); };
  if (job.busy) return progress(); S.disc === 'copy' ? copy() : burn();
}
const q = () => 'drive=' + encodeURIComponent(S.drive);
const trouble = (o, e, again) => { o.innerHTML = `<div class="empty"><p>${U.esc(e.message)}</p><button class="btn main">Try again</button></div>`; o.querySelector('.btn').onclick = again; };

async function copy() {
  const o = $('#cd'); o.innerHTML = '<p>Reading the CD…</p>'; const drive = S.drive;
  try { const t = await U.api('disc/toc?' + q()); if (disc?.id !== t.id) disc = {...t, names: null, pick: 0, artist: '', album: '', year: '', genre: '', rows: t.tracks.filter(x => !x.data).map(x => ({no: x.no, len: x.len, title: '', artist: '', on: true}))}; if (!folder) folder = (await U.api('disc/folder')).folder; } catch (e) { if (o.isConnected) trouble(o, e, copy); return; }
  if (!o.isConnected || S.disc !== 'copy' || S.drive !== drive) return;
  if (!disc.names) { disc.names = []; paint(true); try { disc.names = await U.api(`disc/names?id=${encodeURIComponent(disc.id)}&toc=${encodeURIComponent(disc.toc)}`); use(0); disc.note = disc.names.length ? '' : 'This CD isn’t in MusicBrainz’ list. Type the names yourself, or copy it as it is.'; } catch (e) { disc.note = e.message; } if (!o.isConnected || S.disc !== 'copy') return; }
  paint();
}
function use(i) { const r = disc.names[i]; if (!r) return; Object.assign(disc, {pick: i, artist: r.artist, album: r.title, year: r.year, release: r.id}); disc.rows.forEach((x, k) => { const t = r.tracks[k]; x.title = t?.title || ''; x.artist = t && t.artist !== r.artist ? t.artist : ''; }); }
function paint(looking) {
  const o = $('#cd'), d = disc, e = U.esc;
  o.innerHTML = `${looking ? '<div class="note">Looking up the names…</div>' : d.note ? `<div class="note">${e(d.note)}</div>` : ''}${d.names.length > 1 ? `<select data-pick aria-label="Which release" style="width:100%;margin-bottom:10px">${d.names.map((r, i) => `<option value="${i}"${i === d.pick ? ' selected' : ''}>${e(r.artist)} – ${e(r.title)}${r.year ? ' (' + e(r.year) + ')' : ''}</option>`).join('')}</select>` : ''}
  <div style="display:grid;grid-template-columns:1fr 1fr;gap:8px"><input type="text" data-f="album" placeholder="Album" aria-label="Album" value="${e(d.album)}"><input type="text" data-f="artist" placeholder="Artist" aria-label="Artist" value="${e(d.artist)}"><input type="text" data-f="genre" placeholder="Genre" aria-label="Genre" value="${e(d.genre)}"><input type="text" data-f="year" placeholder="Year" aria-label="Year" inputmode="numeric" maxlength="4" value="${e(d.year)}"></div>
  <div class="names">${d.rows.map((r, i) => `<input type="checkbox" data-r="${i}" ${r.on ? 'checked' : ''} aria-label="Copy song ${r.no}"><span>${r.no}</span><input type="text" data-t="${i}" value="${e(r.title)}" placeholder="Track ${String(r.no).padStart(2, '0')}" aria-label="Name of song ${r.no}"><span>${clock(r.len)}</span>`).join('')}</div>
  <div class="set" style="margin-top:10px"><span>Kind of file</span><select data-kind>${[['flac', 'FLAC: exact copy, half the size'], ['wav', 'WAV: exact copy, plain'], ['mp3', 'MP3: smallest, for old players']].map(([k, n]) => `<option value="${k}"${kind === k ? ' selected' : ''}>${n}</option>`).join('')}</select></div>
  <div class="line-item"><div class="grow">Kept in<small>${e(folder)}</small></div><button class="btn" data-a="where">Change</button></div><div class="row gap"><button class="btn main" data-a="go">Copy to my library</button><button class="btn" data-a="eject">Eject</button></div>`;
  o.oninput = ev => { const t = ev.target; if (t.dataset.f) d[t.dataset.f] = t.value; else if (t.dataset.t) d.rows[t.dataset.t].title = t.value; };
  o.onchange = ev => { const t = ev.target; if (t.dataset.pick !== undefined) { use(+t.value); paint(); } else if (t.dataset.r) d.rows[t.dataset.r].on = t.checked; else if (t.dataset.kind !== undefined) { kind = t.value; localStorage.setItem('europa.kind', kind); } };
  o.onclick = U.guard(async ev => {
    const a = ev.target.dataset.a; if (a === 'eject') { await U.post('disc/eject?' + q()); disc = null; }
    if (a === 'where') { let r = await U.post('disc/folder?now=' + encodeURIComponent(folder)); if (r.type) r = {folder: await U.ask('Where should the music go?', '', {value: folder})}; if (r.folder) { folder = r.folder; paint(); } }
    if (a === 'go') { await U.post('disc/rip', {drive: S.drive, artist: d.artist, album: d.album, genre: d.genre, year: d.year, release: d.release || '', folder, kind, tracks: d.rows.filter(r => r.on).map(r => ({no: r.no, title: r.title, artist: r.artist}))}); }
  });
}

async function burn() {
  const o = $('#cd'); o.innerHTML = '<p>Looking at the CD…</p>'; try { room = await U.api('disc/blank?' + q()); } catch (e) { room = {problem: e.message}; } if (!o.isConnected || S.disc !== 'burn') return; paintBurn();
}
function paintBurn() {
  const o = $('#cd'), lists = [['', `The queue (${S.queue.length})`], ...S.lists.map(p => [p.id, `${p.name} (${p.tracks.length})`])]; if (!lists.some(([k]) => k === (S.burn || ''))) S.burn = '';
  const ids = (S.burn ? S.lists.find(p => p.id === S.burn).tracks : S.queue).filter(song), sum = ids.reduce((n, x) => n + Math.max(4, song(x).len || 0) + 2, 0), full = room.seconds || 80 * 60, over = sum > full, bad = room.problem, can = ids.length && ids.length <= 99 && !over && (!bad || room.rewritable);
  o.innerHTML = `<div class="set"><span>What goes on it</span><select data-l>${lists.map(([k, n]) => `<option value="${U.esc(k)}"${k === (S.burn || '') ? ' selected' : ''}>${U.esc(n)}</option>`).join('')}</select></div>
  <div class="bar ${over ? 'over' : ''}"><i style="width:${Math.min(100, sum / full * 100)}%"></i></div><p>${clock(sum)} of ${clock(full)}${over ? `. That’s ${clock(sum - full)} too long: take some songs out.` : ids.length > 99 ? '. A CD holds 99 songs at most.' : ''}</p>
  ${bad ? `<div class="note ${room.rewritable ? '' : 'bad'}">${U.esc(bad)}${room.rewritable ? ' It can be written again: Europa will empty it first.' : ''}</div>` : '<div class="note">An empty CD is ready.</div>'}
  <div class="row gap"><button class="btn main" data-a="burn" ${can ? '' : 'disabled'}>Burn the CD</button><button class="btn" data-a="look">Look again</button><button class="btn" data-a="eject">Eject</button></div>
  <div style="margin-top:14px">${ids.slice(0, 99).map((x, i) => `<div class="line-item"><span style="color:var(--faint);width:22px">${i + 1}</span><div class="grow">${U.esc(song(x).t)}<small>${U.esc(who(song(x)))}</small></div><time>${song(x).len ? clock(song(x).len) : ''}</time></div>`).join('') || '<p>Nothing to burn yet. Put songs in the queue, or make a playlist.</p>'}</div>`;
  o.oninput = null; o.onchange = e => { if (e.target.dataset.l !== undefined) { S.burn = e.target.value; paintBurn(); } };
  o.onclick = U.guard(async e => { const a = e.target.dataset.a; if (a === 'look') burn(); if (a === 'eject') await U.post('disc/eject?' + q()); if (a === 'burn') { const wipe = !!bad; if (await U.ask(wipe ? 'Empty this CD and burn it?' : 'Burn this CD?', wipe ? 'Everything on it now is lost.' : `${U.many(ids.length, 'song')}. It plays in any CD player. A CD-R can only be written once.`, {yes: 'Burn'})) await U.post('disc/burn', {drive: S.drive, tracks: ids, erase: wipe}); } });
}

function progress() {
  const o = $('#cd'); if (!o) return; o.oninput = o.onchange = null; const j = job, whole = j.of ? (Math.max(0, j.track - 1) + Math.max(0, j.part)) / j.of : 0, vague = j.part < 0;
  if (!j.busy) { o.innerHTML = `<div class="empty"><h2>${j.error ? 'It stopped' : 'Done'}</h2><p>${U.esc(j.error || j.done)}</p><div class="row"><button class="btn main" data-a="ok">OK</button><button class="btn" data-a="eject">Eject</button></div></div>`; o.onclick = U.guard(async e => { const a = e.target.dataset.a; if (a === 'eject') { await U.post('disc/eject?' + q()); disc = null; } if (a) S.disc === 'copy' ? copy() : burn(); }); return; }
  if (!o.querySelector('[data-stage]')) { o.innerHTML = '<h2 data-stage></h2><div class="bar"><i></i></div><p data-count></p><div class="row gap"><button class="btn" data-a="stop">Cancel</button></div>'; o.onclick = U.guard(async e => { if (e.target.dataset.a === 'stop' && await U.ask('Stop?', job.kind === 'burn' ? 'A CD that’s partly burned can’t be used any more. It stops after the song it’s on.' : 'Songs that are done are kept.', {yes: 'Stop'})) { await U.post('disc/cancel'); o.querySelector('[data-a=stop]').disabled = true; } }); }
  o.querySelector('[data-stage]').textContent = j.stage; o.querySelector('.bar').classList.toggle('wait', vague); o.querySelector('.bar i').style.width = whole * 100 + '%'; o.querySelector('[data-count]').textContent = [j.track && `Song ${j.track} of ${j.of}`, j.damage && 'Some scratched parts couldn’t be read'].filter(Boolean).join(' · ');
}
/** Hears how a copy or burn is getting on. */
export function setJob(d) { const was = job.busy; job = d; if (S.tab === 'disc' && $('#cd')) progress(); else if (was && !d.busy) U?.toast(d.error || d.done); }
export {setJob as job};
