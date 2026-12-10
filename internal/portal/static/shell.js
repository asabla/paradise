const narrow = matchMedia(document.body.classList.contains('workspace') ? '(max-width: 58rem)' : '(max-width: 44rem)');
const menu = /** @type {HTMLButtonElement} */ (document.querySelector('#menu'));
const nav = /** @type {HTMLElement} */ (document.querySelector('#primary'));

if (menu && nav) {
  /** @param {boolean} open */
  function showMenu(open) {
    menu.setAttribute('aria-expanded', String(open));
    nav.hidden = narrow.matches && !open;
  }
  function resize() {
    menu.hidden = !narrow.matches;
    showMenu(false);
    if (nav.hidden && nav.contains(document.activeElement)) menu.focus();
  }
  menu.addEventListener('click', () => showMenu(menu.getAttribute('aria-expanded') !== 'true'));
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && narrow.matches && !nav.hidden) {
      showMenu(false);
      menu.focus();
    }
  });
  narrow.addEventListener('change', resize);
  resize();
}

const catalog = document.querySelector('#catalog');
if (catalog) startCatalog(catalog);

/** @param {Element} root */
function startCatalog(root) {
  const search = /** @type {HTMLInputElement} */ (root.querySelector('#search'));
  const category = /** @type {HTMLSelectElement} */ (root.querySelector('#category'));
  const feedback = /** @type {HTMLElement} */ (root.querySelector('#feedback'));
  const retry = /** @type {HTMLButtonElement} */ (root.querySelector('#retry'));
  const table = /** @type {HTMLTableElement} */ (root.querySelector('table'));
  const body = table.tBodies[0];
  const detail = /** @type {HTMLDialogElement} */ (document.querySelector('#detail'));
  const title = /** @type {HTMLElement} */ (detail.querySelector('#detail-title'));
  const detailCategory = /** @type {HTMLElement} */ (detail.querySelector('#detail-category'));

  /** @type {[string, string][]} */
  let profiles = [];
  function render() {
    const query = search.value.trim().toLowerCase();
    const matches = profiles.filter(([name, group]) =>
      name.includes(query) && (!category.value || group === category.value));
    body.replaceChildren();
    for (const [name, group] of matches) {
      const row = body.insertRow();
      const action = document.createElement('button');
      action.type = 'button';
      action.textContent = name;
      action.addEventListener('click', () => {
        title.textContent = name;
        detailCategory.textContent = group;
        detail.showModal();
      });
      row.insertCell().append(action);
      const label = document.createElement('span');
      label.className = 'chip';
      label.textContent = group;
      row.insertCell().append(label);
    }
    table.hidden = matches.length === 0;
    feedback.textContent = matches.length
      ? `${matches.length} ${matches.length === 1 ? 'profile' : 'profiles'}`
      : 'No matching profiles.';
  }

  async function load() {
    const retrying = document.activeElement === retry;
    retry.hidden = true;
    search.disabled = true;
    category.disabled = true;
    feedback.textContent = 'Loading profiles…';
    try {
      const response = await fetch('/catalog/frameworks.json');
      if (!response.ok) throw new Error('Catalog unavailable');
      const data = await response.json();
      if (!data || typeof data !== 'object' || Array.isArray(data) ||
        Object.values(data).some(group => typeof group !== 'string')) throw new Error('Invalid catalog');
      profiles = Object.entries(data).sort(([a], [b]) => a.localeCompare(b));
      const groups = [...new Set(profiles.map(([, group]) => group))].sort();
      for (const group of groups) category.add(new Option(group, group));
      search.disabled = false;
      category.disabled = false;
      render();
      if (retrying) search.focus();
    } catch {
      feedback.textContent = 'Could not load framework profiles.';
      retry.hidden = false;
      if (retrying) retry.focus();
    }
  }
  search.addEventListener('input', render);
  category.addEventListener('change', render);
  retry.addEventListener('click', load);
  load();
}
