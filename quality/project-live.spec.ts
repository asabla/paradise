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
  const picker = page.getByRole('region', { name: 'Your projects' });
  await expect(picker.getByRole('link')).toHaveCount(2);
  await expect(picker.getByRole('link', { name: 'beta Open workspace' })).toBeVisible();
  await page.screenshot({ path: info.outputPath('project-picker.png'), fullPage: true });
  await picker.getByRole('link', { name: 'alpha Open workspace' }).click();
  await expect(page.getByRole('heading', { name: 'Overview', exact: true })).toBeVisible();
  await expect(page.getByRole('row', { name: /stale/ })).toContainText('Awaiting status');
  const headers = { authorization: 'Bearer ' + token };
  const catalog = await page.request.get(origin + '/v1/projects/alpha/agents', { headers });
  expect(catalog.ok()).toBe(true);
  const { items } = await catalog.json() as { items: { ready: boolean | null }[] };
  const metrics = page.getByRole('region', { name: 'Workload readiness on this page' });
  const expected = [items.length, items.filter(row => row.ready === true).length,
    items.filter(row => row.ready === false).length, items.filter(row => row.ready == null).length];
  await expect(metrics.locator('strong')).toHaveText(expected.map(String));
  for (const mode of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' });
    for (const width of [1440, 768, 390, 320]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      if (width === 1440 || width === 390)
        await page.screenshot({ path: info.outputPath(`overview-${mode}-${width}.png`), fullPage: true });
    }
  }
  const menu = page.getByRole('button', { name: 'Menu' });
  await menu.click();
  await expect(page.getByRole('navigation', { name: 'Primary' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(menu).toBeFocused();
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.getByRole('link', { name: 'All agents' }).click();
  await expect(page.getByRole('heading', { name: 'Project agents' })).toBeVisible();
  await page.goto(origin + '/projects/alpha/agents?limit=1');
  await page.getByRole('link', { name: 'Next page' }).click();
  await page.getByRole('searchbox').fill('stale');
  await page.getByRole('button', { name: 'Filter' }).press('Enter');
  await expect(page.getByRole('link', { name: 'stale' })).toBeVisible();
  await page.getByRole('link', { name: 'stale' }).click();
  const staleDefinition = await page.request.get(origin + '/v1/projects/alpha/agents/stale', { headers });
  const staleStatus = await page.request.get(origin + '/v1/projects/alpha/agents/stale/status', { headers });
  expect(staleDefinition.ok()).toBe(true);
  expect(staleStatus.ok()).toBe(true);
  const definition = await staleDefinition.json();
  const status = await staleStatus.json();
  await expect(page.getByRole('region', { name: 'Configured workload' }).locator('dd').first()).toHaveText(definition.spec.framework);
  await expect(page.getByRole('region', { name: 'Controller observation' }).locator('dd').first()).toHaveText(String(status.generation));
  await expect(page.getByText('Awaiting status for current generation')).toBeVisible();
  await expect(page.getByText('Stale observation', { exact: true })).toBeVisible();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    await page.screenshot({ path: info.outputPath(`agent-overview-${width}.png`), fullPage: true });
  }
  await page.getByRole('link', { name: 'Releases', exact: true }).click();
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
  await page.goto(origin + '/projects');
  const picker = page.getByRole('region', { name: 'Your projects' });
  await expect(picker.getByRole('link')).toHaveCount(1);
  await expect(picker.getByRole('link', { name: 'alpha Open workspace' })).toBeVisible();
  await expect(picker.getByRole('link', { name: 'beta Open workspace' })).toHaveCount(0);
  expect((await page.request.get(origin + '/projects')).status()).toBe(401);
  const denied = await page.goto(origin + '/projects/beta/agents/shared/releases');
  expect(denied?.status()).toBe(403);
  await expect(page.getByRole('alert')).toHaveText('Your account does not have access to this project.');
  await expect(page.locator('details')).toHaveCount(0);
  expect((await page.goto(origin + '/projects/beta/overview'))?.status()).toBe(403);
  await expect(page.getByRole('alert')).toHaveText('Your account does not have access to this project.');
  await expect(page.getByRole('region', { name: 'Workload readiness on this page' })).toHaveCount(0);
  expect((await page.goto(origin + '/projects/beta/agents/shared/overview'))?.status()).toBe(403);
  await expect(page.getByRole('region', { name: 'Configured workload' })).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Controller observation' })).toHaveCount(0);
});
