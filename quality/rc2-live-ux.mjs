import { chromium, expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const { RC2_ORIGIN: origin, RC2_API_HOST: host, RC2_API_SPKI: spki,
  RC2_CAPTURE_DIR: output, RC2_SESSION: session, RC2_DECISION: decision } = process.env;
const browser = await chromium.launch({ args: [
  '--no-proxy-server', `--host-resolver-rules=MAP ${host} 127.0.0.1`,
  `--ignore-certificate-errors-spki-list=${spki}`
] });
const desktop = { width: 1440, height: 900 };
const mobile = { width: 390, height: 844 };

async function authenticatedPage(headerFile) {
  const page = await browser.newPage({ viewport: desktop, deviceScaleFactor: 1 });
  const authorization = (await readFile(headerFile, 'utf8')).trim().replace(/^Authorization: /, '');
  await page.route(origin + '/**', async route => {
    await route.continue({ headers: { ...await route.request().allHeaders(), authorization } });
  });
  return page;
}

async function screenshot(page, name) {
  await page.screenshot({ path: join(output, name + '.png'), fullPage: true, animations: 'disabled' });
}

try {
  if (process.argv[2] === 'recovery') {
    const owner = await authenticatedPage(process.env.RC2_OWNER_HEADER);
    const projectPicker = await owner.goto(origin + '/projects');
    expect(projectPicker.status()).toBe(200);
    await owner.getByRole('link', { name: 'alpha Open workspace' }).click();
    await expect(owner.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible();
    await expect(owner.getByRole('link', { name: 'document-assistant', exact: true })).toBeVisible();
    await screenshot(owner, '01-project-overview');

    const historyResponse = await owner.goto(origin + '/projects/alpha/sessions?session=' + session);
    expect(historyResponse.status()).toBe(200);
    const history = owner.getByRole('region', { name: 'Checkpoint history' });
    await expect(history.getByRole('row').filter({ hasText: 'Recovered revision 2 in a new runtime' })).toBeVisible();
    await expect(history.getByRole('cell', {name:'Continued from revision 1', exact:true})).toBeVisible();
    await expect(history.getByRole('cell', {name:'First checkpoint', exact:true})).toBeVisible();
    await screenshot(owner, '03-checkpoint-recovery');
    await owner.setViewportSize(mobile);
    await screenshot(owner, '05-checkpoint-recovery-mobile');
  } else {
    const operator = await authenticatedPage(process.env.RC2_OPERATOR_HEADER);
    const releases = await operator.goto(origin + '/projects/alpha/agents/document-assistant/releases');
    expect(releases.status()).toBe(200);
    const panel = operator.getByRole('region', { name: 'Candidate decisions' });
    await expect(panel.getByRole('status')).toContainText('Routing revision 0');
    const choice = panel.getByLabel('Candidate release and decision');
    const option = choice.locator('option').filter({ hasText: 'Critical case failed' });
    await expect(option).toHaveCount(1);
    await choice.selectOption(await option.getAttribute('value'));
    const comparisonResponse = operator.waitForResponse(response =>
      response.url().endsWith('/comparisons/' + decision) && response.ok());
    await panel.getByText('Per-case comparison', { exact: true }).click();
    const comparison = await (await comparisonResponse).json();
    expect(comparison).toHaveLength(3);
    const table = panel.getByRole('table', { name: 'Baseline and candidate scores by case' });
    const renewalDate = operator.getByText('renewal-date', { exact: true });
    const regressedCase = table.getByRole('row').filter({ has: renewalDate });
    await expect(regressedCase).toContainText('Regressed');
    await expect(panel.getByText('Baseline passed 3 of 3 cases. Candidate passed 2 of 3.')).toBeVisible();
    await screenshot(operator, '02-evaluation-comparison');
    await operator.setViewportSize(mobile);
    await regressedCase.getByText('renewal-date', { exact: true }).click();
    await expect(regressedCase.getByText('Expected value fingerprint', { exact: true })).toBeVisible();
    await screenshot(operator, '04-evaluation-fingerprints-mobile');
  }
} finally {
  await browser.close();
}
