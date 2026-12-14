import { getStatus, getMovies, startScan, toast } from '../api.js';
import * as fmt from '../format.js';
import { PLAYERS, isConfigured, playerURL, displayPlayerURL, displayStreamURL } from '../playback.js';
import { invalidate } from './filters.js';
import { h, cell, group } from './ui.js';

const PB_KEYS = { player: 'ms.player', baseURL: 'ms.smbBase', username: 'ms.smbUser', password: 'ms.smbPass' };

export function loadPlayback() {
  const get = k => { try { return localStorage.getItem(k) ?? ''; } catch { return ''; } };
  const s = Object.fromEntries(Object.entries(PB_KEYS).map(([k, key]) => [k, get(key)]));
  if (!PLAYERS[s.player]) s.player = 'vlc';
  return s;
}

function savePlayback(field, value) {
  try { localStorage.setItem(PB_KEYS[field], value); } catch { toast("Couldn't save the setting (storage is blocked).", { error: true }); }
}

export function render(section) {
  const statusBox = h('div', { class: 'content' });
  section.append(h('header', { class: 'topbar' }, h('h1', { text: 'Settings' })), playbackBlock(), statusBox);

  let timer = null;
  let visible = true;
  let wasScanning = false;

  async function poll() {
    clearTimeout(timer);
    let s = null;
    try { s = await getStatus({ quiet: wasScanning }); } catch { /* toasted */ }
    if (!visible) return;
    statusBox.replaceChildren(...statusView(s, rescan).flat().filter(Boolean));
    // A finished scan can change every list; make Library/Posters refetch.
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
    show() { visible = true; poll(); },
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
    ], s.tmdbConfigured === false ? 'TMDB_API_KEY is not set on the server, so nothing gets matched or rated.' : null),
    btn,
    group('About', [
      cell('Version', s.version || 'dev'),
      h('a', { class: 'cell', href: 'https://www.themoviedb.org', target: '_blank', rel: 'noopener' }, h('span', { class: 'label', text: 'Metadata and artwork from TMDB' })),
    ]),
  ];
}

function playbackBlock() {
  const pb = loadPlayback();
  const testBox = h('div');

  const players = Object.entries(PLAYERS).map(([value, p]) => h('button', {
    type: 'button', text: p.name, dataset: { value }, 'aria-pressed': String(value === pb.player),
    onclick: () => {
      savePlayback('player', value);
      for (const b of players) b.setAttribute('aria-pressed', String(b.dataset.value === value));
      refreshTest();
    },
  }));

  const field = (key, label, attrs) => {
    const input = h('input', { id: `pb-${key}`, value: pb[key], autocomplete: 'off', autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false', ...attrs });
    input.addEventListener('input', () => { savePlayback(key, input.value); refreshTest(); });
    return { input, row: h('div', { class: 'field' }, h('label', { for: input.id, text: label }), input) };
  };
  const base = field('baseURL', 'SMB share', { type: 'url', placeholder: 'smb://nas/Media/movies', inputmode: 'url' });
  const user = field('username', 'Username', { type: 'text', placeholder: 'Optional', autocomplete: 'username' });
  const pass = field('password', 'Password', { type: 'password', placeholder: 'Required for most shares', autocomplete: 'current-password' });
  const reveal = h('button', { type: 'button', class: 'icon-btn', text: 'Show', 'aria-label': 'Show password' });
  reveal.addEventListener('click', () => {
    const hidden = pass.input.type === 'password';
    pass.input.type = hidden ? 'text' : 'password';
    reveal.textContent = hidden ? 'Hide' : 'Show';
    reveal.setAttribute('aria-label', hidden ? 'Hide password' : 'Show password');
  });
  pass.row.append(reveal);

  // The first movie's first file, fetched once, for the sample link.
  let sample;
  async function sampleFile() {
    if (sample !== undefined) return sample;
    try {
      const [first] = (await getMovies({ sort: 'title' }, { quiet: true })) ?? [];
      sample = first?.firstRelPath ?? null;
    } catch {
      sample = null;
    }
    return sample;
  }

  async function refreshTest() {
    const s = loadPlayback();
    if (!isConfigured(s)) {
      testBox.replaceChildren(h('p', { class: 'small muted', text: 'Enter the share as smb://host/share, plus any subfolder the library lives in.' }));
      return;
    }
    const rel = await sampleFile();
    if (!rel) {
      testBox.replaceChildren(h('p', { class: 'small muted', text: 'No movie to build a sample link from yet.' }));
      return;
    }
    const now = loadPlayback();
    testBox.replaceChildren(
      h('p', { class: 'small muted', text: 'Stream URL' }), h('p', { class: 'mono', text: displayStreamURL(now, rel) }),
      h('p', { class: 'small muted', text: `${PLAYERS[now.player].name} link` }), h('p', { class: 'mono', text: displayPlayerURL(now, rel) }),
      h('a', { class: 'btn', href: playerURL(now, rel), text: `Test in ${PLAYERS[now.player].name}` }));
  }
  refreshTest();

  return h('div', { class: 'content' },
    group('Playback', [
      h('div', { class: 'cell' }, h('span', { class: 'label', text: 'Player' }), h('div', { class: 'segmented', role: 'group', 'aria-label': 'Player' }, players)),
      base.row, user.row, pass.row,
    ]),
    h('div', { class: 'notes' },
      h('p', { text: 'Files stream straight from the share to the player, at home or over Tailscale (use the tailnet name or 100.x address as the host; IPv6 works too). The library root on the server maps to this share path.' }),
      h('p', { text: 'The password travels inside the link handed to the player, and VLC keeps played links in its history. These settings stay in this browser only.' })),
    group('Test link', [h('div', { class: 'cell stack' }, testBox)]));
}
