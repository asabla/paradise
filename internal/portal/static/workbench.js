// The site gateway owns audience-specific authentication and routing. This
// browser never receives, stores or forwards an access token.
(() => {
  const root = document.querySelector('[data-workbench]');
  if (!(root instanceof HTMLElement)) return;
  const prefix = root.dataset.workbench || '';
  const project = root.dataset.project || '';
  const canExplore = root.dataset.explorer === 'true';
  const canReadCheckpoints = root.dataset.checkpointHistory === 'true';
  const runs = prefix + '/runtime/v1/projects/' + project + '/runs';
  const element = (/** @type {string} */ key) => {
    const e = root.querySelector(key);
    if (!(e instanceof HTMLElement)) throw new Error('Missing workbench control');
    return e;
  };
  const feedback = element('[data-feedback]');
  const form = /** @type {HTMLFormElement} */ (element('[data-invocation]'));
  const lookup = /** @type {HTMLFormElement} */ (element('[data-lookup]'));
  const profile = /** @type {HTMLSelectElement} */ (element('#runtime-profile'));
  const input = /** @type {HTMLTextAreaElement} */ (element('#runtime-input'));
  const session = /** @type {HTMLInputElement} */ (element('[name=session]'));
  const submit = /** @type {HTMLButtonElement} */ (element('[data-submit]'));
  const refresh = /** @type {HTMLButtonElement} */ (element('[data-refresh]'));
  const find = /** @type {HTMLInputElement} */ (element('[name=run]'));
  const checkpointHistory = /** @type {HTMLAnchorElement} */ (element('[data-session-history]'));
  const trace = /** @type {HTMLAnchorElement} */ (element('[data-trace]'));
  const validID = (/** @type {unknown} */ value) => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';
  /** @type {Map<string, string>} */ const profiles = new Map();
  let active = '';
  let busy = false;
  // A rejected/uncertain delivery must never automatically retry.
  async function call(/** @type {string} */ path, /** @type {RequestInit} */ options = {}) {
    const response = await fetch(path, { ...options, mode:'same-origin', credentials:'same-origin', cache:'no-store', redirect:'error', signal:AbortSignal.timeout(45000) });
    if (!response.ok) throw new Error(response.status === 403 || response.status === 401 ? 'Runtime access is required.' : response.status === 404 ? 'This runtime record is unavailable.' : 'Runtime request was not accepted.');
    if (!response.body) throw new Error('Runtime response is missing.');
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let text = '', size = 0;
    try {
      for (;;) {
        const {done, value} = await reader.read();
        if (done) break;
        size += value.byteLength;
        if (size > 4 * 1024 * 1024) throw new Error('Runtime response is too large.');
        text += decoder.decode(value, {stream:true});
      }
      return JSON.parse(text + decoder.decode());
    } finally { await reader.cancel(); }
  }
  function profileChanged() {
    element('[data-persistence]').textContent = profiles.has(profile.value) ? 'Advertised persistence: ' + profiles.get(profile.value) : '';
    element('[data-session-input]').hidden = profile.value !== 'session';
    if (profile.value !== 'session') session.value = '';
  }
  async function capabilities() {
    try {
      const data = await call(prefix + '/runtime/v1/capabilities');
      if (data.protocolVersion !== 'paradise.runtime/v1' || !Array.isArray(data.profiles)) throw new Error('Unsupported runtime discovery response.');
      for (const item of data.profiles) {
        if (!['service','job','session'].includes(item.name) || !['none','process','checkpoint'].includes(item.persistence) || profiles.has(item.name) || item.restartRecovery && item.persistence !== 'checkpoint') throw new Error('Unsupported or ambiguous runtime profile.');
        profiles.set(item.name, item.persistence);
      }
      for (const name of profiles.keys()) {const option = document.createElement('option'); option.value = name; option.textContent = name; profile.append(option);}
      profile.disabled = input.disabled = submit.disabled = profiles.size === 0;
      profileChanged();
      feedback.textContent = profiles.size ? 'Runtime profiles available.' : 'This runtime advertises no invocation profiles.';
    } catch {
      profiles.clear();
      feedback.textContent = 'Runtime discovery unavailable. Check the configured gateway.';
    }
  }
  function update(/** @type {any} */ data, /** @type {string} */ expected = '') {
    if (!data || !validID(data.id) || (expected && data.id !== expected) || !['running','paused','completed','failed','cancelled'].includes(data.state) || !['service','job','session'].includes(data.profile) || data.session && !validID(data.session)) throw new Error('Invalid runtime status response.');
    active = data.id;
    element('[data-run]').textContent = data.id;
    element('[data-state]').textContent = data.state;
    element('[data-profile]').textContent = data.profile;
    element('[data-session-label]').hidden = element('[data-session-value]').hidden = !data.session;
    element('[data-session]').textContent = data.session || '';
    const showCheckpoints = canReadCheckpoints && data.profile === 'session' && validID(data.session);
    element('[data-checkpoint-link]').hidden = !showCheckpoints;
    if (showCheckpoints) checkpointHistory.href = '/projects/' + project + '/sessions?session=' + data.session;
    else checkpointHistory.removeAttribute('href');
    element('[data-output]').hidden = !Object.hasOwn(data, 'result');
    element('[data-result]').textContent = Object.hasOwn(data, 'result') ? JSON.stringify(data.result, null, 2) : '';
    // Only a configured explorer can inspect retained observations, which may
    // be absent for process-local runtimes.
    if (canExplore) {
      trace.href = '/projects/' + project + '/runs/' + data.id;
      element('[data-inspection]').hidden = false;
    }
    element('[data-current]').hidden = false;
    element('[data-empty]').hidden = true;
    find.value = active;
    feedback.textContent = 'Runtime reports ' + data.state + '.';
  }
  async function inspect(/** @type {string} */ id) {
    if (!validID(id) || busy) return;
    busy = true;
    refresh.disabled = submit.disabled = true;
    try { update(await call(runs + '/' + id), id); }
    catch {element('[data-current]').hidden = true; feedback.textContent = 'Runtime status is unavailable to this account.';}
    finally {busy = false;refresh.disabled = false;submit.disabled = !profiles.size;}
  }
  profile.addEventListener('change', profileChanged);
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (busy || !profiles.has(profile.value)) return;
    let parsed;
    try {
      parsed = JSON.parse(input.value);
      if (profile.value === 'session' && session.value && !validID(session.value)) throw new Error();
    } catch { feedback.textContent = 'Enter valid JSON and, if present, a session UUID.'; return; }
    const payload = JSON.stringify({profile:profile.value,input:parsed,...(profile.value === 'session' && session.value ? {session:session.value} : {})});
    if (new TextEncoder().encode(payload).length > 64 * 1024) { feedback.textContent = 'Invocation exceeds 64 KiB.'; return; }
    busy = true;
    submit.disabled = refresh.disabled = true;
    element('[data-current]').hidden = true;
    active = '';
    feedback.textContent = 'Submitting one test invocation…';
    try {
      update(await call(runs, {method:'POST', headers:{'Content-Type':'application/json'}, body:payload}));
    } catch {
      feedback.textContent = 'Delivery or status could not be confirmed. Check the authoritative runtime before trying again.';
    } finally {busy = false;submit.disabled = !profiles.size;refresh.disabled = false;}
  });
  lookup.addEventListener('submit', event => {event.preventDefault();if (!validID(find.value)) {feedback.textContent = 'Enter a valid run UUID.';return;}void inspect(find.value);});
  refresh.addEventListener('click', () => {if(active) void inspect(active);});
  void capabilities();
})();
