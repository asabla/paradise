import { expect, test } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const fixture = process.env.PARADISE_PORTAL_TEST_DIR;
const origin = 'http://127.0.0.1:13222';
test.skip(!fixture, 'Requires the two-project Keycloak and Kubernetes installation');

test('browse authoritative project releases and revisions', async ({ page }, info) => {
  const token = await readFile(join(fixture!, 'alice.token'), 'utf8');
  await page.route(origin + '/**', route => route.continue({
    headers: { ...route.request().headers(), authorization: 'Bearer ' + token }
  }));
  await page.goto(origin + '/projects');
  await page.getByLabel('Project name').fill('alpha');
  await page.getByRole('button', { name: 'Open project' }).press('Enter');
  await expect(page.getByRole('row', { name: /stale/ })).toContainText('Awaiting status');
  await page.goto(origin + '/projects/alpha/agents?limit=1');
  await page.getByRole('link', { name: 'Next page' }).click();
  await page.getByRole('searchbox').fill('stale');
  await page.getByRole('button', { name: 'Filter' }).press('Enter');
  await expect(page.getByRole('link', { name: 'stale' })).toBeVisible();
  await page.getByRole('link', { name: 'stale' }).click();
  await expect(page.getByText('No releases on this page.')).toBeVisible();

  await page.goto(origin + '/projects/alpha/agents/shared/releases?limit=1');
  await page.locator('summary').first().press('Enter');
  const api = await page.request.get(origin + '/v1/projects/alpha/agents/shared/releases?limit=1',
    { headers: { authorization: 'Bearer ' + token } });
  expect(api.ok()).toBe(true);
  const first = (await api.json()).items[0];
  await expect(page.getByText(first.uid, { exact: true })).toBeVisible();
  await expect(page.getByText(first.provenanceDigest, { exact: true })).toBeVisible();
  await page.getByRole('link', { name: 'Workload revisions' }).click();
  await expect(page.locator('summary')).toHaveCount(2);
  await page.setViewportSize({ width: 320, height: 800 });
  await page.locator('summary').first().click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.screenshot({ path: info.outputPath('project-revisions.png'), fullPage: true });
});

test('deny foreign project pages without disclosing release data', async ({ page }) => {
  const token = await readFile(join(fixture!, 'bob.token'), 'utf8');
  await page.route(origin + '/**', route => route.continue({
    headers: { ...route.request().headers(), authorization: 'Bearer ' + token }
  }));
  const denied = await page.goto(origin + '/projects/beta/agents/shared/releases');
  expect(denied?.status()).toBe(403);
  await expect(page.getByRole('alert')).toHaveText('Your account does not have access to this project.');
  await expect(page.locator('details')).toHaveCount(0);
});
