import { getInsights } from '../api.js';
import * as fmt from '../format.js';
import { h, typeColor, emptyState, loading } from './ui.js';

const tile = (k, v) => h('div', { class: 'tile' }, h('div', { class: 'k', text: k }), h('div', { class: 'v', text: v }));

function bars(title, items, color) {
  const rows = (items ?? []).filter(b => b && b.count > 0);
  if (!rows.length) return null;
  const max = Math.max(...rows.map(b => b.count));
  return h('section', { class: 'card' }, h('h2', { text: title }),
    h('div', { class: 'bars', role: 'list' }, rows.map(b => [
      h('span', { class: 'bl', text: b.label ?? '—', title: b.label ?? '' }),
      h('span', { class: 'track', role: 'listitem', 'aria-label': `${b.label}: ${b.count}` },
        h('span', { class: `fill c-${color(b.label)}`, style: `width:${((100 * b.count) / max).toFixed(1)}%` }),
        h('span', { class: 'n', text: fmt.count(b.count) })),
    ])));
}

function view(d) {
  const w = d.watched ?? { watched: 0, total: 0 };
  const pct = w.total ? Math.round((100 * w.watched) / w.total) : 0;
  const total = (d.types ?? []).reduce((s, t) => s + (t.count || 0), 0) || w.total || 0;
  if (!total) return [emptyState('No Library Yet', 'Insights fill in after the first scan.')];
  return [
    h('div', { class: 'tiles' },
      tile('Movies', fmt.count(total)),
      tile('On disk', fmt.bytes(d.totalSize)),
      tile('HDR', fmt.count(d.hdrCount ?? 0)),
      tile('Dolby Vision', fmt.count(d.dolbyVisionCount ?? 0))),
    h('section', { class: 'card' }, h('h2', { text: 'Watch Progress' }),
      h('div', { class: 'progress', role: 'progressbar', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(pct) },
        h('div', { style: `width:${pct}%` })),
      h('div', { class: 'small muted', text: `${fmt.count(w.watched)} of ${fmt.count(w.total)} watched · ${pct}%` })),
    bars('Library by Quality', d.types, typeColor),
    bars('Movies by Decade', d.decades, () => 'blue'),
    bars('Top Genres', d.genres, () => 'indigo'),
    bars('IMDb Rating Distribution', d.imdbHistogram, () => 'orange'),
  ];
}

export function render(section) {
  const body = h('div', { class: 'content' }, loading());
  section.append(h('header', { class: 'topbar' }, h('h1', { text: 'Insights' })), body);
  async function load() {
    try {
      body.replaceChildren(...view(await getInsights() ?? {}).filter(Boolean));
    } catch {
      body.replaceChildren(emptyState("Couldn't Load Insights", null,
        h('button', { type: 'button', class: 'btn', text: 'Retry', onclick: load })));
    }
  }
  load();
  return { show: load };
}
