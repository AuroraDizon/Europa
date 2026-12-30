// Friends: their profiles, and listening or watching together. In a room one person is the host: what the
// host's Europa plays, the others' follow. Anyone in it can press play, pause, next, or move the time.
import {S, $, own as mine} from './app.js';
const guestHere = () => d.copy || S.web && !mine(); // a phone or browser that shows a computer's friends can only look. Rooms are for windows: S.web

let U, d = {friends: [], me: {}, shared: []}, view = '', page = null, body = null, room = null, card = null, asked = new Map(), sentAt = 0, timer = 0, lastState = '';
export const meet = t => { U ||= t; };
const e = s => U.esc(s), find = id => d.friends.find(f => f.id === id), nameOf = id => find(id)?.name || 'A friend', say = (to, kind, data = {}) => to.length ? U.post('friends/say', {to, kind, data}) : Promise.resolve();
export async function load() { d = await U.api('friends'); }
export async function changed(x) { await load().catch(() => { }); if (x?.new) U.toast(`${x.new} is your friend now.`); if (room) { for (const id of [...room.members]) if (!find(id)?.online) { room.members.delete(id); U.toast(`${nameOf(id)} is gone.`); } if (room.host && !find(room.host)?.online) leave(true); bar(); } if (S.tab === 'friends' && !busyTyping()) paint(true); else look(); }
const busyTyping = () => !!document.activeElement?.closest('#body input,#body textarea') || view === 'edit';
export const sharing = (kind, id) => d.shared.includes(kind + ':' + id);
export async function share(kind, id, name) { const on = !sharing(kind, id); await U.post(`friends/share?kind=${kind}&list=${id}&on=${on ? 1 : 0}`); await load(); U.toast(on ? `Friends can see “${name}” on your profile.` : `“${name}” isn’t shared any more.`); }

/** Shares a playlist with everyone, or with one friend. */
export async function give(kind, p, el) {
  await load(); const at = el?.isConnected ? {type: 'click', currentTarget: el} : {type: 'contextmenu', clientX: innerWidth / 2, clientY: innerHeight / 3}, key = f => `${kind}:${p.id}${f ? ':' + f.id : ''}`, on = f => d.shared.includes(key(f));
  const flip = async f => { const o = !on(f); await U.post(`friends/share?kind=${kind}&list=${p.id}&on=${o ? 1 : 0}${f ? '&id=' + f.id : ''}`); await load(); U.toast(o ? f ? `${f.name} gets “${p.name}”.` : `Friends can see “${p.name}” on your profile.` : f ? `${f.name} doesn’t see “${p.name}” any more.` : `“${p.name}” isn’t on your profile any more.`); };
  if (!d.friends.length) { if (await U.ask('Share with friends', 'You have no friends here yet. Invite one first.', {yes: 'Go to Friends'})) U.open('friends'); return; }
  setTimeout(() => U.menu(at, [...d.friends.map(f => [(on(f) ? '✓ ' : '') + (on(f) ? f.name : 'Send to ' + f.name), () => flip(f)]), null, [(on() ? '✓ ' : '') + 'All friends, on my profile', () => flip()]]));
}
/** Asks for a name once, so that friends know who it is. */
export async function welcome(again) {
  await load(); if (d.me.name || S.asked && !again) return !!d.me.name; const n = await U.ask(again ? 'What’s your name?' : 'Welcome to Europa', again ? 'Friends see this name.' : 'What should friends call you? You can change it at any time under Friends.', {value: d.account, yes: 'OK'}); S.asked = true; U.remember(); if (!n) return false; await U.post('friends/profile', {...d.me, name: n}); await load(); if (S.tab === 'friends') paint(true); return true;
}
const seen = () => { try { return JSON.parse(localStorage.getItem('europa.lists.seen') || '[]'); } catch { return []; } };
function gifts(f, p) { // playlists a friend sent to us in particular
  const old = seen(), l = (p.lists || []).filter(x => x.to && !old.includes(f.id + x.id)); if (!l.length) return; localStorage.setItem('europa.lists.seen', JSON.stringify([...old, ...l.map(x => f.id + x.id)].slice(-1000)));
  const x = l[0]; if (S.web || card) U.toast(`${f.name} shared “${x.name}” with you. It’s on their profile.`); else question(`${f.name} shared the playlist “${x.name}” with you.`, 'Save it', U.guard(() => take(f.id, x.id)));
}
async function take(id, list) { const r = await U.post(`friends/take?id=${id}&list=${encodeURIComponent(list)}`); await U.loadLists(); U.toast(r.missing ? `“${r.name}” is saved with the ${U.many(r.have, 'song')} you have. ${r.missing} aren’t in your library.` : `“${r.name}” is saved in your ${r.kind === 'video' ? 'video playlists' : 'playlists'}.`); }

export async function draw(b, arg) { body = b; if (!b.children.length) b.innerHTML = '<p>One moment…</p>'; try { await load(); } catch (x) { b.innerHTML = `<div class="note bad">${e(x.message)}</div>`; return; } if (S.tab === 'friends') paint(); }
const pic = (id, what, v) => v ? `api/friends/pic?id=${id}&what=${what}&v=${v}` : what === 'avatar' ? 'icon.png' : '', face = (id, v, on) => `<span class="face ${on ? 'on' : ''}"><img src="${pic(id, 'avatar', v)}" alt=""></span>`;
const doing = n => n ? `${n.kind === 'video' ? 'Watching' : 'Listening to'} ${n.t}${n.by ? ' · ' + n.by : ''}` : '';

function paint(again) {
  const b = body, y = b.scrollTop, me = d.me; b.oninput = b.onchange = null;
  if (view === 'edit') return edit(); if (view) return show(again);
  b.innerHTML = `<div class="me" style="--a:${e(me.ice || S.look.ice)};--b:${e(me.deep || S.look.deep)}">${me.banner ? `<img class="ban" src="${pic('me', 'banner', me.banner)}" alt="">` : '<div class="ban"></div>'}<div class="id">${face('me', me.avatar)}<div class="grow"><b>${e(me.name || d.account || 'Your name')}</b></div>${guestHere() ? '' : '<button class="btn" data-a="edit">Edit profile</button>'}</div></div>
  ${guestHere() ? '' : `<div class="row gap"><button class="btn main" data-a="invite">${U.icon('plus', 17)}Invite a friend</button><button class="btn" data-a="link">I got a link</button></div>`}
  ${d.away ? '<div class="note" style="margin-top:12px">Your home Europa can’t be reached now. This is how your friends list was; you can talk to friends and change things when it’s back.</div>' : ''}
  <h2>Friends</h2><div id="f-list">${d.friends.map(f => `<div class="v-row" tabindex="0" role="button" data-f="${f.id}">${face(f.id, f.rev && known.get(f.id)?.avatar, f.online)}<span class="txt"><b>${e(f.name)}</b><small>${e(f.online ? doing(f.now) || 'Here' : f.seen > 0 ? 'Last here ' + U.ago(f.seen) : 'Not here yet')}</small></span>${!S.web && f.online ? `<button class="icon" data-t="${f.id}" aria-label="Together with ${e(f.name)}" title="Listen or watch together">${U.icon('together')}</button>` : ''}<button class="icon more" data-m="${f.id}" aria-label="More about ${e(f.name)}">${U.icon('more')}</button></div>`).join('') || `<p>Nobody yet. ${guestHere() ? 'Add friends in Europa on your computer.' : 'Press “Invite a friend” and send them the link. They need Europa too.'}</p>`}</div>`;
  b.onclick = U.guard(async ev => {
    const a = ev.target.closest('[data-a]')?.dataset.a, t = ev.target.closest('[data-t]')?.dataset.t, m = ev.target.closest('[data-m]'), f = ev.target.closest('[data-f]')?.dataset.f;
    if (a === 'edit') { view = 'edit'; paint(); } else if (a === 'invite') await invite(); else if (a === 'link') { const l = await U.ask('Add a friend', 'Paste the link your friend sent you. It starts with “europa-friend:”.', {value: '', yes: 'Add', long: true}); if (l) { await welcome(true); U.toast('Looking for your friend…'); const r = await U.post('friends/add', {link: l}); await load(); paint(); U.toast(`${r.name} is your friend now.`); } }
    else if (t) invitePeople([t]); else if (m) U.menu({type: 'click', currentTarget: m}, friendMenu(find(m.dataset.m))); else if (f) { view = f; page = null; b.scrollTop = 0; paint(); }
  });
  b.querySelectorAll('.v-row').forEach(r => r.onkeydown = ev => { if (ev.key === 'Enter' && ev.target === r) r.click(); }); b.scrollTop = again ? y : 0; look();
}
export function back() { if (!view) return false; view = ''; paint(); return true; }
const known = new Map(); // what's known of each friend's page
async function look() { for (const f of d.friends) if (f.rev && known.get(f.id)?.rev !== f.rev) try { const p = await U.api('friends/page?id=' + f.id); known.set(f.id, {rev: f.rev, avatar: p.avatar, page: p}); gifts(f, p); if (S.tab === 'friends' && !view) { const i = document.querySelector(`[data-f="${f.id}"] .face img`); if (i && p.avatar) i.src = pic(f.id, 'avatar', p.avatar); } } catch { known.set(f.id, {...known.get(f.id), rev: f.rev}); } }
const friendMenu = f => [['Profile', () => { view = f.id; page = null; paint(); }], ...(!S.web && f.online ? [['Listen or watch together', () => invitePeople([f.id])], ...(f.now ? [['Ask to join in', () => askIn(f)]] : [])] : []), ...(guestHere() ? [] : [null, ['Remove…', async () => { if (await U.ask(`Remove ${f.name}?`, 'You both disappear from each other’s list.', {yes: 'Remove'})) { await U.post('friends/remove?id=' + f.id); view = ''; await load(); paint(); } }]])];

async function invite() {
  if (!d.sharing) { if (!await U.ask('Turn on sharing?', `Your friend’s Europa needs a way to reach yours. ${S.web ? 'It’s on while the app is open. Nobody' : 'This is the same switch as under Phone; nobody'} gets in without a link or a code from you.`, {yes: 'Turn on'})) return; await U.post('friends/sharing'); await load(); }
  if (!await welcome(true)) return;
  const {link} = await U.post('friends/invite'); await navigator.clipboard.writeText(link).catch(() => { }); paint();
  await U.ask('Send this link to your friend', 'It’s copied already. It works once, for a week, and only for one friend. Don’t put it anywhere public. On the same network that’s all.\n\nIs your friend somewhere else? Then you both need Tailscale, and you have to let them in once: open login.tailscale.com/admin/machines, press ••• next to this computer, choose Share, and send your friend that link first.', {value: link, yes: 'Done', plain: true, long: true});
}

function show(again) {
  const f = find(view), b = body; if (!f) { view = ''; return paint(); } const y = b.scrollTop, p = page || known.get(f.id)?.page, id = f.id;
  const list = (h, l, what) => l?.length ? `<h2>${h}</h2>${l.map((x, i) => `<div class="line-item${what === 'video' ? ' film-item' : ''}"${what === 'video' ? ` data-v="${i}" role="button" tabindex="0"` : ''}>${what === 'video' ? `<span class="shot"><img src="api/thumb?id=${e(x.id)}" loading="lazy" alt=""></span>` : ''}<div class="grow">${e(x.t)}<small>${e([x.by, x.at ? U.ago(x.at) : ''].filter(Boolean).join(' · '))}</small></div></div>`).join('')}` : '';
  b.innerHTML = `<div class="row" style="margin-bottom:10px"><button class="btn" data-a="back">${U.icon('back', 17)}Friends</button></div><div class="me big" style="--a:${e(p?.ice || '#a6dcff')};--b:${e(p?.deep || '#3d2280')}">${p?.banner ? `<img class="ban" src="${pic(id, 'banner', p.banner)}" alt="">` : '<div class="ban"></div>'}<div class="id">${face(id, p?.avatar, f.online)}<div class="grow"><b>${e(f.name)}</b><small>${e(f.online ? doing(f.now) || 'Here' : f.seen > 0 ? 'Last here ' + U.ago(f.seen) : '')}</small></div></div>${p?.about ? `<p class="about">${e(p.about)}</p>` : ''}</div>
  ${!S.web && f.online ? `<div class="row gap"><button class="btn main" data-a="together">${U.icon('together', 18)}Together</button>${f.now ? '<button class="btn" data-a="join">Ask to join in</button>' : ''}</div>` : ''}
  ${p ? '' : `<p style="margin-top:14px">${page === false ? e(f.note || 'This profile can’t be reached right now.') : 'One moment…'}</p>`}
  ${p?.lists?.length ? `<h2>Shared playlists</h2>${p.lists.map(l => `<div class="line-item"><div class="grow">${e(l.name)}<small>${U.many(l.items.length, l.kind === 'video' ? 'video' : 'song')}</small></div><button class="btn" data-see="${e(l.id)}">Look</button>${guestHere() || S.web && !S.home && l.kind !== 'video' ? '' : `<button class="btn" data-take="${e(l.id)}">Save</button>`}</div>`).join('')}` : ''}
  ${list('Last listened to', p?.songs)}${list('Last watched', p?.videos, 'video')}${p && !p.songs.length && !p.videos.length && !p.lists.length ? '<p style="margin-top:16px">Nothing here yet.</p>' : ''}`;
  b.onclick = U.guard(async ev => {
    const a = ev.target.closest('[data-a]')?.dataset.a, v = ev.target.closest('[data-v]')?.dataset.v, t = ev.target.closest('[data-take]')?.dataset.take, s = ev.target.closest('[data-see]')?.dataset.see;
    if (a === 'back') { view = ''; paint(); } if (a === 'together') invitePeople([id]); if (a === 'join') askIn(f); if (v !== undefined) (await U.videos()).watch({...p.videos[v], by: p.videos[v].by || ''});
    if (s) { const l = p.lists.find(x => x.id === s); await U.ask(l.name, l.items.map(x => x.t + (x.by ? ' · ' + x.by : '')).join('\n') || 'Empty.', {plain: true}); }
    if (t) await take(id, t);
  }); b.scrollTop = again ? y : 0;
  if (!again || known.get(id)?.rev !== f.rev) U.api('friends/page?id=' + id).then(x => { page = x; known.set(id, {rev: f.rev, avatar: x.avatar, page: x}); if (view === id && S.tab === 'friends') show(true); }).catch(() => { if (!p && page === null) { page = false; if (view === id && S.tab === 'friends') show(true); } });
}

function edit() {
  const m = {...d.me, ice: d.me.ice || S.look.ice, deep: d.me.deep || S.look.deep}, b = body;
  b.innerHTML = `<div class="row" style="margin-bottom:10px"><button class="btn" data-a="back">${U.icon('back', 17)}Friends</button></div><div class="me big" style="--a:${e(m.ice)};--b:${e(m.deep)}">${m.banner ? `<img class="ban" src="${pic('me', 'banner', m.banner)}" alt="">` : '<div class="ban"></div>'}<div class="id">${face('me', m.avatar)}<div class="grow"><b>${e(m.name || d.account || 'Your name')}</b></div></div></div>
  <div class="row gap"><button class="btn" data-p="avatar">Choose a picture</button>${m.avatar ? '<button class="btn" data-x="avatar">Remove it</button>' : ''}<button class="btn" data-p="banner">Choose a banner</button>${m.banner ? '<button class="btn" data-x="banner">Remove it</button>' : ''}</div>
  <div style="display:grid;gap:10px;margin-top:16px"><input type="text" data-k="name" maxlength="40" placeholder="${e(d.account || 'Your name')}" aria-label="Your name" value="${e(m.name)}"><textarea data-k="about" maxlength="500" rows="4" placeholder="Something about you" aria-label="About you">${e(m.about)}</textarea></div>
  <div class="set"><span>Colors of your profile</span><span class="row"><input type="color" data-k="ice" value="${e(m.ice)}" aria-label="Light color"><input type="color" data-k="deep" value="${e(m.deep)}" aria-label="Dark color"></span></div>
  <label class="set"><span>Friends see what I listen to</span><input type="checkbox" data-h="hideMusic" ${m.hideMusic ? '' : 'checked'}></label><label class="set"><span>Friends see what I watch</span><input type="checkbox" data-h="hideVideos" ${m.hideVideos ? '' : 'checked'}></label>
  <div class="row gap"><button class="btn main" data-a="save">Save</button></div><h2>Another address</h2><p>Only if you have one, such as a name of your own that leads to this computer. Otherwise leave it empty.</p><input type="text" data-k="address" placeholder="http://music.example.com:47960" aria-label="Another address" value="${e(m.address)}" spellcheck="false">`;
  const read = () => { b.querySelectorAll('[data-k]').forEach(i => m[i.dataset.k] = i.value); b.querySelectorAll('[data-h]').forEach(i => m[i.dataset.h] = !i.checked); }, store = async () => { read(); await U.post('friends/profile', m); await load(); };
  b.oninput = ev => { const k = ev.target.dataset.k; if (k === 'ice' || k === 'deep') $('.me', b).style.setProperty(k === 'ice' ? '--a' : '--b', ev.target.value); if (k === 'name') $('.id b', b).textContent = ev.target.value || 'Your name'; };
  b.onclick = U.guard(async ev => {
    const t = ev.target.closest('button'); if (!t) return; if (t.dataset.a === 'back') { view = ''; paint(); } if (t.dataset.a === 'save') { await store(); view = ''; paint(); U.toast('Your profile is saved.'); }
    if (t.dataset.p) { const [f] = await U.pick('image/*'); if (f) { await store(); await U.api('friends/pic?what=' + t.dataset.p, f); await load(); edit(); } } if (t.dataset.x) { await store(); await U.api('friends/pic?what=' + t.dataset.x, new Blob([])); await load(); edit(); }
  });
}

// ---- together

/** The strip above the moon: who's here, or a question. */
function bar() {
  let o = $('#together'); if (!o) { o = document.createElement('div'); o.id = 'together'; $('#stage').append(o); }
  if (card) { o.hidden = false; o.innerHTML = `<span>${e(card.text)}</span><button class="btn main" data-g="yes">${e(card.yes)}</button><button class="btn" data-g="no">No</button>`; }
  else if (room) { const who = room.host ? [nameOf(room.host), ...(room.others || [])] : [...room.members].map(nameOf); o.hidden = false; o.innerHTML = `${U.icon('together', 18)}<span>${who.length ? 'Together with ' + e(who.join(', ')) : 'Waiting for ' + e(room.invited.map(nameOf).join(', ')) + '…'}</span>${room.host ? '' : '<button class="btn" data-g="more">Invite</button>'}<button class="btn" data-g="leave">${room.host ? 'Leave' : 'End'}</button>`; }
  else { o.hidden = true; o.innerHTML = ''; }
  o.onclick = ev => { const g = ev.target.closest('[data-g]')?.dataset.g; if (g === 'yes' || g === 'no') { const c = card; card = null; bar(); g === 'yes' ? c.fn() : c.no?.(); } if (g === 'leave') leave(); if (g === 'more') { const l = d.friends.filter(f => f.online && !room.members.has(f.id)); l.length ? U.menu({type: 'click', currentTarget: ev.target}, l.map(f => [f.name, () => invitePeople([f.id])])) : U.toast('Nobody else is here now.'); } };
}
function question(text, yes, fn, no) { card = {text, yes, fn, no}; bar(); const c = card; setTimeout(() => { if (card === c) { card = null; bar(); } }, 90000); }

function invitePeople(ids, auto) {
  if (room?.host) return U.toast('Leave the room you’re in first.');
  if (!d.sharing) U.toast('Friends can only hear your music while sharing is on, under Phone. Videos work without it.');
  room ||= {members: new Set(), invited: []}; room.invited = [...new Set([...room.invited, ...ids])]; say(ids, 'invite', {auto: !!auto, what: U.current()?.t || ''}); clearInterval(timer); timer = setInterval(() => state(true), 8000); bar(); if (!auto) U.toast(`${ids.map(nameOf).join(', ')} is asked to join. Play something!`);
}
function askIn(f) { asked.set(f.id, Date.now()); say([f.id], 'ask'); U.toast(`${f.name} is asked.`); }

const cut = (s, n = 300) => typeof s === 'string' ? s.slice(0, n) : '';
/** Something a friend's Europa said. */
export async function hear({from, kind, data = {}}) {
  if (!find(from)) await load().catch(() => { }); if (!find(from)) return; const name = nameOf(from);
  if (kind === 'invite') { const go = () => join(from); if (data?.auto && Date.now() - (asked.get(from) || 0) < 120000) { asked.delete(from); return go(); } if (room?.host === from) return; question(`${name} wants to listen or watch with you${data?.what ? ': ' + cut(data.what, 80) : ''}.`, 'Join', go, () => say([from], 'no')); }
  else if (kind === 'ask') question(`${name} would like to join in with what you’re playing.`, 'Let them in', () => invitePeople([from], true), () => say([from], 'no'));
  else if (kind === 'no') { U.toast(`${name} can’t right now.`); if (room && !room.host) { room.invited = room.invited.filter(x => x !== from); if (!room.members.size && !room.invited.length) end(); bar(); } }
  else if (kind === 'join' && room && !room.host && room.invited.includes(from)) { room.members.add(from); U.toast(`${name} is here.`); bar(); state(true); }
  else if (kind === 'leave' && room && !room.host) { room.members.delete(from); room.invited = room.invited.filter(x => x !== from); U.toast(`${name} left.`); if (!room.members.size && !room.invited.length) end(); bar(); state(true); }
  else if (kind === 'do' && room && !room.host && room.members.has(from)) { const w = data?.what; if (['play', 'pause', 'next', 'prev', 'seek'].includes(w)) U.drive(w, +data.v || 0, data.at === undefined ? undefined : +data.at); }
  else if (kind === 'state' && room?.host === from) follow(data);
  else if (kind === 'end' && room?.host === from) { U.toast(`${name} ended it.`); leave(true); }
}

function join(host) { if (room) leave(); room = {host, own: U.stash(), others: [], members: new Set(), invited: []}; say([host], 'join'); bar(); U.toast(`You’re with ${nameOf(host)}. Their music plays here too.`); }
export function leave(silent) {
  if (!room) return; const r = room; if (r.host) { if (!silent) say([r.host], 'leave'); room = null; U.unstash(r.own); } else { say([...new Set([...r.members, ...r.invited])], 'end'); end(); } bar();
}
function end() { room = null; clearInterval(timer); lastState = ''; U.post('friends/open', {to: [], songs: []}).catch(() => { }); }

/** The host tells the others what's on. */
export async function state(always) {
  if (!room || room.host || !room.members.size) return; const c = U.current(), to = [...room.members]; const s = c ? {...c, others: to.map(nameOf)} : {kind: ''}, k = JSON.stringify({...s, pos: Math.round(((s.pos || 0) - (s.playing ? performance.now() / 1000 : 0)) / 2)});
  if (!always && k === lastState) return; lastState = k; if (c?.kind === 'music') await U.post('friends/open', {to, songs: c.next ? [c.id, c.next] : [c.id]}).catch(() => { }); say(to, 'state', s).catch(() => { });
}
/** The others follow. */
function follow(s) {
  if (!s || !room) return; const me = d.me.name, others = (Array.isArray(s.others) ? s.others : []).map(x => cut(x, 40)).filter(x => x !== me).slice(0, 20); if (others.join() !== room.others.join()) { room.others = others; bar(); }
  const pos = Math.max(0, +s.pos || 0) + (s.playing ? .15 : 0);
  if (s.kind === 'music' && /^[a-f0-9]{16}$/.test(s.id)) U.followSong({id: `f_${room.host}_${s.id}`, t: cut(s.t), a: cut(s.by), al: cut(s.al), len: +s.len || 0, c: !!s.c, f: cut(s.f, 8), far: true}, !!s.playing, pos);
  else if (s.kind === 'video' && /^[\w-]{11}$/.test(s.id)) U.followVideo({id: s.id, t: cut(s.t), by: cut(s.by), len: +s.len || 0}, !!s.playing, pos); else U.followNothing();
}
/** In someone's room, the buttons are passed on to them. Says whether it did. */
export function steer(what, v, at) { if (!room?.host) return false; if (['play', 'pause', 'next', 'prev', 'seek'].includes(what)) say([room.host], 'do', {what, v, at}); return true; }
export const own = () => room?.own, guest = () => !!room?.host, inRoom = () => !!room;
addEventListener('pagehide', () => { if (room) { const to = room.host ? [room.host] : [...room.members]; navigator.sendBeacon('api/friends/say', JSON.stringify({to, kind: room.host ? 'leave' : 'end', data: {}})); } });
