// The pictures of the landing page. Each one reacts to the keys next to it.
const $ = (id) => document.getElementById(id);
const all = (selector, root = document) => [...root.querySelectorAll(selector)];
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const press = (keys, on) => keys.forEach((key) => key.setAttribute('aria-pressed', String(key === on)));

/** Runs once, when most of the element is on screen. */
const whenSeen = (element, run) => {
  const watch = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) return;
    watch.disconnect();
    run();
  }, { threshold: 0.35 });
  watch.observe(element);
};

// 1. The stack: the parts come apart, change, and land on the chosen agent.
const LAYER = 77, APART = 52;
const stack = $('stack'), agents = all('[data-agent]');
const place = (names, apart) => {
  let k = 0;
  for (const layer of all('.layer', stack)) {
    const on = names.includes(layer.dataset.layer);
    layer.toggleAttribute('data-off', !on);
    layer.style.transform = `translateY(${-(k * LAYER + (apart ? (k + 1) * APART : 0) + (on ? 0 : 90))}px)`;
    if (on) k++;
  }
};
let turn = 0;
const choose = async (key) => {
  const mine = ++turn;
  press(agents, key);
  $('stack-say').textContent = key.dataset.say;
  const names = key.dataset.layers.split(' ');
  place(all('.layer:not([data-off])', stack).map((l) => l.dataset.layer), true);
  await wait(380);
  if (mine !== turn) return;
  $('stack-name').textContent = key.dataset.agent;
  place(names, true);
  await wait(320);
  if (mine === turn) place(names, false);
};
agents.forEach((key) => key.addEventListener('click', () => choose(key)));
place(agents[0].dataset.layers.split(' '), true);
whenSeen(stack, async () => {
  const mine = turn;
  await wait(900);
  if (mine === turn) place(agents[0].dataset.layers.split(' '), false);
});

// The terminal types each session once, then waits. A key plays that one again.
const tapes = all('.tape'), tabs = all('[data-tape]');
const still = matchMedia('(prefers-reduced-motion: reduce)');
let reel = 0;
const play = async (index) => {
  const mine = ++reel, tape = tapes[index], lines = all('p:not(.where)', tape);
  press(tabs, tabs[index]);
  tapes.forEach((t) => t.toggleAttribute('data-on', t === tape));
  if (still.matches) return true;
  all('p[data-wait]').forEach((line) => line.removeAttribute('data-wait'));
  lines.forEach((line) => line.setAttribute('data-wait', ''));
  for (const line of lines) {
    const keyed = line.querySelector('[data-keys]');
    line.removeAttribute('data-wait');
    if (!keyed) { await wait(Number(line.dataset.pause || 90)); if (mine !== reel) return false; continue; }
    // The words are only covered up while they are typed, so a stopped tape is never left half written.
    const words = keyed.dataset.keys;
    line.classList.add('caret');
    keyed.textContent = '';
    await wait(line.classList.contains('ask-line') ? 1500 : 500);
    for (let n = 1; n <= words.length && mine === reel; n++) { keyed.textContent = words.slice(0, n); await wait(45); }
    keyed.textContent = words;
    if (mine === reel) await wait(350);
    line.classList.remove('caret');
    if (mine !== reel) return false;
  }
  return true;
};
let chosen = false;
tabs.forEach((tab, i) => tab.addEventListener('click', () => { chosen = true; play(i); }));
whenSeen($('terminal'), async () => {
  for (let i = 0; i < tapes.length && !chosen; i++) {
    if (!(await play(i)) || i === tapes.length - 1) return;
    await wait(2200);
  }
});

// 2. The city: a name lights its tower, and a tower its name.
const names = all('[data-tower]'), towers = all('.tower', $('city'));
const light = (name) => {
  press(names, name);
  towers.forEach((t) => t.toggleAttribute('data-lit', t.dataset.n === name.dataset.tower));
  $('city-name').textContent = name.textContent;
  $('city-what').textContent = name.dataset.what;
};
names.forEach((name) => {
  name.addEventListener('click', () => light(name));
  name.addEventListener('pointerenter', (e) => e.pointerType === 'mouse' && light(name));
});
towers.forEach((t) => t.addEventListener('pointerenter', () => light(names[t.dataset.n])));
whenSeen($('city'), () => $('city').toggleAttribute('data-on', true));

// 3. The session: its parts stand on the settings, then leave.
const run = $('run'), floor = $('floor');
const session = (on) => {
  run.setAttribute('aria-pressed', String(on));
  floor.toggleAttribute('data-on', on);
};
session(false);
let ran = false;
run.addEventListener('click', () => { ran = true; session(run.getAttribute('aria-pressed') !== 'true'); });
whenSeen(floor, () => ran || session(true));

// 4. The gate.
const gates = all('[data-gate]'), gate = $('gate');
let asked = 0;
gates.forEach((key) => key.addEventListener('click', async () => {
  const mine = ++asked, to = key.dataset.gate;
  press(gates, key);
  $('gate-notes').dataset.state = to;
  // A change only means something after a yes, so let them in first.
  if (to === '2' && gate.dataset.state !== '1') { gate.dataset.state = '1'; await wait(1100); }
  if (mine === asked) gate.dataset.state = to;
}));

// 5. The audit.
const pile = $('pile');
const scan = async () => { pile.removeAttribute('data-on'); await wait(500); pile.setAttribute('data-on', ''); };
$('scan').addEventListener('click', scan);
whenSeen(pile, scan);

// 6. Copy the command.
$('copy').addEventListener('click', async ({ currentTarget: button }) => {
  const label = button.querySelector('b');
  try { await navigator.clipboard.writeText(button.dataset.copy); label.textContent = 'Copied'; } catch { label.textContent = 'Select and copy'; }
  await wait(1600);
  label.textContent = 'Copy';
});
