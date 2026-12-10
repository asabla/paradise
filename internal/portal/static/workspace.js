(() => {
  const section = document.querySelector('[data-workspace]');
  if (!(section instanceof HTMLElement)) return;
  const endpoint = section.dataset.workspace || '';
  if (!endpoint) return;
  const label = /** @type {HTMLElement} */ (section.querySelector('[data-state]'));
  const observation = /** @type {HTMLElement} */ (section.querySelector('[data-workspace-observation]'));
  const desired = /** @type {HTMLElement} */ (section.querySelector('[data-desired]'));
  const phase = /** @type {HTMLElement} */ (section.querySelector('[data-phase]'));
  const generation = /** @type {HTMLElement} */ (section.querySelector('[data-generation]'));
  const result = /** @type {HTMLElement} */ (section.querySelector('[data-result]'));
  const review = /** @type {HTMLButtonElement} */ (section.querySelector('[data-review]'));
  const confirm = /** @type {HTMLElement} */ (section.querySelector('[data-confirmation]'));
  const apply = /** @type {HTMLButtonElement} */ (section.querySelector('[data-apply]'));
  const refresh = /** @type {HTMLButtonElement} */ (section.querySelector('[data-refresh]'));
  const summaryElement = /** @type {HTMLElement} */ (section.querySelector('[data-summary]'));
  const backElement = /** @type {HTMLElement} */ (section.querySelector('[data-back]'));
  /** @type {{phase:string, desired:string, uid:string, resourceVersion:string,generation:number}|undefined} */
  let current;
  /** @type {"stop"|"resume"|undefined} */
  let operation;
  async function read(message = '') {
    review.hidden = true;
    confirm.hidden = true;
    refresh.disabled = true;
    current = undefined;
    observation.hidden = true;
    result.hidden = true;
    label.classList.remove('sr-only');
    label.textContent = 'Loading workspace status.';
    try {
      const response = await fetch(endpoint, {mode:'same-origin', cache:'no-store', redirect:'error'});
      if (response.status === 404) {
        label.textContent = 'No workspace is available for this session.';
        return;
      }
      if (response.status === 403 || response.status === 401) {
        label.textContent = 'Workspace access is required.';
        return;
      }
      if (!response.ok) throw new Error();
      current = await response.json();
      if (!current) throw new Error();
      label.textContent = message + 'Observed phase ' + current.phase + '. Requested state ' + current.desired + '.';
      label.classList.add('sr-only');
      desired.textContent = current.desired;
      phase.textContent = current.phase;
      generation.textContent = String(current.generation);
      observation.hidden = false;
      result.textContent = message.trim();
      result.hidden = !message;
      if (current.desired === 'Running' || current.desired === 'Stopped') {
        operation = current.desired === 'Running' ? 'stop' : 'resume';
        review.textContent = operation === 'stop' ? 'Stop workspace' : 'Resume workspace';
        review.hidden = false;
      }
    } catch {
      label.textContent = 'Workspace status is unavailable.';
    } finally {
      refresh.disabled = false;
    }
  }
  review.addEventListener('click', () => {
    summaryElement.textContent = 'Confirm ' + operation + ' for session ' + endpoint.split('/').pop() + '.';
    review.hidden = true;
    confirm.hidden = false;
    apply.focus();
  });
  backElement.addEventListener('click', () => {
    confirm.hidden = true;
    review.hidden = false;
    review.focus();
  });
  apply.addEventListener('click', async () => {
    if (!current || !operation || apply.disabled) return;
    apply.disabled = true;
    refresh.disabled = true;
    confirm.hidden = true;
    let message = 'Change unavailable. ';
    try {
      const response = await fetch(endpoint + '/' + operation, {
        method:'POST', mode:'same-origin', redirect:'error',
        headers:{'X-Workspace-UID':current.uid, 'If-Match':'"' + current.resourceVersion + '"'}
      });
      if (response.ok) message = 'Change accepted. ';
      else if (response.status === 409) message = 'Workspace changed. Review the current state. ';
      else if (response.status === 403) message = 'Change denied. ';
    } catch {
      message = 'The request could not be confirmed. ';
    } finally {
      await read(message);
      apply.disabled = false;
      refresh.focus();
    }
  });
  refresh.addEventListener('click', () => read());
  read();
})();
