'use strict';

const $ = (id) => document.getElementById(id);
let state = null;
let selected = new Set();
let anchor = null;
let drawnTracks = '';
let seenNotice = 0;

async function api(path, body) {
  const options = body === undefined ? {} : {
    method: 'POST',
    headers: { 'X-Slem': '1', 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  };
  const res = await fetch('/api/' + path, options);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

// act runs an action, shows any error and refreshes the page.
async function act(path, body = {}) {
  try {
    return await api(path, body);
  } catch (err) {
    showNotice(err.message, true);
  } finally {
    await refresh();
  }
}

function showNotice(text, isError) {
  $('notice').textContent = text;
  $('notice').classList.toggle('error', isError);
}

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function options(select, values) {
  select.replaceChildren(...values.map(([value, label]) => {
    const o = el('option', label);
    o.value = value;
    return o;
  }));
}

function render() {
  const s = state;
  const game = $('game');
  if (!game.options.length) options(game, s.games.map((g) => [g.key, g.name]));
  if (document.activeElement !== game) game.value = s.settings.game;

  $('startStop').textContent = s.running ? 'Stop' : 'Start';
  $('status').textContent = !s.running ? 'Idle' : s.playing ? 'Playing' : 'Working';
  $('status').classList.toggle('on', s.running);
  $('playKey').textContent = `Play key: "${s.settings.playKey}"`;

  $('setup').hidden = s.devices.cableInstalled || s.settings.outputDevice !== '';
  // VB-Audio's installer offers to remove a cable that is already there.
  $('installCable2').hidden = s.devices.cableInstalled;
  const warnings = [...(s.devices.warnings || [])].filter((w) => $('setup').hidden || !w.startsWith('VB-CABLE is not'));
  if (s.cfgStale) warnings.push('Your tracks or keys changed. Type "exec slam" in the console again.');
  const box = $('warnings');
  if (box.textContent !== warnings.join('')) box.replaceChildren(...warnings.map((w) => el('div', w)));

  const key = JSON.stringify([s.tracks, s.loaded]);
  if (key !== drawnTracks) {
    drawnTracks = key;
    selected = new Set(s.tracks.map((t) => t.name).filter((n) => selected.has(n)));
    $('tracks').replaceChildren(...s.tracks.map(row));
    $('empty').hidden = s.tracks.length > 0;
    paintSelection();
  }

  const busy = s.busy;
  $('busy').textContent = busy ? busy.label + (busy.total ? ` ${busy.done}/${busy.total}` : '…') : '';
  const bar = $('progress');
  bar.hidden = !busy;
  if (busy && busy.total) {
    bar.max = busy.total;
    bar.value = busy.done;
  } else {
    bar.removeAttribute('value');
  }
  for (const id of ['import', 'youtube']) $(id).disabled = !!busy;

  if (s.notice.id > seenNotice) {
    seenNotice = s.notice.id;
    showNotice(s.notice.text, s.notice.error);
  }
  if (trim.open) drawWave();
}

function row(t) {
  const tr = el('tr');
  tr.dataset.name = t.name;
  tr.classList.toggle('loaded', t.name === state.loaded);
  tr.append(
    el('td', t.name === state.loaded ? 'Loaded' : ''),
    el('td', t.number, 'num'),
    el('td', t.name),
    el('td', t.hotkey || ''),
    el('td', t.volume + '%', 'num'),
    el('td', t.trimStart || t.trimEnd ? 'Yes' : ''),
    el('td', (t.tags || []).map((x) => `"${x}"`).join(', '), 'wrap'),
  );
  return tr;
}

function paintSelection() {
  for (const tr of $('tracks').children) tr.classList.toggle('selected', selected.has(tr.dataset.name));
}

async function refresh() {
  try {
    state = await api('state');
    render();
  } catch (err) {
    showNotice(err.message, true);
  }
}

async function poll() {
  await refresh();
  setTimeout(poll, state && state.preview.playing ? 60 : 250);
}

// ---------- selection and context menu ----------

$('tracks').addEventListener('click', (e) => {
  const tr = e.target.closest('tr');
  if (!tr) return;
  const name = tr.dataset.name;
  const names = state.tracks.map((t) => t.name);
  if (e.shiftKey && anchor && names.includes(anchor)) {
    const [a, b] = [names.indexOf(anchor), names.indexOf(name)].sort((x, y) => x - y);
    selected = new Set(names.slice(a, b + 1));
  } else if (e.ctrlKey || e.metaKey) {
    selected.has(name) ? selected.delete(name) : selected.add(name);
    anchor = name;
  } else {
    selected = new Set([name]);
    anchor = name;
  }
  paintSelection();
});

$('tracks').addEventListener('dblclick', (e) => {
  const tr = e.target.closest('tr');
  if (tr) act('load', { name: tr.dataset.name });
});

document.addEventListener('contextmenu', (e) => {
  if (e.target.matches('input')) return;
  e.preventDefault();
  if (!e.target.closest('main')) return;
  const tr = e.target.closest('tbody tr');
  if (tr && !selected.has(tr.dataset.name)) {
    selected = new Set([tr.dataset.name]);
    anchor = tr.dataset.name;
    paintSelection();
  }
  const menu = $('menu');
  for (const li of menu.children) {
    li.hidden = li.dataset.act !== 'refresh' && (selected.size === 0 || (li.hasAttribute('data-one') && selected.size > 1));
  }
  menu.hidden = false;
  menu.style.left = Math.min(e.clientX, innerWidth - menu.offsetWidth - 4) + 'px';
  menu.style.top = Math.min(e.clientY, innerHeight - menu.offsetHeight - 4) + 'px';
});

document.addEventListener('click', () => { $('menu').hidden = true; });
$('menu').addEventListener('click', (e) => {
  const li = e.target.closest('li');
  if (li) menuActions[li.dataset.act]();
});

// ask shows a small dialog and resolves to its value, or null if cancelled.
function ask({ title, text = '', input, select, range, ok = 'OK' }) {
  const d = $('ask');
  $('askTitle').textContent = title;
  $('askText').textContent = text;
  $('askOk').textContent = ok;
  $('askInput').hidden = input === undefined;
  $('askSelect').hidden = select === undefined;
  $('askRange').hidden = range === undefined;
  if (input !== undefined) $('askInput').value = input;
  if (select !== undefined) {
    options($('askSelect'), select.values);
    $('askSelect').value = select.value;
  }
  if (range !== undefined) $('range').value = $('rangeNumber').value = range;
  d.returnValue = '';
  d.showModal();
  if (input !== undefined) $('askInput').select();
  return new Promise((resolve) => {
    d.addEventListener('close', () => {
      if (d.returnValue !== 'ok') return resolve(null);
      if (input !== undefined) return resolve($('askInput').value);
      if (select !== undefined) return resolve($('askSelect').value);
      if (range !== undefined) return resolve(Number($('rangeNumber').value));
      resolve(true);
    }, { once: true });
  });
}

$('range').addEventListener('input', () => { $('rangeNumber').value = $('range').value; });
$('rangeNumber').addEventListener('input', () => { $('range').value = $('rangeNumber').value; });

const names = () => [...selected];
const track = (name) => state.tracks.find((t) => t.name === name);

const menuActions = {
  load: () => act('load', { name: names()[0] }),
  refresh: () => act('refresh'),
  reveal: () => act('reveal', { name: names()[0] }),
  unbind: () => act('hotkey', { names: names(), key: '' }),
  async bind() {
    const name = names()[0];
    const key = await ask({
      title: 'Set bind', text: `Key that loads ${name}:`,
      select: { values: state.keys.map((k) => [k, k]), value: track(name).hotkey || 'F1' },
    });
    if (key !== null) act('hotkey', { names: [name], key });
  },
  async volume() {
    const chosen = names();
    const volume = await ask({
      title: 'Set volume', text: '100 is unchanged. As in SLAM the scale is steep: 50 is very quiet and 150 is much louder.',
      range: track(chosen[0]).volume,
    });
    if (volume !== null) act('volume', { names: chosen, volume: Math.round(volume) });
  },
  async rename() {
    const from = names()[0];
    const to = await ask({ title: 'Rename', input: from });
    if (to === null || to === from) return;
    selected = new Set([to]);
    act('rename', { from, to });
  },
  async delete() {
    const chosen = names();
    if (!chosen.length) return;
    const yes = await ask({ title: 'Delete tracks?', text: `Are you sure you want to delete ${chosen.join(', ')}?`, ok: 'Delete' });
    if (yes) act('delete', { names: chosen });
  },
  trim: () => openTrim(names()[0]),
};

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') $('menu').hidden = true;
  if (document.querySelector('dialog[open]') || e.target.matches('input, select, button')) return;
  if (e.key === 'Delete') menuActions.delete();
  if (e.key === 'Enter' && selected.size === 1) menuActions.load();
});

// ---------- trim ----------

const trim = { open: false, name: '', seconds: 0, peaks: [], start: 0, end: 0, dragFrom: null };

async function openTrim(name) {
  let wf;
  try {
    wf = await api(`waveform?points=720&name=${encodeURIComponent(name)}`);
  } catch (err) {
    return showNotice(err.message, true);
  }
  const t = track(name);
  Object.assign(trim, { open: true, name, seconds: wf.seconds, peaks: wf.peaks, start: t.trimStart || 0, end: t.trimEnd || wf.seconds });
  $('trimTitle').textContent = 'Trim ' + name;
  syncTrim();
  $('trimDialog').showModal();
  drawWave();
}

function syncTrim() {
  $('trimStart').value = trim.start.toFixed(2);
  $('trimEnd').value = trim.end.toFixed(2);
  drawWave();
}

function drawWave() {
  const canvas = $('wave');
  const g = canvas.getContext('2d');
  const { width: w, height: h } = canvas;
  g.clearRect(0, 0, w, h);
  const x = (sec) => (sec / (trim.seconds || 1)) * w;
  g.fillStyle = '#3d4452';
  g.fillRect(x(trim.start), 0, x(trim.end) - x(trim.start), h);
  trim.peaks.forEach((p, i) => {
    const sec = (i / trim.peaks.length) * trim.seconds;
    g.fillStyle = sec >= trim.start && sec <= trim.end ? '#e8892b' : '#6b7079';
    const height = Math.max(1, p * h);
    g.fillRect(i * (w / trim.peaks.length), (h - height) / 2, 1, height);
  });
  if (state.preview.playing) {
    g.fillStyle = '#fff';
    g.fillRect(x(trim.start + state.preview.seconds), 0, 2, h);
  }
  $('trimPlay').textContent = state.preview.playing ? 'Stop' : 'Play';
}

function secondsAt(e) {
  const r = $('wave').getBoundingClientRect();
  return Math.min(Math.max((e.clientX - r.left) / r.width, 0), 1) * trim.seconds;
}

$('wave').addEventListener('pointerdown', (e) => {
  trim.dragFrom = secondsAt(e);
  $('wave').setPointerCapture(e.pointerId);
});
$('wave').addEventListener('pointermove', (e) => {
  if (trim.dragFrom === null) return;
  const at = secondsAt(e);
  if (Math.abs(at - trim.dragFrom) < 0.02) return;
  trim.start = Math.min(at, trim.dragFrom);
  trim.end = Math.max(at, trim.dragFrom);
  syncTrim();
});
$('wave').addEventListener('pointerup', () => { trim.dragFrom = null; });

for (const [id, field] of [['trimStart', 'start'], ['trimEnd', 'end']]) {
  $(id).addEventListener('change', () => {
    trim[field] = Math.min(Math.max(Number($(id).value) || 0, 0), trim.seconds);
    syncTrim();
  });
}
$('trimReset').addEventListener('click', () => {
  trim.start = 0;
  trim.end = trim.seconds;
  syncTrim();
});
$('trimPlay').addEventListener('click', () => {
  if (state.preview.playing) act('stopPreview');
  else act('preview', { name: trim.name, start: trim.start, end: trim.end });
});
$('trimDone').addEventListener('click', async () => {
  // A selection covering the whole track is the same as no trim.
  const whole = trim.end >= trim.seconds - 0.005;
  if (!whole && trim.end <= trim.start) return showNotice('The end must be after the start.', true);
  await act('trim', { name: trim.name, start: trim.start, end: whole ? 0 : trim.end });
  $('trimDialog').close();
});
$('trimCancel').addEventListener('click', () => $('trimDialog').close());
$('trimDialog').addEventListener('close', () => {
  trim.open = false;
  act('stopPreview');
});

// ---------- settings ----------

function openSettings() {
  const form = $('settingsForm');
  const s = state.settings;
  for (const select of form.querySelectorAll('[data-keys]')) options(select, state.keys.map((k) => [k, k]));
  const devices = (list, first, current) => {
    const values = [['', first], ...(list || []).map((d) => [d.name, d.name])];
    if (current && !values.some(([v]) => v === current)) values.push([current, current + ' (not connected)']);
    return values;
  };
  options(form.elements.outputDevice, devices(state.devices.playback, 'VB-CABLE (automatic)', s.outputDevice));
  options(form.elements.micDevice, devices(state.devices.capture, 'Windows default', s.micDevice));
  for (const field of form.elements) {
    if (!(field.name in s)) continue;
    if (field.type === 'checkbox') field.checked = s[field.name];
    else field.value = s[field.name];
  }
  $('settingsDialog').showModal();
}

$('settingsForm').addEventListener('submit', async (e) => {
  e.preventDefault();
  const s = { ...state.settings };
  for (const field of e.target.elements) {
    if (!(field.name in s)) continue;
    if (field.type === 'checkbox') s[field.name] = field.checked;
    else if (field.type === 'number') s[field.name] = Math.round(Number(field.value) || 0);
    else s[field.name] = field.value;
  }
  if (s.playKey === s.relayKey) return showNotice('The play key and relay key cannot be the same.', true);
  $('settingsDialog').close();
  act('settings', { settings: s });
});
$('settingsCancel').addEventListener('click', () => $('settingsDialog').close());
for (const button of document.querySelectorAll('[data-browse]')) {
  button.addEventListener('click', async () => {
    const field = $('settingsForm').elements[button.dataset.browse];
    const res = await act('pickFolder', { title: 'Select your ' + button.dataset.browse.replace('Dir', '') + ' folder' });
    if (res && res.path) field.value = res.path;
  });
}

// ---------- buttons ----------

const closeSettingsThen = (path) => () => { $('settingsDialog').close(); act(path); };

$('startStop').addEventListener('click', () => act(state.running ? 'stop' : 'start'));
$('game').addEventListener('change', () => {
  selected.clear();
  act('settings', { settings: { ...state.settings, game: $('game').value } });
  $('game').blur();
});
$('import').addEventListener('click', () => act('import'));
$('youtube').addEventListener('click', async () => {
  const text = state.youtubeReady ? 'Paste a YouTube link:'
    : 'Paste a YouTube link. The first time, SLEM downloads yt-dlp and Deno from GitHub (about 60 MB).';
  const url = await ask({ title: 'Import from YouTube', text, input: '', ok: 'Import' });
  if (url) act('youtube', { url });
});
$('settings').addEventListener('click', openSettings);
$('playKey').addEventListener('click', openSettings);
$('help').addEventListener('click', () => $('helpDialog').showModal());
$('installCable').addEventListener('click', () => act('installCable'));
$('installCable2').addEventListener('click', closeSettingsThen('installCable'));
$('testCable').addEventListener('click', closeSettingsThen('testCable'));
$('importSlam').addEventListener('click', closeSettingsThen('importSlam'));
$('updateYoutube').addEventListener('click', closeSettingsThen('youtubeUpdate'));
$('openData').addEventListener('click', () => act('openData'));
$('vbsite').addEventListener('click', () => act('openVBCable'));

// Files dropped outside the app's own handling must not replace the page.
for (const type of ['dragover', 'drop']) document.addEventListener(type, (e) => e.preventDefault());

api('info').then((info) => { $('version').textContent = 'Version ' + info.version; });
poll();
