// Europa, turning: its real map wrapped round a globe and lit from one side, in ice blue and deep purple.
// The graphics card draws it a dot at a time.

const VERTEX = 'attribute vec2 p;varying vec2 v;void main(){v=p;gl_Position=vec4(p,0.,1.);}';
export const REACH = 1.5; // how far the picture goes, in radii of the moon: there's light round it
const FRAGMENT = `precision highp float;
varying vec2 v; uniform float turn,edge,beat,tip; uniform vec3 ice,deep; uniform sampler2D map;
const float PI=3.14159265;
float look(vec2 u){ return texture2D(map,vec2(fract(u.x),clamp(u.y,.002,.998))).r; }
void main(){
  vec2 q=v*${REACH.toFixed(1)}; float d=length(q); vec3 col=vec3(0.); float a=0.;
  vec3 sun=normalize(vec3(-.62,.50,.66));
  float cover=clamp((1.-d)*edge+.5,0.,1.);
  if(cover>0.){
    float z=sqrt(max(0.,1.-d*d)); vec3 n=vec3(q,z);
    float c=cos(tip), s=sin(tip); vec3 g=vec3(n.x,n.y*c-n.z*s,n.y*s+n.z*c); // it leans a little towards us
    vec2 u=vec2(atan(g.x,g.z)/(2.*PI)+turn,acos(clamp(g.y,-1.,1.))/PI), e=vec2(.9/2048.,.9/1024.);
    float m=look(u), wide=max(.15,sqrt(1.-g.y*g.y));
    // slopes, from how the brightness changes: ridges catch the light where the sun is low
    float gx=(look(u+vec2(e.x,0.))-look(u-vec2(e.x,0.)))/wide, gy=look(u+vec2(0.,e.y))-look(u-vec2(0.,e.y));
    float flat_=dot(n,sun), low=1.-smoothstep(.10,.85,flat_);
    float lit=flat_-(gx*sun.x-gy*sun.y)*(.45+1.25*low);
    float day=smoothstep(-.10,.95,lit); day=day*(.50+.50*day);
    float t=clamp((m-.17)/.80,0.,1.); t=mix(t,t*t*(3.-2.*t),.75);
    vec3 crack=mix(deep*.42,ice,.07), snow=mix(ice,vec3(1.),.34);
    vec3 ground=mix(crack,mix(mix(deep*1.5,ice,.66)*.92,snow,smoothstep(.42,1.,t)),smoothstep(.0,.66,t));
    col=ground*day*1.18;
    col+=mix(deep,ice,.10)*(.10+.12*t)*(1.-day);                               // the night side, in Jupiter's glow
    col=mix(col,col*mix(vec3(1.),deep*1.5+.25,.75),1.-smoothstep(.0,.62,flat_)); // purple towards the shadow
    float glint=pow(max(0.,dot(reflect(-sun,n),vec3(0.,0.,1.))),22.); col+=snow*glint*.16*(.4+t); // it's ice, after all
    float rim=pow(1.-z,3.2); col+=mix(deep*1.4,ice,smoothstep(-.35,.7,flat_))*rim*(.55+.5*beat);
    a=1.;
  }
  if(cover<1.){
    float h=max(0.,d-1.), side=smoothstep(-1.,1.,dot(q/d,normalize(sun.xy)));
    float k=(exp(-h*26.)*.55+exp(-h*7.)*.24+exp(-h*2.8)*.06)*(.30+.70*side)*(1.+1.1*beat);
    k*=1.-smoothstep(${(REACH * .66).toFixed(2)},${REACH.toFixed(2)},d);
    vec3 light=mix(deep*1.35,ice,side*.8); col=col*cover+light*k*(1.-cover); a=cover+clamp(k,0.,1.)*(1.-cover);
  }
  gl_FragColor=vec4(min(col,vec3(1.)),a);
}`;

const hex = c => [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16) / 255);

// The same moon worked out by the processor, for devices whose graphics card can't: smaller and a little plainer.
function simple(canvas, picture) {
  const W = 1024, H = 512, m = document.createElement('canvas'); m.width = W; m.height = H; const k = m.getContext('2d', {willReadFrequently: true}); k.drawImage(picture, 0, 0, W, H); const d = k.getImageData(0, 0, W, H).data, map = new Float32Array(W * H); for (let i = 0; i < map.length; i++) map[i] = d[i * 4] / 255;
  const step = (a, b, v) => { v = Math.max(0, Math.min(1, (v - a) / (b - a))); return v * v * (3 - 2 * v); }, len = Math.hypot(.62, .50, .66), sun = [-.62 / len, .50 / len, .66 / len], g = canvas.getContext('2d'); let made = '', N, px, U, V, flat, side, still;
  return ({turn, tip = .12, size, ice, deep}) => {
    N = Math.min(420, size); const I = hex(ice), D = hex(deep), key = [N, tip.toFixed(3), ice, deep].join();
    if (key !== made) { // everything that doesn't change while it turns
      made = key; canvas.width = canvas.height = N; px = g.createImageData(N, N); U = new Float32Array(N * N); V = new Int32Array(N * N).fill(-1); flat = new Float32Array(N * N); side = new Float32Array(N * N); still = new Uint8ClampedArray(N * N * 4); const c = Math.cos(tip), s = Math.sin(tip), edge = N / 2 / REACH;
      for (let j = 0, p = 0; j < N; j++) for (let i = 0; i < N; i++, p++) {
        const x = ((i + .5) / N * 2 - 1) * REACH, y = (1 - (j + .5) / N * 2) * REACH, r = Math.hypot(x, y), cover = Math.max(0, Math.min(1, (1 - r) * edge + .5));
        if (r < 1) { const z = Math.sqrt(1 - r * r), gy = y * c - z * s, gz = y * s + z * c; U[p] = Math.atan2(x, gz) / (2 * Math.PI) + 4; V[p] = Math.min(H - 1, Math.acos(Math.max(-1, Math.min(1, gy))) / Math.PI * H | 0) * W; flat[p] = x * sun[0] + y * sun[1] + z * sun[2]; side[p] = (1 - z) ** 3.2 * .55; }
        const h = Math.max(0, r - 1), q = step(-1, 1, (x * sun[0] + y * sun[1]) / (r * Math.hypot(sun[0], sun[1]) || 1)), a = (Math.exp(-h * 26) * .55 + Math.exp(-h * 7) * .24 + Math.exp(-h * 2.8) * .06) * (.3 + .7 * q) * (1 - step(REACH * .66, REACH, r)); for (let n = 0; n < 3; n++) still[p * 4 + n] = 255 * (D[n] * 1.35 * (1 - q * .8) + I[n] * q * .8); still[p * 4 + 3] = 255 * Math.max(cover, a);
      }
      px.data.set(still);
    }
    for (let p = 0; p < N * N; p++) {
      if (V[p] < 0) continue; const u = (U[p] + turn) * W, a = u | 0, f = u - a, l = map[V[p] + (a & W - 1)], r = map[V[p] + (a + 1 & W - 1)], v = l * (1 - f) + r * f, lit = flat[p] - (r - l) * sun[0] * 2.2; let day = step(-.10, .95, lit); day *= .5 + .5 * day;
      let t = Math.max(0, Math.min(1, (v - .17) / .80)); t = t * .25 + .75 * t * t * (3 - 2 * t); const lo = step(0, .66, t), hi = step(.42, 1, t), dusk = .75 * (1 - step(0, .62, flat[p])), rim = side[p], rs = step(-.35, .7, flat[p]);
      for (let n = 0; n < 3; n++) { const crack = D[n] * .39 + I[n] * .07, mid = (D[n] * .51 + I[n] * .66) * .92, snow = I[n] * .66 + .34; let c = (crack * (1 - lo) + (mid * (1 - hi) + snow * hi) * lo) * day * 1.18 + (D[n] * .9 + I[n] * .1) * (.10 + .12 * t) * (1 - day); c *= 1 - dusk + dusk * (D[n] * 1.5 + .25); px.data[p * 4 + n] = 255 * (c + (D[n] * 1.4 * (1 - rs) + I[n] * rs) * rim); }
    }
    g.putImageData(px, 0, 0);
  };
}

/** Draws into a canvas. */
export async function europa(canvas) {
  const gl = canvas.getContext('webgl', {alpha: true, premultipliedAlpha: true, antialias: false, powerPreference: 'low-power', preserveDrawingBuffer: true});
  const picture = new Image(); picture.src = 'europa.webp'; await picture.decode();
  if (!gl) return simple(canvas, picture);
  let at, p;
  function begin() {
    const make = (kind, text) => { const s = gl.createShader(kind); gl.shaderSource(s, text); gl.compileShader(s); return s; };
    p = gl.createProgram(); const f = make(gl.FRAGMENT_SHADER, FRAGMENT); gl.attachShader(p, make(gl.VERTEX_SHADER, VERTEX)); gl.attachShader(p, f); gl.bindAttribLocation(p, 0, 'p'); gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(gl.getShaderInfoLog(f) || gl.getProgramInfoLog(p));
    const all = {}; at = n => all[n] ??= gl.getUniformLocation(p, n); gl.useProgram(p);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture()); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, picture);
    for (const [k, v] of [['TEXTURE_WRAP_S', 'REPEAT'], ['TEXTURE_WRAP_T', 'CLAMP_TO_EDGE'], ['TEXTURE_MIN_FILTER', 'LINEAR'], ['TEXTURE_MAG_FILTER', 'LINEAR']]) gl.texParameteri(gl.TEXTURE_2D, gl[k], gl[v]);
  }
  canvas.addEventListener('webglcontextlost', e => e.preventDefault()); canvas.addEventListener('webglcontextrestored', begin); begin();
  return ({turn, tip = .12, size, ice, deep, beat = 0}) => {
    if (gl.isContextLost()) return;
    if (canvas.width !== size) canvas.width = canvas.height = size;
    gl.viewport(0, 0, size, size); gl.uniform1f(at('turn'), turn); gl.uniform1f(at('tip'), tip); gl.uniform1f(at('edge'), size / 2 / REACH); gl.uniform1f(at('beat'), beat);
    gl.uniform3fv(at('ice'), hex(ice)); gl.uniform3fv(at('deep'), hex(deep)); gl.uniform1i(at('map'), 0);
    gl.clearColor(0, 0, 0, 0); gl.clear(gl.COLOR_BUFFER_BIT); gl.drawArrays(gl.TRIANGLES, 0, 3);
  };
}
