// Hash router. Tab routes keep their DOM (and scroll position) between
// visits so returning from a detail page doesn't rebuild a long list; a view
// exposes `show()` to refresh itself when its data went stale meanwhile.
const sections = new Map();
const scrolls = new Map();
let current = null;
let visits = 0;

export function parse(hash = location.hash) {
  const parts = hash.replace(/^#\/?/, '').split('/').filter(Boolean).map(p => {
    try { return decodeURIComponent(p); } catch { return p; }
  });
  return { name: parts[0] || 'library', arg: parts.slice(1).join('/') || null };
}

export function start(main, routes, { fallback = 'library', persistent = [], onRoute } = {}) {
  async function go() {
    visits++;
    let { name, arg } = parse();
    if (!routes[name]) { location.replace('#/' + fallback); return; }
    if (current) {
      scrolls.set(current.key, window.scrollY);
      if (current.persistent) {
        current.section.hidden = true;
        current.instance?.hide?.();
      } else {
        current.instance?.destroy?.();
        current.section.remove();
      }
    }
    const key = arg ? `${name}/${arg}` : name;
    const keep = persistent.includes(name);
    onRoute?.(name);
    let entry = keep ? sections.get(name) : null;
    if (entry) {
      entry.section.hidden = false;
      current = entry;
      await entry.instance?.show?.();
      window.scrollTo(0, scrolls.get(key) ?? 0);
      return;
    }
    const section = document.createElement('section');
    section.dataset.route = name;
    main.append(section);
    entry = { key, section, persistent: keep, instance: null };
    current = entry;
    if (keep) sections.set(name, entry);
    window.scrollTo(0, 0);
    const mod = await routes[name]();
    if (!keep && current !== entry) return;
    entry.instance = mod.render(section, arg) ?? null;
    if (current !== entry) entry.instance?.hide?.();
  }
  window.addEventListener('hashchange', go);
  go();
}

// Back within the app when there is an in-app page to return to; a detail
// page opened directly (shared link, home-screen relaunch) falls back.
export function back(fallback = '#/library') {
  if (visits > 1) history.back();
  else location.hash = fallback;
}
