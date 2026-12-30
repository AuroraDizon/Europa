// The music that's on the phone itself: its songs, its own playlists, what was played and how far audiobooks are.
// It needs no computer. The songs' IDs start with m_, so that they can stand in one queue with the computer's.
import {native} from './player.js';

export const mine = id => /^m_/.test(id || '');
const read = (name, or) => { try { return JSON.parse(native.stored(name)) || or; } catch { return or; } };
const write = (name, v) => native.save(name, JSON.stringify(v));

export const allowed = () => native.phoneAllowed();
/** All songs, with what was said about audiobooks here. */
export async function songs(call) { const l = JSON.parse(await call(id => native.phoneSongs(id))), books = read('phonebooks', {}); for (const t of l) if (t.id in books) t.b = books[t.id]; return l; }
export function book(ids, on) { const b = read('phonebooks', {}); for (const x of ids) b[x] = on; write('phonebooks', b); }
export const heard = () => JSON.parse(native.phoneHeard());
export const progress = () => JSON.parse(native.phoneProgress());
export const restart = ids => native.phoneRestart(JSON.stringify(ids));

// playlists that live on the phone; they may hold the computer's songs too
export const lists = () => read('phonelists', []).map(p => ({...p, here: true}));
const put = l => write('phonelists', l.map(({id, name, tracks}) => ({id, name, tracks})));
export function save(p) {
  const l = lists(), n = {id: p.id || 'm' + Date.now().toString(36) + Math.random().toString(36).slice(2, 7), name: String(p.name).trim().slice(0, 200) || 'Playlist', tracks: [...p.tracks], here: true}, k = l.findIndex(x => x.id === n.id);
  if (k < 0) l.push(n); else l[k] = n; put(l); return n;
}
export const drop = id => put(lists().filter(p => p.id !== id));
export const order = ids => put(lists().sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id)));
