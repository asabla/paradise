(() => {
  const candidate = document.querySelector('[data-rollback]');
  if (!(candidate instanceof HTMLElement)) return;
  const panel = candidate;
  const endpoint = panel.dataset.rollback || '';
  if (!endpoint) return;
  const status = /** @type {HTMLElement} */ (panel.querySelector('[data-route]'));
  const select = /** @type {HTMLSelectElement} */ (panel.querySelector('select'));
  const review = /** @type {HTMLButtonElement} */ (panel.querySelector('[data-review]'));
  const confirm = /** @type {HTMLElement} */ (panel.querySelector('[data-confirmation]'));
  const input = /** @type {HTMLInputElement} */ (panel.querySelector('input'));
  const apply = /** @type {HTMLButtonElement} */ (panel.querySelector('[data-apply]'));
  const refresh = /** @type {HTMLButtonElement} */ (panel.querySelector('[data-refresh]'));
  const backElement = /** @type {HTMLElement} */ (panel.querySelector('[data-back]'));
  const imageElement = /** @type {HTMLElement} */ (panel.querySelector('[data-image]'));
  const proofElement = /** @type {HTMLElement} */ (panel.querySelector('[data-proof]'));
  const decisionElement = /** @type {HTMLElement} */ (panel.querySelector('[data-decision]'));
  /** @typedef {{releaseUID:string, workerUID:string, image:string, provenance:string, decision:string, state:string, reason:string}} RollbackOption */
  /** @type {{agentUID:string, currentReleaseUID:string, revision:number, options:RollbackOption[]}|undefined} */
  let plan;
  /** @type {RollbackOption|undefined} */
  let choice;
  async function load(message = '') {
    choice = undefined;
    confirm.hidden = true;
    refresh.disabled = true;
    review.disabled = true;
    select.replaceChildren();
    try {
      const response = await fetch(endpoint, {mode:'same-origin',redirect:'error',cache:'no-store'});
      if (response.status === 403 || response.status === 404) {
        panel.hidden = true;
        return;
      }
      panel.hidden = false;
      if (!response.ok) throw new Error();
      plan = await response.json();
      if (!plan) {
        status.textContent = 'This Agent has no release routing record.';
        return;
      }
      status.textContent = message + 'Routing revision ' + plan.revision + '. Current release ' + plan.currentReleaseUID + '.';
      for (const c of plan.options) {
        const option = document.createElement('option');
        option.value = c.decision || '';
        option.disabled = !c.decision || c.state === 'blocked';
        option.textContent = c.releaseUID + ' · ' + (c.reason || 'Fresh evaluation required');
        select.append(option);
      }
      const first = Array.from(select.options).find(o => !o.disabled);
      if (first) {
        select.value = first.value;
        review.disabled = false;
      } else {
        status.textContent += ' No previous release has a decision available for review.';
      }
    } catch {
      panel.hidden = false;
      status.textContent = 'Release routing is unavailable.';
    } finally {
      refresh.disabled = false;
      select.disabled = false;
    }
  }
  function cancel() {
    choice = undefined;
    input.value = '';
    apply.disabled = true;
    confirm.hidden = true;
    select.disabled = false;
  }
  review.addEventListener('click', () => {
    choice = plan?.options.find(c => c.decision === select.value);
    if (!choice) return;
    imageElement.textContent = choice.image;
    proofElement.textContent = choice.provenance;
    decisionElement.textContent = choice.decision;
    apply.disabled = true;
    select.disabled = true;
    review.disabled = true;
    input.value = '';
    confirm.hidden = false;
    input.focus();
  });
  input.addEventListener('input', () => { apply.disabled = !choice || input.value !== choice.releaseUID; });
  backElement.addEventListener('click', () => {
    cancel();
    review.disabled = false;
    review.focus();
  });
  apply.addEventListener('click', async () => {
    if (!plan || !choice || input.value !== choice.releaseUID || apply.disabled) return;
    const submission = {agentUID:plan.agentUID,releaseUID:choice.releaseUID,workerUID:choice.workerUID,decision:choice.decision,revision:plan.revision};
    cancel();
    refresh.disabled = true;
    let message = 'The rollback could not be confirmed. ';
    try {
      const response = await fetch(endpoint, {method:'POST',mode:'same-origin',redirect:'error',
        headers:{'Content-Type':'application/json'},body:JSON.stringify(submission)});
      if (response.ok) message = 'Rollback accepted. ';
      else if (response.status===409) message = 'The worker, route or evaluation decision changed. Review current routing. ';
      else if (response.status===422) message = 'Artifact verification failed. ';
    } catch {
      message = 'The rollback response was unavailable. ';
    }
    await load(message);
    refresh.focus();
  });
  refresh.addEventListener('click', () => load());
  load();
})();
