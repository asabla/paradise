// Candidate changes use the existing gate decision and reviewed, revision-bound
// release APIs. The browser never decides a gate's result.
(() => {
  const source = document.querySelector('[data-promotion]');
  if (!(source instanceof HTMLElement)) return;
  const root = source;
  const endpoint = root.dataset.promotion || '';
  const reviewGateway = root.dataset.reviewGateway || '';
  const project = root.dataset.project || '';
  const elem = (/** @type {string} */ selector) => {
    const found = root.querySelector(selector);
    if (!(found instanceof HTMLElement)) throw new Error('Missing candidate control');
    return found;
  };
  const status = elem('[data-promotion-status]');
  const controls = elem('[data-candidate-controls]');
  const select = /** @type {HTMLSelectElement} */ (elem('#candidate-decision'));
  const comparisons = /** @type {HTMLDetailsElement} */ (elem('[data-case-comparisons]'));
  const comparisonStatus = elem('[data-case-summary]');
  const comparisonTable = elem('[data-case-table]');
  const comparisonRows = elem('[data-case-table] tbody');
  /** @type {AbortController|undefined} */ let comparisonRequest;
  const refresh = /** @type {HTMLButtonElement} */ (elem('[data-gate-refresh]'));
  const reviewForm = /** @type {HTMLFormElement} */ (elem('[data-gate-review-form]'));
  const reviewAction = /** @type {HTMLSelectElement} */ (elem('#gate-action'));
  const reference = /** @type {HTMLInputElement} */ (elem('#gate-reference'));
  const reviewConfirm = /** @type {HTMLInputElement} */ (elem('#gate-confirm'));
  const reviewSubmit = /** @type {HTMLButtonElement} */ (elem('[data-gate-review-submit]'));
  const promotionForm = /** @type {HTMLFormElement} */ (elem('[data-promotion-form]'));
  const confirm = /** @type {HTMLInputElement} */ (elem('#promotion-confirm'));
  const promote = /** @type {HTMLButtonElement} */ (elem('[data-promote]'));
  const validID = (/** @type {unknown} */ value) => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value) && value !== '00000000-0000-0000-0000-000000000000';
  /** @typedef {{releaseUID:string,workerUID:string,decision:string|null,state:string|null,reason:string|null,image:string|null,provenance:string|null,candidateJob:string|null,baselineJob:string|null,candidateEvidence:string|null,baselineEvidence:string|null,review:string|null,ready:boolean}} Candidate */
  /** @type {{agentUID:string,currentReleaseUID:string|null,revision:number,options:Candidate[]}|null} */
  let plan = null;
  /** @type {Candidate|undefined} */ let selected;
  let busy = false;
  const readable = (/** @type {string|null|undefined} */ value) => value ? value.charAt(0).toUpperCase() + value.slice(1).replace(/_/g,' ') : 'Not recorded';
  function fill(/** @type {string} */ key, /** @type {string|null|undefined} */ value) {elem(key).textContent = value || 'Not recorded';}
  function buttons() {
    reviewSubmit.disabled = busy || !selected || reviewConfirm.value !== selected.decision || !/^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$/.test(reference.value);
    promote.disabled = busy || !selected?.ready || confirm.value !== selected.releaseUID;
  }
  function clearComparison() {
    comparisonRequest?.abort();
    comparisons.open = false;
    comparisons.hidden = true;
    comparisonRows.replaceChildren();
    comparisonStatus.textContent = '';
    comparisonTable.hidden = true;
  }
  /** @typedef {{case:string,expected:string,candidateOutput:string,baselineOutput:string,candidatePassed:boolean,baselinePassed:boolean}} CaseComparison */
  async function loadComparison() {
    if (!comparisons.open || !selected?.decision) return;
    if (comparisonStatus.textContent && !comparisonTable.hidden) return;
    comparisonRequest?.abort();
    const request = new AbortController();
    comparisonRequest = request;
    comparisonStatus.textContent = 'Loading case scores…';
    try {
      const response = await fetch(endpoint + '/comparisons/' + selected.decision, {
        mode:'same-origin', cache:'no-store', redirect:'error', signal:AbortSignal.any([request.signal, AbortSignal.timeout(10000)])
      });
      if (!response.ok) throw new Error();
      const cases = /** @type {CaseComparison[]|null} */ (await response.json());
      if (request.signal.aborted) return;
      if (cases === null || cases.length === 0) {
        comparisonStatus.textContent = cases === null ? 'No case comparison was recorded for this decision.' : 'The evaluations did not produce comparable case scores.';
        return;
      }
      for (const result of cases) {
        const row = document.createElement('tr');
        row.setAttribute('role','row');
        const details = document.createElement('details');
        const summary = document.createElement('summary');
        summary.textContent = result.case;
        details.append(summary);
        const fingerprints = document.createElement('dl');
        for (const [label, fingerprint] of [['Expected value fingerprint', result.expected], ['Baseline output fingerprint', result.baselineOutput], ['Candidate output fingerprint', result.candidateOutput]]) {
          const term = document.createElement('dt'), value = document.createElement('dd'), code = document.createElement('code');
          term.textContent = label;
          code.textContent = fingerprint;
          value.append(code);
          fingerprints.append(term,value);
        }
        details.append(fingerprints);
        const labels = ['Case', 'Baseline', 'Candidate', 'Change'];
        const change = result.candidatePassed === result.baselinePassed ? 'Unchanged' : result.candidatePassed ? 'Improved' : 'Regressed';
        [details, result.baselinePassed ? 'Pass' : 'Fail', result.candidatePassed ? 'Pass' : 'Fail', change].forEach((value,i)=>{
          const cell = document.createElement('td');
          cell.setAttribute('role','cell');
          const label = document.createElement('span');
          label.className = 'mobile-record-label';
          label.setAttribute('aria-hidden','true');
          label.textContent = labels[i];
          cell.append(label,value);
          row.append(cell);
        });
        comparisonRows.append(row);
      }
      const baseline = cases.filter(result=>result.baselinePassed).length;
      const candidate = cases.filter(result=>result.candidatePassed).length;
      comparisonStatus.textContent = 'Baseline passed '+baseline+' of '+cases.length+' cases. Candidate passed '+candidate+' of '+cases.length+'.';
      comparisonTable.hidden = false;
    } catch {
      if (!request.signal.aborted) comparisonStatus.textContent = 'Case comparisons are unavailable. Reopen this section to retry.';
    }
  }
  function show() {
    clearComparison();
    selected = plan?.options[Number(select.value)];
    reviewForm.hidden = promotionForm.hidden = true;
    reviewConfirm.value = reference.value = confirm.value = '';
    reviewAction.replaceChildren();
    if (!selected) {controls.hidden=true;return;}
    controls.hidden=false;
    fill('[data-release-uid]',selected.releaseUID);
    fill('[data-worker-uid]',selected.workerUID);
    fill('[data-gate-state]', selected.state ? readable(selected.state) : 'Fresh evaluation required');
    fill('[data-gate-reason]', readable(selected.reason));
    fill('[data-gate-review]', readable(selected.review));
    fill('[data-gate-ready]', selected.ready ? 'Gate permits promotion; live verification required' : 'Not authorized');
    fill('[data-candidate-job]',selected.candidateJob);
    fill('[data-baseline-job]',selected.baselineJob);
    fill('[data-candidate-evidence]',selected.candidateEvidence);
    fill('[data-baseline-evidence]',selected.baselineEvidence);
    fill('[data-gate-image]',selected.image);
    fill('[data-gate-provenance]',selected.provenance);
    fill('[data-gate-id]',selected.decision);
    comparisons.hidden = !validID(selected.decision);
    const needsReview = validID(selected.decision) && !selected.review && (selected.state === 'review_required' || selected.state === 'override_required');
    elem('[data-review-unavailable]').hidden = !needsReview || !!reviewGateway;
    if (reviewGateway && needsReview) {
      for (const name of [selected.state === 'review_required' ? 'approve' : 'override','reject']) {
        const option = document.createElement('option');option.value=name;option.textContent=name;reviewAction.append(option);
      }
      reviewForm.hidden=false;
    }
    promotionForm.hidden=!selected.ready || !validID(selected.decision);
    buttons();
  }
  async function load(/** @type {string} */ message = '') {
    clearComparison();
    busy=true;refresh.disabled=select.disabled=true;controls.hidden=true;plan=null;selected=undefined;
    select.replaceChildren();
    try {
      const response=await fetch(endpoint,{mode:'same-origin',cache:'no-store',redirect:'error',signal:AbortSignal.timeout(30000)});
      if (!response.ok) throw new Error();
      const data=await response.json();
      if (data===null) {status.textContent=message+'No routing record is available.';return;}
      if (!validID(data.agentUID) || !Number.isSafeInteger(data.revision) || data.revision<0 || !Array.isArray(data.options) || data.options.length>100 ||
          data.options.some((/** @type {Candidate} */ c)=> !validID(c.releaseUID) || !validID(c.workerUID) || c.decision!==null&&!validID(c.decision) || typeof c.ready!=='boolean')) throw new Error();
      plan=data;
      status.textContent=message+'Routing revision '+data.revision+'. Current release '+(data.currentReleaseUID||'not assigned')+'.';
      if (!data.options.length) {status.textContent+=' No new candidate decisions on this page.';return;}
      data.options.forEach((/** @type {Candidate} */ candidate,/** @type {number} */ index)=>{
        const option=document.createElement('option');option.value=String(index);option.textContent=(candidate.reason ? readable(candidate.reason) : 'Fresh evaluation required')+' · '+candidate.releaseUID.slice(0,8);
        select.append(option);
      });
      show();
    } catch {status.textContent=message+'Candidate decisions are unavailable.';}
    finally {busy=false;refresh.disabled=select.disabled=false;buttons();}
  }
  function mutation(/** @type {string} */ path,/** @type {object} */ data) {
    return fetch(path,{method:'POST',mode:'same-origin',redirect:'error',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(data),signal:AbortSignal.timeout(35000)});
  }
  comparisons.addEventListener('toggle',()=>void loadComparison());
  select.addEventListener('change',show);
  refresh.addEventListener('click',()=>void load());
  reviewConfirm.addEventListener('input',buttons);reference.addEventListener('input',buttons);confirm.addEventListener('input',buttons);
  reviewForm.addEventListener('submit',async event=>{
    event.preventDefault();
    if (!selected?.decision || reviewSubmit.disabled || busy) return;
    busy=true;buttons();select.disabled=refresh.disabled=true;
    let message='Review was not confirmed. ';
    try {
      const res=await mutation(reviewGateway+'/v1/projects/'+project+'/release-gates/'+selected.decision+'/reviews',{action:reviewAction.value,reference:reference.value});
      if(res.ok) message='Review recorded. ';
      else if(res.status===403) message='Reviewer access is required. ';
      else if(res.status===409) message='The decision changed or cannot be reviewed. ';
    } catch {}
    await load(message);refresh.focus();
  });
  promotionForm.addEventListener('submit',async event=>{
    event.preventDefault();
    if(!plan || !selected?.decision || promote.disabled || busy) return;
    busy=true;buttons();select.disabled=refresh.disabled=true;
    let message='Promotion could not be confirmed. ';
    try {
      const res=await mutation(endpoint,{agentUID:plan.agentUID,releaseUID:selected.releaseUID,workerUID:selected.workerUID,decision:selected.decision,revision:plan.revision});
      if(res.ok) message='Promotion accepted. ';
      else if(res.status===409) message='The worker, route or evaluation changed. Review current routing. ';
      else if(res.status===422) message='Artifact verification failed. ';
    } catch {}
    await load(message);refresh.focus();
  });
  void load();
})();
