// Playing songs. The page keeps the list; what plays it is either this browser, or the Android app, which
// carries on by itself when the screen is off. Both understand the same few words.

export const native = window.EuropaAndroid || null;
export const BANDS = [60, 170, 310, 600, 1000, 3000, 6000, 12000, 14000, 16000];

const live = id => /^r_/.test(id || '');

export class WebEngine {
  constructor(tell) {
    this.tell = tell; this.list = []; this.i = -1; this.mode = 'off'; this.vol = .8; this.gains = Array(10).fill(0); this.eqOn = false; this.pre = 0; this.bal = 0; this.more = 1; this.bad = 0;
    this.one = this.make(); this.two = this.make();
  }
  make() {
    const a = new Audio(); a.preload = 'auto';
    a.addEventListener('ended', () => a === this.one && this.over());
    a.addEventListener('playing', () => { if (a === this.one) this.bad = 0; });
    a.addEventListener('timeupdate', () => { if (a === this.one) { this.tell('time'); this.ready(); } });
    for (const e of ['play', 'pause', 'durationchange', 'seeked', 'playing']) a.addEventListener(e, () => a === this.one && this.tell('state'));
    a.addEventListener('error', () => { if (a === this.one && a.getAttribute('src')) this.broken(); });
    return a;
  }
  sound() { // the way through the equalizer; made when it's first needed
    if (this.ctx) { if (this.ctx.state === 'suspended') this.ctx.resume(); return; }
    const c = this.ctx = new AudioContext({latencyHint: 'playback'});
    this.gain = c.createGain(); this.preGain = c.createGain(); this.pan = c.createStereoPanner(); this.look = c.createAnalyser(); this.look.fftSize = 2048; this.look.smoothingTimeConstant = .8;
    this.filters = BANDS.map((f, i) => { const b = c.createBiquadFilter(); b.type = i === 0 ? 'lowshelf' : i === 9 ? 'highshelf' : 'peaking'; b.frequency.value = f; b.Q.value = 1.1; return b; });
    for (const a of [this.one, this.two]) c.createMediaElementSource(a).connect(this.preGain);
    [this.preGain, ...this.filters, this.pan, this.look, this.gain, c.destination].reduce((x, y) => (x.connect(y), y));
    // louder than the file: a limiter holds the highest peaks back, so that they don't crackle
    this.up = c.createGain(); this.limit = c.createDynamicsCompressor(); for (const [k, v] of Object.entries({threshold: -2, knee: 0, ratio: 20, attack: .002, release: .15})) this.limit[k].value = v; this.up.connect(this.limit);
    this.tune();
  }
  tune() {
    if (!this.ctx) return;
    const t = this.ctx.currentTime, on = this.eqOn, top = on ? Math.max(0, ...this.gains) : 0; // made softer by as much as it lifts, so that it can't distort
    if (this.more > 1 !== !!this.upOn) { // only in the way when it's used
      this.upOn = this.more > 1; if (this.upOn) { this.look.disconnect(); this.look.connect(this.up); this.limit.connect(this.gain); } else { this.limit.disconnect(); this.look.disconnect(); this.look.connect(this.gain); }
    }
    this.up.gain.setTargetAtTime(this.more, t, .03);
    this.filters.forEach((f, i) => f.gain.setTargetAtTime(on ? this.gains[i] : 0, t, .02));
    this.preGain.gain.setTargetAtTime(on ? 10 ** ((this.pre - top * .6) / 20) : 1, t, .02); this.gain.gain.setTargetAtTime(this.vol ** 2, t, .015); this.pan.pan.setTargetAtTime(this.bal, t, .02);
  }
  url(id) { const f = /^f_(\w+)_(\w+)$/.exec(id); return f ? `api/friends/audio?f=${f[1]}&id=${f[2]}` : 'api/audio?id=' + id; } // a friend's song, while listening together
  set(list, i, play, from = 0) { this.list = list; this.i = i; this.start(play, from); }
  letGo() { for (const a of [this.one, this.two]) { a.pause(); a.removeAttribute('src'); a.load(); } this.next_ = null; }
  relist(list, i) { this.list = list; this.i = i; this.two.removeAttribute('src'); this.next_ = null; }
  start(play, from = 0) {
    const id = this.list[this.i]; if (!id) { this.stop(); return; } if (live(id) && !play) { this.one.pause(); this.one.removeAttribute('src'); this.tell('song'); this.tell('state'); return; } from ||= this.resume?.(id) || 0;
    if (this.next_ === id && this.two.getAttribute('src')) [this.one, this.two] = [this.two, this.one]; else this.one.src = this.url(id);
    this.two.pause(); this.two.removeAttribute('src'); this.next_ = null;
    try { this.one.currentTime = from; } catch { }
    this.tell('song'); if (play) this.play(); else this.tell('state');
  }
  ready() { // the next song is fetched before this one ends, so that there's hardly a gap
    const n = this.after(); if (!n || this.next_ || !(this.one.duration - this.one.currentTime < 25)) return;
    this.next_ = this.list[n - 1]; this.two.src = this.url(this.next_);
  }
  after() { // which comes next, counted from 1; 0 when none does
    if (this.mode === 'one') return this.i + 1;
    if (this.i + 1 < this.list.length) return this.i + 2;
    return this.mode === 'all' && this.list.length ? 1 : 0;
  }
  over() { if (live(this.list[this.i])) { setTimeout(() => live(this.list[this.i]) && !this.playing && this.start(true), 1500); return; } const n = this.after(); if (!n) { this.one.currentTime = 0; this.tell('end'); this.tell('state'); return; } this.i = n - 1; this.start(true); }
  broken() {
    this.tell('broken', this.list[this.i]); if (++this.bad >= Math.min(5, this.list.length) || this.mode === 'one') { this.tell('state'); return; }
    if (live(this.list[this.i])) { this.tell('state'); return; } const n = this.after(); if (n) { this.i = n - 1; this.start(true); }
  }
  play() { this.sound(); if (live(this.list[this.i]) && !this.one.getAttribute('src')) return this.start(true); this.one.play().catch(e => { if (e.name === 'NotAllowedError') this.tell('state'); }); }
  pause() { this.one.pause(); if (live(this.list[this.i])) this.drop(); } // a station goes on without us, so coming back means tuning in again
  drop() { this.one.removeAttribute('src'); this.one.load(); this.tell('state'); }
  stop() { this.one.pause(); if (live(this.list[this.i])) return this.drop(); if (this.one.getAttribute('src')) try { this.one.currentTime = 0; } catch { } this.tell('state'); }
  go(i) { this.i = i; this.start(true); }
  seek(t) { if (isFinite(t)) this.one.currentTime = t; this.tell('state'); }
  repeat(m) { this.mode = m; this.next_ = null; }
  rate(v) { for (const a of [this.one, this.two]) a.playbackRate = a.defaultPlaybackRate = v; }
  volume(v) { this.vol = v; this.tune(); }
  boost(v) { this.more = Math.max(1, Math.min(2, +v || 1)); this.tune(); }
  balance(v) { this.bal = v; this.tune(); }
  eq(on, gains, pre = 0) { this.eqOn = on; this.gains = gains; this.pre = pre; this.tune(); }
  get playing() { return !this.one.paused && !this.one.ended; }
  get waiting() { return this.playing && !!this.one.getAttribute('src') && this.one.readyState < 3; } // for more of the song to arrive
  get time() { return this.one.currentTime || 0; }
  get length() { const d = this.one.duration; return isFinite(d) ? d : 0; }
  bars() { if (!this.look) return null; this.data ||= new Uint8Array(1024); if (!this.playing) return null; this.look.getByteFrequencyData(this.data); return this.data; }
  wave() { if (!this.look || !this.playing) return null; this.shape ||= new Uint8Array(2048); this.look.getByteTimeDomainData(this.shape); return this.shape; }
}

/** The Android app plays; this only passes on what's asked and hears what happens. */
export class AppEngine {
  constructor(tell, about) {
    this.tell = tell; this.about = about; this.i = -1; this.s = {playing: false, pos: 0, len: 0, at: 0};
    addEventListener('europa', e => { const d = e.detail; if (d.kind === 'state') this.hear(d); else if (d.kind === 'broken') tell('broken', d.id); });
  }
  hear(d) {
    const moved = d.id !== this.id || d.i !== this.i; this.s = {playing: d.playing, ready: d.ready, pos: d.pos / 1000, len: d.len / 1000, at: performance.now()}; this.id = d.id; this.i = d.i;
    if (moved && d.id) this.tell('song'); this.tell('state');
    clearTimeout(this.slow); if (d.playing && !d.ready) this.slow = setTimeout(() => this.tell('waiting'), 1800); else if (this.waited) this.tell('song'); this.waited = false;
  }
  songs(l) { return JSON.stringify(l.map(this.about)); }
  set(l, i, play, from = 0) { this.i = i; this.id = l[i]; native.setQueue(this.songs(l), i, play, Math.round(from * 1000)); this.tell('song'); }
  relist(l, i) { this.i = i; native.changeQueue(this.songs(l), i); }
  play() { native.play(); } pause() { native.pause(); } stop() { native.pause(); native.seek(0); } go(i) { native.go(i); }
  seek(t) { this.s.pos = t; this.s.at = performance.now(); native.seek(Math.round(t * 1000)); }
  repeat(m) { native.repeat(m); } volume() { } boost(v) { native.boost(Math.max(1, Math.min(2, +v || 1))); } balance() { } rate(v) { native.speed(v); } eq(on, g) { native.eq(on, JSON.stringify(g)); }
  get playing() { return this.s.playing; } get length() { return this.s.len; }
  get time() { return this.s.playing && this.s.ready ? Math.min(this.s.len || 1e9, this.s.pos + (performance.now() - this.s.at) / 1000) : this.s.pos; }
  bars() { return null; } wave() { return null; }
}
