'use strict';
// Muñecos del equipo: cada persona camina al pie de la pantalla y engorda con los pedidos del mes.
// El botón de la esquina los hace entrar caminando o salir corriendo; la elección queda en este dispositivo.
(() => {
  const T = [2, 5, 9, 14, 20, 27, 35, 42, 50];
  const stageOf = n => { let s = 0; while (s < T.length && n >= T[s]) s++; return s; };
  const SK = '#F6D2B3', SKD = '#E2B08C', X = 150, FL = 183;
  const RX = s => 10 + s * 13.5, RY = s => 15 + s * 7.6;
  const COLORS = ['#E8735A', '#4F8FD9', '#5BB58A', '#9B7BE0', '#F0A030', '#D4537E', '#2BB3C0', '#8D6E63', '#A8B83A', '#6C7A9C'];
  const HATS = ['gorro', 'pelo', 'moño', 'vincha', 'lentes', 'pelo', 'gorro'];
  const KEY = 'munecos-mostrar'; // solo se guarda cuando la persona toca el botón
  const MAX_PEOPLE = 14;
  const pick = a => a[Math.floor(Math.random() * a.length)];
  const backOut = u => { const c1 = 1.70158, c3 = c1 + 1; return 1 + c3 * Math.pow(u - 1, 3) + c1 * Math.pow(u - 1, 2); };
  const hash = s => { let h = 2166136261; for (const ch of s.toLowerCase()) { h ^= ch.codePointAt(0); h = Math.imul(h, 16777619); } return h >>> 0; };
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;

  function geo(s) {
    const rx = RX(s), ry = RY(s), cy = FL - ry, hr = 11 + s * 1.1, hy = cy - ry - hr * .4 + s * 3.1;
    return { rx, ry, cy, hr, hy, ey: hy - 1, my: hy + hr * .45, fx: X + rx - 3, fy: cy - ry * .25, bx: X - rx + 3 };
  }
  const topOf = s => { const g = geo(s); return g.hy - g.hr * 1.9; };

  function draw(c, hat, s) {
    const g = geo(s), { rx, ry, cy, hr, hy, ey, my, fx, fy, bx } = g;
    let h = '', h2 = '';
    if (hat === 'gorro') h = `<path d="M${X - hr} ${hy - hr * .4} Q${X} ${hy - hr * 2.3} ${X + hr} ${hy - hr * .4}Z" fill="${c}"/><circle cx="${X}" cy="${hy - hr * 1.75}" r="3.2" fill="#fff"/>`;
    if (hat === 'pelo') h = `<path d="M${X - hr} ${hy - 2} Q${X - hr * .6} ${hy - hr * 1.4} ${X} ${hy - hr * 1.1} Q${X + hr * .6} ${hy - hr * 1.5} ${X + hr} ${hy - 2} Q${X + hr * .2} ${hy - hr * .6} ${X} ${hy - hr * .55} Q${X - hr * .3} ${hy - hr * .7} ${X - hr} ${hy - 2}Z" fill="#5a3b2a"/>`;
    if (hat === 'moño') h = `<path d="M${X + 2} ${hy - hr} l10 -7 v11z M${X + 2} ${hy - hr} l-9 -7 v11z" fill="#E86AA0"/>`;
    if (hat === 'vincha') h = `<rect x="${X - hr}" y="${hy - hr * .75}" width="${hr * 2}" height="4" rx="2" fill="#F2C744"/>`;
    if (hat === 'lentes') h2 = `<rect x="${X - 10}" y="${ey - 5.5}" width="20" height="10" rx="4.5" fill="none" stroke="#222" stroke-width="1.3"/>`;
    const nr = Math.max(0, Math.min(s - 2, 6));
    const rolls = Array.from({ length: nr }, (_, k) => {
      const yy = cy - ry * .25 + k * ry * .17, w = rx * Math.sqrt(Math.max(0, 1 - Math.pow((yy - cy) / ry, 2))) * .99;
      return `<path d="M${X - w} ${yy} q${rx * .16} ${ry * .06} ${rx * .32} 0 M${X + w} ${yy} q${-rx * .16} ${ry * .06} ${-rx * .32} 0" stroke="rgba(0,0,0,.2)" stroke-width="1.6" fill="none" stroke-linecap="round"/>`;
    }).join('');
    const crop = s >= 6 ? .48 : .3;
    const belly = s >= 3 ? `<ellipse cx="${X}" cy="${cy + ry * (.9 - crop)}" rx="${rx * (s >= 6 ? .86 : .66)}" ry="${ry * crop}" fill="${SK}"/><circle cx="${X}" cy="${cy + ry * .55}" r="${1.4 + s * .45}" fill="${SKD}"/>` : '';
    const chin = s >= 3 ? Array.from({ length: s >= 7 ? 3 : s >= 5 ? 2 : 1 }, (_, k) => `<path d="M${X - hr * (.55 + k * .15)} ${hy + hr * (.92 + k * .25)} Q${X} ${hy + hr * (1.45 + k * .3)} ${X + hr * (.55 + k * .15)} ${hy + hr * (.92 + k * .25)}" stroke="${SKD}" stroke-width="1.5" fill="none"/>`).join('') : '';
    const mouth = s < 2
      ? `<path d="M${X - 5} ${my} Q${X} ${my + 4} ${X + 5} ${my}" stroke="#222" stroke-width="1.4" fill="none" stroke-linecap="round"/>`
      : `<path d="M${X - 6} ${my - 1} Q${X} ${my + 8} ${X + 6} ${my - 1}Z" fill="#7a2b2b"/><ellipse cx="${X + 1}" cy="${my + 3.5}" rx="2.6" ry="1.6" fill="#F28C9A"/>`;
    const croissant = '<path d="M-8 3 Q0 -9 8 3 Q0 -2 -8 3Z" fill="#D9A050" stroke="#a8722c" stroke-width=".8"/><path d="M-3 -2 L-1 2 M2 -3 L3 1" stroke="#a8722c" stroke-width=".6"/>';
    const moons = s >= 8 ? Array.from({ length: s - 7 }, (_, k) => `<g class="orbit" data-k="${k}"><g transform="translate(${X + rx + 16 + k * 10} ${cy})">${croissant}</g></g>`).join('') : '';
    const crumbs = s >= 4 ? Array.from({ length: s * 2 }, (_, k) => `<circle cx="${X + rx * Math.sin(k * 12.9) * .7}" cy="${cy + ry * Math.cos(k * 7.3) * .6}" r="1.6" fill="#c9a36a"/>`).join('') : '';
    const sweat = s >= 4 ? `<path class="drip" d="M${X + hr + 2} ${hy - 4} q2 4 0 6 q-2 -2 0 -6Z" fill="#7cc4f2"/>` + (s >= 6 ? `<path class="drip late" d="M${X - hr - 3} ${hy - 2} q2 4 0 6 q-2 -2 0 -6Z" fill="#7cc4f2"/>` : '') : '';
    const btn = s >= 5 ? `<circle class="pop" cx="${X}" cy="${cy - ry * .3}" r="2.8" fill="#fff" stroke="#888" stroke-width=".7"/>` : `<circle cx="${X}" cy="${cy - ry * .3}" r="1.6" fill="#fff" opacity=".85"/>`;
    const cracks = s >= 8 ? `<path d="M${X - rx * .6} 194 l8 -3 l6 4 l9 -4 M${X + rx * .3} 194 l7 -4 l5 3 l10 -3" stroke="#8a7a66" stroke-width="1.2" fill="none"/>` : '';
    const cheeks = s >= 2 ? `<circle cx="${X - hr * .7}" cy="${my - 1}" r="${2 + s * .6}" fill="#F29A9A" opacity=".75"/><circle cx="${X + hr * .7}" cy="${my - 1}" r="${2 + s * .6}" fill="#F29A9A" opacity=".75"/>` : '';
    return `<svg viewBox="0 0 300 200" width="100%" height="100%" focusable="false">${cracks}
<g class="lgL"><rect x="143" y="179" width="4" height="11" rx="2" fill="#3a3a3a"/><ellipse cx="144" cy="191" rx="4.5" ry="2.4" fill="#222"/></g>
<g class="lgR"><rect x="153" y="179" width="4" height="11" rx="2" fill="#3a3a3a"/><ellipse cx="156" cy="191" rx="4.5" ry="2.4" fill="#222"/></g>
<g class="bodyG">
<g class="armB"><path d="M${bx} ${fy} q-8 4 -8 12" stroke="${SK}" stroke-width="3.5" fill="none" stroke-linecap="round"/></g>
<g class="bellyG"><ellipse cx="${X}" cy="${cy}" rx="${rx}" ry="${ry}" fill="${c}"/><ellipse cx="${X - rx * .38}" cy="${cy - ry * .45}" rx="${rx * .22}" ry="${ry * .16}" fill="#fff" opacity=".25"/>${belly}${rolls}${btn}${crumbs}</g>
<g class="armF"><path d="M${fx} ${fy} q5 -1 7 -5" stroke="${SK}" stroke-width="3.5" fill="none" stroke-linecap="round"/></g>
<g class="head"><circle cx="${X}" cy="${hy}" r="${hr}" fill="${SK}"/>${chin}${h}
<circle cx="${X - 4.5}" cy="${ey}" r="4.6" fill="#fff" stroke="#222" stroke-width=".7"/><circle cx="${X + 4.5}" cy="${ey}" r="4.6" fill="#fff" stroke="#222" stroke-width=".7"/>
<circle class="pup" cx="${X - 4.5}" cy="${ey}" r="2.1" fill="#222"/><circle class="pup" cx="${X + 4.5}" cy="${ey}" r="2.1" fill="#222"/>
<g class="lids"><circle cx="${X - 4.5}" cy="${ey}" r="5.1" fill="${SK}"/><circle cx="${X + 4.5}" cy="${ey}" r="5.1" fill="${SK}"/></g>${h2}
${cheeks}<g class="mN">${mouth}</g><ellipse class="mC" cx="${X}" cy="${my + 2}" rx="4.5" ry="4" fill="#7a2b2b" opacity="0"/>${sweat}</g>
<g class="food"><g transform="translate(${fx + 9} ${fy - 6}) rotate(-20)">${croissant}</g></g>
</g>${moons}</svg>`;
  }

  const lines = [
    ['¿Pedimos algo?', 'Tengo hambre', 'Solo un cafecito', 'Hoy no como nada', 'Yo vengo por el mate nomás', 'Con un mate cocido estoy', 'Hoy traje vianda... de aire', 'Yo miro nomás', 'Una galletita de agua y listo', '¿Las calorías del finde cuentan?'],
    ['Una medialuna no es nada', '¿Quién paga hoy?', 'Huele a bollos', 'Las de grasa no cuentan', 'Es fruta... arriba de una tarta', 'El dulce de leche es lácteo, o sea sano', '¿Hay de las que tienen membrillo?', 'Yo pido y después veo', 'Dos medialunas son una, pero doble'],
    ['Mañana empiezo la dieta', '¿Quedan empanadas?', '*burp*', 'Es la última, lo juro', 'Me aprieta el pantalón', 'El lunes arranco el gimnasio', 'La balanza está descalibrada', 'No es panza, es ahorro de energía', '¿Esa docena era para todos?', 'Me ato los cordones... el año que viene'],
    ['No paso por la puerta', 'Rodar es más fácil', '¿Eso es una torta?', 'Mis pies... ¿dónde están?', '*BUUURP*', 'Hace dos años que no me veo las zapatillas', 'Me pesaron en la balanza de camiones', 'El ascensor me pidió que use la escalera', 'Mi sombra pide permiso', 'Abrazame, si llegás'],
    ['Tengo mi propia gravedad', 'Ya tengo satélites', '¿Alguien vio el piso?', 'Perdón por el temblor', 'Pedí para todos... y me lo comí', 'La NASA me llamó para estudiarme', 'Tengo código postal propio', 'Google Maps me marca como rotonda', 'Cuando me siento, me siento en todas las sillas', 'Si me caigo, es un eclipse']];
  const say = s => pick(lines[s < 2 ? 0 : s < 4 ? 1 : s < 6 ? 2 : s < 8 ? 3 : 4]);
  const J = {
    eat: ['Ñam', '¡Mmm!', '*crunch*', 'Esta no cuenta', 'Se me cayó en la boca', 'Era para {otro}... ups', 'En el aire no tiene calorías', 'Una más y paro'],
    roll: ['¡Allá voy!', '¡Abran paso!', '¡Sin frenos!', '¡Modo bola de boliche!', '¡Cuidado, que no doblo!'],
    dizzy: ['Uff...', 'Veo medialunas girando', '¿Quién movió el piso?', 'Creo que me comí el mareo'],
    wall: ['¡Ouch!', '¿Quién puso esa pared?', 'La pared empezó', 'Perdón, pared'],
    hit: ['¡{otro}, mirá por dónde panzás!', '¡{otro}, frená!', '¡Ey!', '¡Me atropelló un postre!', 'Vi mi vida pasar... eran todas medialunas'],
    hitPlanet: ['¡Me atropelló un planeta!', '¡Entré en órbita!', '¡Houston, tenemos una panza!'],
    sorry: ['Perdón, {otro}', '{otro}, no te vi, me tapa la panza', 'Fue el rebote', 'Era mi zona de aterrizaje'],
    pat: ['Esto es pura inversión', 'Acá guardo los ahorros', 'Tranqui, panza, ya viene la merienda', 'No es grasa, es reserva'],
    look: ['¿Alguien dijo bollos?', 'Me pareció oler dulce de leche', '¿Hay alguien con budín?', 'Shh... ¿escuchaste un paquete?'],
    up: ['¡Uy!', '¡Más!', '*burp*', 'Ahora sí', 'Se me achicó la remera'],
    planet: ['¡Soy un planeta!'],
    enter: ['¡Llegué!', '¿Qué hay de merienda?', '¡Hola, equipo!', 'Vine por las medialunas'],
    leave: ['¡Chau!', '¡Me voy a merendar!', 'Nos vemos en la panadería', '¡Fuga!'],
    click: ['¡Eso hace cosquillas!', 'No toques la panza, que está ocupada', '¿Me trajiste algo?', 'Pinchame y sale dulce de leche']
  };
  const chats = [['¡{otro}, convidame!', 'Ni en sueños, {otro}'], ['{otro}, ¿bajaste de peso?', 'Sí, se me cayó una miga'], ['¿Viste lo que pidió {otro3}?', 'Lo vi... y me lo comí'], ['{otro}, tenés algo en la cara', 'Es el postre de ayer'],
    ['¿Me convidás?', 'Ni en sueños'], ['¿Viste el pedido de hoy?', 'Lo vi, lo pedí y lo comí'], ['¿Hacemos dieta juntos?', 'Dale, después de la merienda'], ['¿Pedimos para compartir?', 'Compartir es pedir dos'], ['¿Quién paga hoy?', 'El último que llega a la medialuna'], ['Te veo cambiado', 'Es la luz... y los bollos'], ['¿Corremos una carrera?', 'Solo si la meta es la panadería'], ['¿Cuántas comiste?', 'Contando esta... ¿o sin contar esta?']];

  let gen = 0, root, stage, btn, me = 0, ws = [], K = .6, visible = false, running = false, refreshTimer = 0, lastFetch = 0;
  const others = w => ws.filter(o => o !== w).map(o => o.name);
  const rpx = s => Math.max(RX(s) * K, 10);
  const floorY = () => stage.clientHeight - parseFloat(getComputedStyle(stage).paddingBottom || 0) - 22;

  function puff(x, y, sz, col, dx, dy, dur, ease) {
    const d = document.createElement('span');
    d.className = 'muneco-puff';
    Object.assign(d.style, { left: `${x - sz / 2}px`, top: `${y - sz / 2}px`, width: `${sz}px`, height: `${sz}px`, background: col });
    stage.appendChild(d);
    d.animate([{ transform: 'translate(0,0) scale(.6)', opacity: 1 }, { transform: `translate(${dx}px,${dy}px) scale(1.3)`, opacity: 0 }], { duration: dur, easing: ease || 'cubic-bezier(.2,.7,.4,1)' }).onfinish = () => d.remove();
  }
  function dust(w, n) {
    if (reduce) return;
    const y = floorY() - 3;
    for (let i = 0; i < n; i++) puff(w.c + (Math.random() - .5) * rpx(w.s) * 1.7, y, (6 + Math.random() * 8 + w.s * 1.2) * K / .8, 'rgba(140,125,105,.35)', (Math.random() - .5) * 60, -8 - Math.random() * 22, 600 + Math.random() * 400);
  }
  function crumbs(w) {
    const f = floorY(), y = f - w.y - (200 - w.g.my - 2) * K;
    for (let i = 0; i < 7; i++) puff(w.c + (Math.random() - .5) * 8, y, 3 + Math.random() * 2, '#c9a36a', (Math.random() - .5) * 50, f - y, 700 + Math.random() * 300, 'cubic-bezier(.5,0,1,.7)');
  }
  function quake(a) {
    if (reduce) return;
    stage.animate([{ transform: 'translate(0,0)' }, { transform: `translate(${a * .5}px,${a}px)` }, { transform: `translate(${-a * .5}px,${-a * .5}px)` }, { transform: 'translate(0,0)' }], { duration: 170 });
  }
  function talk(w, txt, other) {
    txt = txt.replace('{otro}', other || pick(others(w)) || 'che').replace('{yo}', w.name);
    w.bub.textContent = txt;
    w.bub.classList.add('on');
    w.talk = 110 + txt.length * 3;
  }

  function mk(p, cx, dir) {
    const el = document.createElement('div');
    el.className = 'muneco' + (p.id === me ? ' is-me' : '');
    el.innerHTML = '<div class="muneco-bub"></div><div class="muneco-inf"></div><div class="muneco-tag"></div>';
    const h = hash(p.name);
    const used = new Set(ws.map(o => o.color));
    let ci = h % COLORS.length;
    for (let i = 0; i < COLORS.length && used.has(COLORS[ci]); i++) ci = (ci + 1) % COLORS.length;
    const w = { id: p.id, name: p.name, orders: p.orders, el, color: COLORS[ci], hat: HATS[(h >>> 8) % HATS.length], c: cx, dir, dirS: dir,
      bub: el.querySelector('.muneco-bub'), inf: el.querySelector('.muneco-inf'), tag: el.querySelector('.muneco-tag'),
      p: Math.random() * 6, a: 1, y: 0, j: 0, jv: 0, hl: 0, hv: 0, pl: 0, ang: 0, land: 0, talk: 0, cool: 0, chew: 0, bt: 60 + Math.random() * 200, bf: 0, ppx: 0, ppy: 0, half: 0, state: 'walk', st: 0, pend: null };
    el.style.setProperty('--c', w.color);
    w.tag.textContent = p.name;
    stage.appendChild(el);
    el.addEventListener('click', () => { w.jv += 3.5; w.land = 8; if (w.s >= 8) quake(6); talk(w, Math.random() < .5 ? pick(J.click) : say(w.s)); });
    rebuild(w);
    return w;
  }
  function rebuild(w) {
    w.s = stageOf(w.orders);
    w.g = geo(w.s);
    w.inf.innerHTML = `<div class="muneco-body">${draw(w.color, w.hat, w.s)}</div>`;
    const q = k => w.inf.querySelector('.' + k);
    w.r = { div: q('muneco-body'), body: q('bodyG'), lL: q('lgL'), lR: q('lgR'), belly: q('bellyG'), head: q('head'), aB: q('armB'), aF: q('armF'), food: q('food'), pups: w.inf.querySelectorAll('.pup'), lids: q('lids'), mN: q('mN'), mC: q('mC') };
    w.inf.querySelectorAll('.orbit').forEach(o => { const k = +o.dataset.k; Object.assign(o.style, { transformOrigin: `${X}px ${w.g.cy}px`, animationDuration: `${3.5 + k * 1.7}s`, animationDelay: `-${k}s` }); });
    w.v = Math.max(.2, 1.1 - w.s * .11);
    w.el.style.zIndex = String(20 - w.s);
    size(w);
  }
  function size(w) {
    Object.assign(w.el.style, { width: `${300 * K}px`, height: `${200 * K}px` });
    w.bub.style.bottom = `${Math.min((200 - topOf(w.s) + 6) * K, stage.clientHeight - 48)}px`;
    render(w);
  }
  function fitScale() {
    const maxS = ws.reduce((m, w) => Math.max(m, w.s), 0);
    const avail = stage.clientHeight - parseFloat(getComputedStyle(stage).paddingBottom || 0) - 30;
    const k = Math.min(.62, avail / (195 - topOf(maxS)));
    if (Math.abs(k - K) > .001) { K = k; ws.forEach(size); }
  }

  function setState(w, s) {
    w.state = s; w.st = 0;
    if (s === 'idle') {
      w.action = pick(['bite', 'bite', 'look', 'pat']);
      w.dur = w.action === 'bite' ? 105 : 115;
      if (w.action !== 'bite' && Math.random() < .6) talk(w, pick(J[w.action]));
    }
  }
  function chomp(w) { w.chew = 50; w.jv += 1.8; crumbs(w); if (Math.random() < .6) talk(w, pick(J.eat)); }

  function step(w, W) {
    const s = w.s; w.st++;
    let ta = 0, move = 0;
    if (w.cool > 0) w.cool--;
    if (w.talk > 0 && --w.talk === 0) w.bub.classList.remove('on');
    if (w.pend && --w.pend.t <= 0) { talk(w, w.pend.txt); w.pend = null; }
    if (!w.talk && !w.pend && w.state === 'walk' && Math.random() < .002) talk(w, say(s));
    const R = rpx(s);
    switch (w.state) {
      case 'walk': ta = 1; move = w.v * w.a; if (Math.random() < .003) setState(w, 'idle'); else if (s >= 6 && Math.random() < .0035) setState(w, 'crouch'); break;
      case 'idle': if (w.action === 'bite' && w.st === 28) chomp(w); if (w.action === 'pat' && w.st % 22 === 0 && w.st < 95) w.jv += 2.6; if (w.st > w.dur) setState(w, 'walk'); break;
      case 'crouch': if (w.st >= 22) { setState(w, 'roll'); talk(w, pick(J.roll)); dust(w, 6); } break;
      case 'roll': move = 2.6; w.ang += 2.6 * 360 / (2 * Math.PI * R); if (w.st % 8 === 0) dust(w, 1); if (w.st > 150) { setState(w, 'dizzy'); talk(w, pick(J.dizzy)); w.land = 10; dust(w, 5); if (s >= 8) quake(5); } break;
      case 'dizzy': if (w.st > 75) setState(w, 'walk'); break;
      case 'hop': move = 1.8; w.y = Math.sin(Math.PI * Math.min(1, w.st / 40)) * 60 * K / .8; if (w.st >= 40) { w.y = 0; w.land = 12; w.jv += 2; dust(w, 5); setState(w, 'walk'); } break;
      case 'enter': ta = 1; move = 2.4 * w.a; if (w.c > R && w.c < W - R && Math.abs(w.c - w.goal) < 4) setState(w, 'walk'); break;
      case 'leave': ta = 1; move = s >= 6 ? 3.4 : 3; if (s >= 6) w.ang += move * 360 / (2 * Math.PI * R); break;
    }
    if (w.state !== 'roll' && w.state !== 'leave' && w.ang) { const tg = Math.round(w.ang / 360) * 360; w.ang += (tg - w.ang) * .12; if (Math.abs(tg - w.ang) < .5) w.ang = 0; }
    w.a += (ta - w.a) * .1;
    w.p += (.17 - s * .009) * (w.state === 'leave' || w.state === 'enter' ? 1.6 : 1);
    w.c += w.dir * move;
    if (w.state === 'enter') w.dir = w.goal > w.c ? 1 : -1;
    else if (w.state !== 'leave' && (w.c < R || w.c > W - R)) {
      w.dir = w.c < R ? 1 : -1; w.c = Math.max(R, Math.min(W - R, w.c)); w.land = Math.max(w.land, 6); w.jv += 2;
      if (s >= 6 || Math.random() < .3) talk(w, pick(J.wall));
      if (s >= 6) dust(w, 3);
      if (s >= 8) quake(4);
    }
    w.dirS += (w.dir - w.dirS) * .3;
    const half = Math.floor(w.p / Math.PI);
    if (half !== w.half) { w.half = half; if (w.state === 'walk' && w.a > .6) { if (s >= 6) dust(w, 2); if (s >= 8) quake(s - 6); } }
    render(w);
  }

  function render(w) {
    const s = w.s, g = w.g, r = w.r, a = reduce ? 0 : w.a, sp = Math.sin(w.p), rolling = w.state === 'roll' || (w.state === 'leave' && s >= 6);
    const lift = Math.abs(sp) * Math.max(1, 5 - s * .45) * a, contact = Math.pow(1 - Math.abs(sp), 6) * a;
    let k = contact * (.05 + s * .012);
    if (w.state === 'crouch') k += Math.min(1, w.st / 18) * .2;
    if (w.land > 0) { k += w.land / 12 * .24; w.land--; }
    let sx = 1 + k, sy = 1 - k;
    if (w.state === 'hop') { const u = Math.sin(Math.PI * Math.min(1, w.st / 40)); sy = 1 + .14 * u; sx = 1 - .08 * u; }
    const dl = lift - w.pl; w.pl = lift;
    w.jv += (-dl * (.8 + s * .25) - w.j) * .18; w.jv *= .84; w.j = Math.max(-5, Math.min(5, w.j + w.jv));
    w.hv += (-dl * 2.2 - w.hl) * .2; w.hv *= .78; w.hl += w.hv;
    const bounce = rolling ? Math.abs(Math.sin(w.ang * Math.PI / 90)) * 3 : 0;
    r.body.setAttribute('transform', `translate(0 ${-lift - bounce}) rotate(${w.ang} ${X} ${g.cy}) translate(${X} ${FL}) scale(${sx} ${sy}) translate(${-X} ${-FL})`);
    const legA = sp * 26 * a, lo = rolling || (w.state === 'crouch' && w.st > 14) ? 0 : 1;
    r.lL.setAttribute('transform', `rotate(${legA} 145 180)`); r.lR.setAttribute('transform', `rotate(${-legA} 155 180)`);
    r.lL.setAttribute('opacity', lo); r.lR.setAttribute('opacity', lo);
    const bb = g.cy + g.ry;
    r.belly.setAttribute('transform', `translate(${X} ${bb}) scale(${1 - w.j * .022} ${1 + w.j * .04}) translate(${-X} ${-bb})`);
    r.head.setAttribute('transform', `translate(0 ${w.hl}) rotate(${Math.sin(w.p + 1) * 4 * a + (w.state === 'dizzy' ? Math.sin(w.st * .3) * 8 : 0)} ${X} ${g.hy + g.hr})`);
    let armF = sp * 20 * a, fdx = 0, fdy = 0, frot = 0, fsc = 1;
    const fx = g.fx + 9, fy = g.fy - 6;
    const bite = w.state === 'idle' && w.action === 'bite';
    if (bite) {
      const t = w.st, tx = X - fx, ty = g.my + 2 - fy;
      if (t <= 28) { const u = t / 28, e = u * u * (3 - 2 * u), arc = s >= 3 ? 50 + s * 5 : 10; fdx = tx * e; fdy = ty * e - Math.sin(Math.PI * u) * arc; frot = s >= 3 ? u * 540 : -30 * u; armF = s >= 3 ? -70 * Math.sin(Math.PI * Math.min(1, t / 14)) : -55 * e; }
      else if (t < 72) { fsc = 0; armF = s >= 3 ? 0 : -55 * Math.max(0, 1 - (t - 28) / 12); }
      else if (t < 92) fsc = backOut((t - 72) / 20);
    }
    if (w.state === 'idle' && w.action === 'pat') armF = 55 + Math.sin(w.st * .45) * 14;
    if (rolling || w.state === 'crouch') armF = -40;
    if (w.state === 'leave' && !rolling) armF = -60 + sp * 30;
    r.aF.setAttribute('transform', `rotate(${armF} ${g.fx} ${g.fy})`);
    r.aB.setAttribute('transform', `rotate(${rolling ? 40 : -sp * 28 * a} ${g.bx} ${g.fy})`);
    r.food.setAttribute('transform', `translate(${fdx} ${fdy}) translate(${fx} ${fy}) rotate(${frot}) scale(${fsc}) translate(${-fx} ${-fy})`);
    let px = 1.6, py = 0;
    if (w.state === 'idle' && w.action === 'look') { px = Math.sin(w.st * .06) * 2.6; py = -.6; }
    if (bite && w.st < 28) { px = 1.2; py = -1.6; }
    if (w.state === 'dizzy') { px = Math.cos(w.st * .35) * 2.3; py = Math.sin(w.st * .35) * 2.3; }
    if (w.state === 'hop') { px = 0; py = -2; }
    w.ppx += (px - w.ppx) * .3; w.ppy += (py + w.hl * .35 - w.ppy) * .3;
    const L = Math.hypot(w.ppx, w.ppy), m = L > 2.5 ? 2.5 / L : 1;
    r.pups.forEach(p => p.setAttribute('transform', `translate(${w.ppx * m} ${w.ppy * m})`));
    w.bt--;
    if (w.bt < 0 && !w.bf) w.bf = 1;
    let lid = 0;
    if (w.bf) { lid = Math.sin(Math.PI * w.bf / 9); if (++w.bf > 9) { w.bf = 0; w.bt = 100 + Math.random() * 220; } }
    if (w.state === 'dizzy') lid = Math.max(lid, .45);
    if (w.state === 'crouch') lid = Math.max(lid, .3);
    const lt = g.ey - 5.1;
    r.lids.setAttribute('transform', `translate(0 ${lt}) scale(1 ${lid}) translate(0 ${-lt})`);
    const chewing = w.chew > 0 || (s >= 4 && !reduce);
    if (w.chew > 0) w.chew--;
    r.mN.setAttribute('opacity', chewing ? 0 : 1); r.mC.setAttribute('opacity', chewing ? 1 : 0);
    if (chewing) { const mt = g.my - 2, ck = .3 + .7 * Math.abs(Math.sin(w.st * .28)); r.mC.setAttribute('transform', `translate(0 ${mt}) scale(1 ${ck}) translate(0 ${-mt})`); }
    const tilt = rolling ? 0 : sp * Math.min(3 + s * 1.4, 10) * a;
    w.el.style.transform = `translate(${w.c - 150 * K}px,${-w.y}px)`;
    r.div.style.transform = `scaleX(${w.dirS}) rotate(${tilt}deg)`;
  }

  function collide() {
    const ms = ws.filter(w => w.state !== 'hop' && w.state !== 'enter' && w.state !== 'leave').sort((a, b) => a.c - b.c);
    for (let i = 0; i < ms.length - 1; i++) {
      const a = ms[i], b = ms[i + 1];
      if (b.c - a.c < (rpx(a.s) + rpx(b.s)) * .9 && !a.cool && !b.cool) {
        const [bg, sm] = a.s >= b.s ? [a, b] : [b, a];
        sm.dir = sm === a ? -1 : 1; bg.cool = sm.cool = 80; bg.jv += 3.5; bg.land = 8;
        if (bg.s === sm.s) { bg.dir = -sm.dir; sm.land = 8; sm.jv += 3.5; } else setState(sm, 'hop');
        dust(bg, 3);
        if (bg.s >= 8) quake(5);
        talk(sm, bg.state === 'roll' ? '¡Strike!' : bg.s >= 8 ? pick(J.hitPlanet) : pick(J.hit), bg.name);
        if (Math.random() < .7) bg.pend = { t: 60, txt: pick(J.sorry).replace('{otro}', sm.name) };
      }
    }
  }
  function chat() {
    if (Math.random() > .004) return;
    const free = ws.filter(w => !w.talk && !w.pend && (w.state === 'walk' || w.state === 'idle')).sort((a, b) => a.c - b.c);
    if (free.length < 2) return;
    const i = Math.floor(Math.random() * (free.length - 1)), a = free[i], b = free[i + 1];
    if (b.c - a.c > 260) return;
    const [q, r] = pick(chats), [x, y] = Math.random() < .5 ? [a, b] : [b, a];
    const third = ws.filter(o => o !== x && o !== y);
    talk(x, q.replace('{otro3}', third.length ? pick(third).name : y.name), y.name);
    y.pend = { t: 85, txt: r.replace('{otro}', x.name) };
    if (x.state === 'walk') setState(x, 'idle');
    if (y.state === 'walk') setState(y, 'idle');
    x.dir = x.c < y.c ? 1 : -1; y.dir = -x.dir;
  }

  function loop(g) {
    if (g !== gen) return;
    if (!root || !root.isConnected) { running = false; return; }
    const W = stage.clientWidth;
    ws.forEach(w => step(w, W));
    if (visible) { collide(); chat(); }
    else if (ws.every(w => w.c < -rpx(w.s) - 20 || w.c > W + rpx(w.s) + 20)) { document.documentElement.classList.remove('munecos-on'); running = false; return; }
    requestAnimationFrame(() => loop(g));
  }
  function start() { if (!running && !reduce) { running = true; const g = gen; requestAnimationFrame(() => loop(g)); } }

  function spread() {
    const W = stage.clientWidth, n = ws.length;
    return ws.map((w, i) => Math.max(rpx(w.s), Math.min(W - rpx(w.s), (i + .5) * W / Math.max(n, 1))));
  }
  function enterAll() {
    const W = stage.clientWidth, goals = spread();
    ws.forEach((w, i) => {
      if (reduce) { w.c = goals[i]; w.state = 'walk'; render(w); return; }
      const left = i % 2 === 0;
      w.c = left ? -rpx(w.s) - 30 - i * 40 : W + rpx(w.s) + 30 + i * 40;
      w.dir = left ? 1 : -1; w.dirS = w.dir; w.goal = goals[i]; w.ang = 0; w.y = 0;
      setState(w, 'enter');
      if (Math.random() < .35) w.pend = { t: 60 + i * 20, txt: pick(J.enter) };
    });
  }
  function leaveAll() {
    const W = stage.clientWidth;
    ws.forEach(w => { w.dir = w.c < W / 2 ? -1 : 1; w.pend = null; setState(w, 'leave'); w.y = 0; if (Math.random() < .3) talk(w, pick(J.leave)); });
  }

  function setVisible(v, animate, save = true) {
    visible = v;
    btn.setAttribute('aria-pressed', String(v));
    const label = v ? 'Ocultar muñecos' : 'Mostrar muñecos';
    btn.setAttribute('aria-label', label); btn.title = label;
    if (save) try { localStorage.setItem(KEY, v ? '1' : '0'); } catch { /* sin almacenamiento */ }
    if (v) {
      document.documentElement.classList.add('munecos-on');
      fitScale();
      if (animate) enterAll(); else ws.forEach((w, i) => { w.c = spread()[i]; render(w); });
      start();
    } else if (animate && !reduce && ws.length) { leaveAll(); start(); }
    else document.documentElement.classList.remove('munecos-on');
  }

  function sync(data) {
    me = data.me;
    let people = data.people || [];
    if (people.length > MAX_PEOPLE) {
      const mine = people.find(p => p.id === me);
      people = people.filter(p => p.id !== me).sort((a, b) => b.orders - a.orders).slice(0, MAX_PEOPLE - (mine ? 1 : 0));
      if (mine) people.push(mine);
    }
    const W = stage.clientWidth, ids = new Set(people.map(p => p.id));
    ws = ws.filter(w => { if (ids.has(w.id)) return true; w.el.remove(); return false; });
    for (const p of [...people].sort((a, b) => a.id - b.id)) {
      let w = ws.find(o => o.id === p.id);
      if (!w) {
        const left = Math.random() < .5;
        w = mk(p, left ? -60 : W + 60, left ? 1 : -1);
        ws.push(w);
        if (visible && !reduce) { w.goal = rpx(w.s) + Math.random() * Math.max(1, W - 2 * rpx(w.s)); setState(w, 'enter'); } else w.c = Math.max(rpx(w.s), Math.min(W - rpx(w.s), Math.random() * W));
        continue;
      }
      if (w.name !== p.name) { w.name = p.name; w.tag.textContent = p.name; }
      if (p.orders !== w.orders) {
        const old = w.s; w.orders = p.orders;
        if (stageOf(p.orders) !== old) {
          rebuild(w);
          if (!reduce && visible) {
            w.inf.animate([{ transform: `scale(${RX(old) / RX(w.s)},${RY(old) / RY(w.s)})` }, { transform: 'scale(1,1)' }], { duration: 650, easing: 'cubic-bezier(.3,1.7,.5,1)' });
            w.jv += 4; dust(w, 4);
            talk(w, w.s >= 8 && old < 8 ? pick(J.planet) : w.s > old ? pick(J.up) : '¡Me desinflé!');
          }
        } else if (visible) { w.jv += 3; w.land = 8; }
      }
    }
    fitScale();
    if (!running && visible) ws.forEach(render);
  }

  async function refresh() {
    if (!root || !root.isConnected) return;
    lastFetch = Date.now();
    try {
      const res = await fetch(root.dataset.src, { headers: { Accept: 'application/json' }, credentials: 'same-origin' });
      if (!res.ok || !(res.headers.get('Content-Type') || '').includes('application/json')) return;
      sync(await res.json());
      paintHead();
      if (!running && visible) start();
    } catch { /* sin conexión: quedan como están */ }
  }
  function soon() { clearTimeout(refreshTimer); refreshTimer = setTimeout(refresh, 400); }

  // El botón es la cabeza del muñeco propio: se asoma por la esquina un rato y vuelve a esconderse.
  let peekTimer = 0;
  function peek(ms) {
    if (!btn || document.hidden) return;
    btn.classList.add('is-peek');
    btn.classList.toggle('is-peek-r', Math.random() < .5);
    clearTimeout(peekTimer);
    peekTimer = setTimeout(() => btn && btn.classList.remove('is-peek', 'is-peek-r'), ms);
  }
  function paintHead() {
    const mine = ws.find(w => w.id === me);
    if (btn && mine) btn.style.setProperty('--c', mine.color);
  }

  function setup() {
    const el = document.getElementById('munecos');
    if (!el || el.dataset.ready) return;
    el.dataset.ready = '1';
    root = el; stage = el.querySelector('.munecos-stage'); btn = el.querySelector('.munecos-toggle');
    me = Number(el.dataset.me) || 0; ws = []; running = false; gen++;
    document.documentElement.classList.add('has-munecos');
    btn.hidden = false;
    btn.addEventListener('click', () => { setVisible(!visible, true); peek(1600); });
    setTimeout(() => peek(3500), 1200);
    let stored = null;
    try { stored = localStorage.getItem(KEY); } catch { /* sin almacenamiento */ }
    refresh().then(() => setVisible(stored === '1', stored === '1', false));
  }
  function teardown() {
    if (root && !root.isConnected) { root = null; ws = []; document.documentElement.classList.remove('has-munecos', 'munecos-on'); }
  }

  document.addEventListener('htmx:afterSettle', () => { teardown(); setup(); if (root) soon(); });
  document.addEventListener('visibilitychange', () => { if (!document.hidden && root && Date.now() - lastFetch > 15000) refresh(); });
  setInterval(() => { if (!document.hidden && root) refresh(); }, 60000);
  setInterval(() => { if (root && Math.random() < .4) peek(3000); }, 45000);
  window.addEventListener('resize', () => { if (root && visible) fitScale(); });
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', setup); else setup();
})();
