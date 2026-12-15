import { getStatus, startScan, getSettings, putSettings, testTMDBKey, toast } from '../api.js';
import * as fmt from '../format.js';
import { invalidate } from '../library-cache.js';
import { h, cell, group } from './ui.js';

export function render(section) {
  const statusBox = h('div', { class: 'content' });
  const server = serverBlock(() => poll());
  section.append(h('header', { class: 'topbar' }, h('h1', { text: 'Settings' })), server.el, statusBox);

  let timer = null;
  let visible = true;
  let wasScanning = false;

  async function poll() {
    clearTimeout(timer);
    let s = null;
    try { s = await getStatus({ quiet: wasScanning }); } catch { /* toasted */ }
    if (!visible) return;
    statusBox.replaceChildren(...statusView(s, rescan).flat().filter(Boolean));
    // A finished scan can change every list; make Library/Posters recheck.
    if (wasScanning && s && !s.scanning) invalidate();
    wasScanning = !!s?.scanning;
    if (s?.scanning) timer = setTimeout(poll, 2000);
  }

  async function rescan(btn) {
    btn.disabled = true;
    try {
      await startScan();
      wasScanning = true;
      toast('Scan started.');
    } catch { /* toasted */ }
    poll();
  }

  poll();
  return {
    show() { visible = true; server.load(); poll(); },
    hide() { visible = false; clearTimeout(timer); },
    destroy() { visible = false; clearTimeout(timer); },
  };
}

function statusView(s, rescan) {
  if (!s) {
    return [h('div', { class: 'banner', text: "Couldn't load the server status." }),
      h('button', { type: 'button', class: 'btn', text: 'Retry', onclick: () => location.reload() })];
  }
  const probe = s.probe?.total ? `${fmt.count(s.probe.done)} of ${fmt.count(s.probe.total)} probed` : null;
  const btn = h('button', { type: 'button', class: 'btn', disabled: s.scanning, text: s.scanning ? 'Scanning…' : 'Rescan Now' });
  btn.addEventListener('click', () => rescan(btn));
  return [
    group('Library', [
      cell('Status', s.scanning ? `Scanning${probe ? ` · ${probe}` : '…'}` : 'Idle'),
      s.scanning && s.probe?.total ? h('div', { class: 'cell' }, h('div', { class: 'progress', style: 'flex:1' },
        h('div', { style: `width:${Math.min(100, (100 * (s.probe.done || 0)) / s.probe.total).toFixed(1)}%` }))) : null,
      cell('Movies', fmt.count(s.movieCount)),
      cell('Video files', fmt.count(s.fileCount)),
      s.unmatchedCount
        ? h('a', { class: 'cell', href: '#/unmatched' }, h('span', { class: 'label', text: 'Unmatched files' }), h('span', { class: 'value chev', text: fmt.count(s.unmatchedCount) }))
        : cell('Unmatched files', '0'),
      cell('Last scan', s.lastScanAt ? fmt.relative(s.lastScanAt) : 'Never'),
      s.lastError ? h('div', { class: 'cell stack' }, h('span', { class: 'label', text: 'Last scan failed' }), h('div', { class: 'error-text small', text: s.lastError })) : null,
      cell('IMDb ratings', s.imdbUpdatedAt ? `Updated ${fmt.relative(s.imdbUpdatedAt)}` : 'Not downloaded yet'),
      cell('Library root', s.libraryRoot ? h('span', { class: 'value mono', text: s.libraryRoot }) : null),
    ], s.tmdbConfigured === false ? 'No TMDB key is set, so only {tmdb-N}-tagged files are matched and nothing gets metadata or ratings.' : null),
    btn,
    group('About', [
      cell('Version', s.version || 'dev'),
      h('a', { class: 'cell', href: 'https://www.themoviedb.org', target: '_blank', rel: 'noopener' }, h('span', { class: 'label', text: 'Metadata and artwork from TMDB' })),
    ]),
  ];
}

const INTERVALS = [['1h', '1 hour'], ['6h', '6 hours'], ['12h', '12 hours'], ['24h', '24 hours'], ['48h', '48 hours'], ['168h', '7 days']];
const IMDB_REFRESH = [['24h', 'Daily'], ['168h', 'Weekly'], ['720h', 'Every 30 days'], ['2160h', 'Every 90 days']];

function selectField(id, label, options) {
  const select = h('select', { id, class: 'select' });
  const set = value => {
    const opts = options.some(([v]) => v === value) ? options : [...options, [value, value]];
    select.replaceChildren(...opts.map(([v, text]) => h('option', { value: v, text })));
    select.value = value;
  };
  return { select, set, row: h('div', { class: 'cell' }, h('label', { class: 'label', for: id, text: label }), select) };
}

// Server-side settings: stored in the server's database, shared by every
// browser. The key is write-only; the server only ever reports its last 4.
function serverBlock(onSaved) {
  const keyInput = h('input', { id: 'tmdb-key', type: 'password', autocomplete: 'off', autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false', placeholder: 'v3 key or v4 token' });
  const reveal = h('button', { type: 'button', class: 'icon-btn', text: 'Show', 'aria-label': 'Show key' });
  reveal.addEventListener('click', () => {
    const hidden = keyInput.type === 'password';
    keyInput.type = hidden ? 'text' : 'password';
    reveal.textContent = hidden ? 'Hide' : 'Show';
    reveal.setAttribute('aria-label', hidden ? 'Hide key' : 'Show key');
  });
  const stored = h('span', { class: 'value' });
  const result = h('p', { class: 'small', role: 'status' });
  const testBtn = h('button', { type: 'button', class: 'btn', text: 'Test' });
  const saveKeyBtn = h('button', { type: 'button', class: 'btn', text: 'Save Key' });
  const clearBtn = h('button', { type: 'button', class: 'btn', text: 'Remove Key' });

  const interval = selectField('scan-interval', 'Rescan every', INTERVALS);
  const workers = selectField('probe-workers', 'ffprobe workers', [1, 2, 3, 4, 5, 6, 7, 8].map(n => [String(n), String(n)]));
  const imdb = selectField('imdb-refresh', 'IMDb ratings', IMDB_REFRESH);
  const saveScanBtn = h('button', { type: 'button', class: 'btn', text: 'Save' });
  const scanResult = h('p', { class: 'small', role: 'status' });

  const say = (el, text, ok) => { el.textContent = text; el.className = `small ${ok ? 'ok-text' : 'error-text'}`; };

  function show(s) {
    stored.textContent = s.tmdbKeySet ? `Saved (${s.tmdbKeyHint})` : 'Not set';
    clearBtn.hidden = !s.tmdbKeySet;
    interval.set(s.scanInterval);
    workers.set(String(s.probeConcurrency));
    imdb.set(s.imdbRefresh);
  }

  async function load() {
    try { show(await getSettings({ quiet: true })); } catch { stored.textContent = "Couldn't load"; }
  }

  async function busy(btns, fn) {
    btns.forEach(b => { b.disabled = true; });
    try { await fn(); } catch { /* toasted */ } finally { btns.forEach(b => { b.disabled = false; }); }
  }
  const keyBtns = [testBtn, saveKeyBtn, clearBtn];

  testBtn.addEventListener('click', () => busy(keyBtns, async () => {
    result.textContent = 'Testing…';
    result.className = 'small muted';
    const r = await testTMDBKey(keyInput.value.trim());
    say(result, r.ok ? (keyInput.value.trim() ? 'TMDB accepted this key.' : 'TMDB accepted the saved key.') : r.error, r.ok);
  }));
  saveKeyBtn.addEventListener('click', () => busy(keyBtns, async () => {
    const key = keyInput.value.trim();
    if (!key) { say(result, 'Enter a key first.', false); return; }
    const before = stored.textContent;
    const s = await putSettings({ tmdbApiKey: key });
    keyInput.value = '';
    show(s);
    say(result, before === 'Not set' ? 'Saved. A scan has started to match the library.' : 'Saved.', true);
    onSaved();
  }));
  clearBtn.addEventListener('click', () => busy(keyBtns, async () => {
    if (!confirm('Remove the TMDB key? Title search and metadata stop until a new key is saved.')) return;
    show(await putSettings({ tmdbApiKey: '' }));
    say(result, 'Key removed.', true);
    onSaved();
  }));
  saveScanBtn.addEventListener('click', () => busy([saveScanBtn], async () => {
    show(await putSettings({ scanInterval: interval.select.value, probeConcurrency: Number(workers.select.value), imdbRefresh: imdb.select.value }));
    say(scanResult, 'Saved.', true);
  }));

  load();
  return {
    load,
    el: h('div', { class: 'content' },
      group('TMDB', [
        h('div', { class: 'cell' }, h('span', { class: 'label', text: 'API key' }), stored),
        h('div', { class: 'field' }, h('label', { for: keyInput.id, text: 'New key' }), keyInput, reveal),
        h('div', { class: 'cell stack' }, h('div', { class: 'btn-row' }, testBtn, saveKeyBtn, clearBtn), result),
      ], 'Matching, metadata and ratings need a TMDB key (themoviedb.org → Settings → API). It is stored in the server’s database; Test with an empty field checks the saved key.'),
      group('Scanning', [interval.row, workers.row, imdb.row,
        h('div', { class: 'cell stack' }, h('div', { class: 'btn-row' }, saveScanBtn), scanResult)],
      'Changes apply from the next scan. Keep ffprobe workers low on NAS CPUs and spinning disks.')),
  };
}
