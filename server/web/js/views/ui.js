// Tiny DOM helpers shared by the views. Everything is built with
// createElement/textContent so no server string is ever parsed as HTML.

export function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k === 'dataset') Object.assign(el.dataset, v);
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? '' : v);
    }
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const c of children) {
    if (c == null || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.append(c instanceof Node ? c : String(c));
  }
}

export const TYPES = ['4K UHD Remux', '1080p Blu-ray Remux', '4K Encode', '1080p Encode', '720p Encode', 'SD'];

const TYPE_COLOR = {
  '4K UHD Remux': 'orange', '1080p Blu-ray Remux': 'blue', '4K Encode': 'red',
  '1080p Encode': 'teal', '720p Encode': 'green', SD: 'brown',
};
const TYPE_SHORT = {
  '4K UHD Remux': '4K Remux', '1080p Blu-ray Remux': '1080p Remux', '4K Encode': '4K',
  '1080p Encode': '1080p', '720p Encode': '720p',
};
export const typeColor = t => TYPE_COLOR[t] ?? 'gray';
export const shortType = t => TYPE_SHORT[t] ?? t;
export const isRealType = t => !!t && t !== 'Unknown';

export const chip = (text, color = 'gray', solid = false, drop = null) =>
  h('span', { class: `chip c-${color}${solid ? ' solid' : ''}`, text, dataset: drop ? { drop } : null });

export const typeChip = (type, short = false) => chip(short ? shortType(type) : type, typeColor(type), true);

export const imageURL = (path, size) => (path ? `https://image.tmdb.org/t/p/${size}${path}` : null);

// Placeholder box with a lazily loaded TMDB image on top; a failed load
// just leaves the placeholder (see the capture-phase error handler in app.js).
// Displayed images are plain no-CORS loads. Only the detail page's ambient
// sampler uses corsImage, at sizes nothing else requests: iOS serves a CORS
// request from an earlier no-CORS cache entry and then rejects it, which left
// every list thumbnail blank once the sampler started asking for them in CORS mode.
// `preview` names a smaller, likely cached rendition shown at once underneath.
// `sync` decodes on paint, so a repaint can never show the image blank.
export function poster(path, size, cls = '', { bare = false, observe = false, preview = null, sync = false } = {}) {
  const box = h('div', { class: `ph ${cls}${bare ? ' bare' : ''}`, 'aria-hidden': 'true' });
  const url = imageURL(path, size);
  if (!url) return box;
  if (preview) box.append(h('img', { class: 'preview', src: imageURL(path, preview), alt: '', decoding: sync ? 'sync' : null }));
  if (observe && 'IntersectionObserver' in window) {
    const img = h('img', { alt: '', decoding: 'async', onload, dataset: { src: url } });
    box.append(img);
    deferred.observe(img);
  } else {
    box.append(h('img', { src: url, alt: '', decoding: sync ? 'sync' : 'async', loading: 'lazy', onload }));
  }
  return box;
}

// WebKit never fires native lazy loading for an <img> inside a
// `content-visibility: auto` subtree (the list rows), so those thumbs are
// started by hand once their box nears the viewport.
const deferred = 'IntersectionObserver' in window
  ? new IntersectionObserver(entries => {
      for (const e of entries) {
        if (!e.isIntersecting) continue;
        e.target.src = e.target.dataset.src;
        deferred.unobserve(e.target);
      }
    }, { rootMargin: '300px 0px' })
  : null;

// crossorigin goes before src so the first fetch is already CORS.
// Fades in only once decoded: iOS fires load before a large image is
// decodable, so the fade would run on nothing and the art pop in mid-way.
export function reveal(img, cls = 'loaded', target = img) {
  const show = () => target.classList.add(cls);
  img.decode ? img.decode().then(show, show) : show();
}
const onload = e => reveal(e.target);

export const corsImage = (src, attrs) => h('img', { crossorigin: 'anonymous', ...(src ? { src } : {}), alt: '', decoding: 'async', ...attrs });

export function ratingBadge(r) {
  return r == null ? null : h('span', { class: 'rating', text: Number(r).toFixed(1), 'aria-label': `IMDb ${Number(r).toFixed(1)}` });
}

// Quality first and solid; then only flags that add information. DV alone
// when both are present (DV implies an HDR base layer on practically every disc).
// data-drop ranks what a narrow list row hides first (higher goes sooner).
export function summaryChips(m, { short = true } = {}) {
  const out = [];
  if (isRealType(m.bestType)) out.push(typeChip(m.bestType, short));
  if (m.qualityVariantCount > 1) out.push(chip(`+${m.qualityVariantCount - 1}`, 'gray', false, 1));
  if (m.dolbyVision) out.push(chip('DV', 'purple', false, 1));
  else for (const f of m.hdrFormats ?? []) out.push(chip(f, 'orange', false, 1));
  if (m.edition) out.push(chip(m.edition, 'indigo', false, 3));
  if (m.isMultiPart) out.push(chip(m.partCount > 1 ? `${m.partCount} parts` : 'Multi-part', 'pink', false, 2));
  return out;
}

export function cell(label, value, { stack = false, cls = '' } = {}) {
  if (value == null || value === '') return null;
  return h('div', { class: `cell${stack ? ' stack' : ''} ${cls}` }, h('span', { class: 'label', text: label }),
    value instanceof Node ? value : h('span', { class: 'value', text: String(value) }));
}

export function group(title, rows, foot) {
  const items = rows.flat().filter(Boolean);
  if (!items.length) return null;
  return [
    title ? h('h2', { class: 'group-title', text: title }) : null,
    h('div', { class: 'group' }, items),
    foot ? h('p', { class: 'group-foot', text: foot }) : null,
  ];
}

export function emptyState(title, message, action) {
  return h('div', { class: 'empty' }, h('h2', { text: title }), message ? h('p', { text: message }) : null, action);
}

export const loading = () => h('div', { class: 'empty' }, h('div', { class: 'spinner', role: 'progressbar', 'aria-label': 'Loading' }));

// Appends items a slice per animation frame so a few thousand rows never
// block the first paint. Resolves when done; a newer call on the same
// container cancels the older one.
const jobs = new WeakMap();
export function renderChunks(container, items, make, chunk = 150) {
  const token = {};
  jobs.set(container, token);
  return new Promise(resolve => {
    let i = 0;
    const step = () => {
      if (jobs.get(container) !== token) return resolve(false);
      const frag = document.createDocumentFragment();
      for (const end = Math.min(i + chunk, items.length); i < end; i++) frag.append(make(items[i]));
      container.append(frag);
      if (i < items.length) requestAnimationFrame(step);
      else resolve(true);
    };
    step();
  });
}

// Makes `container`'s children exactly `items`' nodes, in order. Nodes are
// kept per id and reused, so a filter change mostly moves or detaches
// existing nodes; at most `chunk` new ones are built per animation frame
// so a few thousand never block the first paint. Shares renderChunks'
// cancellation: a newer call on the same container wins.
export function keyedList(make, chunk = 150) {
  const nodes = new Map();
  return (container, items) => {
    const token = {};
    jobs.set(container, token);
    const want = items.map(m => {
      const n = nodes.get(m.id);
      return n && n.item === m ? n.el : null;
    });
    const keep = new Set(want.filter(Boolean));
    for (const el of [...container.children]) if (!keep.has(el)) el.remove();
    return new Promise(resolve => {
      let i = 0;
      let cur = container.firstChild;
      const step = () => {
        if (jobs.get(container) !== token) return resolve(false);
        for (let built = 0; i < items.length && built < chunk; i++) {
          let el = want[i];
          if (!el) {
            el = make(items[i]);
            nodes.set(items[i].id, { item: items[i], el });
            built++;
          }
          if (el === cur) cur = cur.nextSibling;
          else container.insertBefore(el, cur);
        }
        if (i < items.length) requestAnimationFrame(step);
        else resolve(true);
      };
      step();
    });
  };
}
