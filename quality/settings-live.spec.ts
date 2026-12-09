import { expect, test } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { execFileSync } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const origin = process.env.PARADISE_SETTINGS_URL;
const directory = process.env.PARADISE_SETTINGS_DIR;
const namespace = process.env.PARADISE_SETTINGS_NS;
test.skip(!origin || !directory || !namespace, 'Requires the disposable operator settings installation');

test('review and apply project grants with two identities', async ({ page }) => {
  const path = origin + '/settings/alpha';
  const file = (name: string) => readFile(join(directory!, name), 'utf8');
  const alice = await file('alice.token');
  const bob = await file('bob.token');
  const { subject } = JSON.parse(await file('bob.identity'));
  const headers = { authorization: 'Bearer ' + alice, origin: origin! };
  const policy = () => {
    const raw = execFileSync('kubectl', ['-n', namespace!, 'get', 'configmap/settings-policy', '-o', 'json'], {encoding:'utf8'});
    return JSON.parse(JSON.parse(raw).data['projects.json']).projects;
  };
  const initial = policy();
  expect((await page.request.get(path, {headers:{authorization:'Bearer ' + bob}})).status()).toBe(403);
  expect((await page.request.get(origin + '/settings/beta', {headers})).status()).toBe(403);
  await page.route(origin + '/**', async route => route.continue({
    headers: { ...await route.request().allHeaders(), authorization: headers.authorization }
  }));
  await page.goto(path);
  await expect(page.getByText('internal-local · 2500 output tokens per day')).toBeVisible();
  await expect(page.getByText('Configured retention is 3600 seconds.')).toBeVisible();
  await page.setViewportSize({width:360,height:800});
  await page.getByLabel('Identity subject', {exact:true}).fill(subject);
  await page.getByLabel('Role', {exact:true}).selectOption('developer');
  await page.getByLabel('May approve runtime actions').check();
  await page.getByRole('button', {name:'Review change'}).press('Enter');
  const ticket = await page.locator('[name=ticket]').inputValue();
  const apply = {action:'apply', ticket, confirm:subject};
  expect((await page.request.post(path, {headers, form:{...apply, confirm:'wrong'}})).status()).toBe(409);
  expect((await page.request.post(path, {headers:{...headers,origin:'https://unrelated.invalid'}, form:apply})).status()).toBe(403);
  expect(policy()).toEqual(initial);
  // A concurrent administrator update invalidates this signed review.
  execFileSync('kubectl', ['-n',namespace!,'annotate','configmap/settings-policy','fixture-revision=changed']);
  expect((await page.request.post(path, {headers, form:apply})).status()).toBe(409);
  await page.goto(path);
  await page.getByLabel('Identity subject', {exact:true}).fill(subject);
  await page.getByLabel('Role', {exact:true}).selectOption('developer');
  await page.getByLabel('May approve runtime actions').check();
  await page.getByRole('button', {name:'Review change'}).press('Enter');
  const fresh = await page.locator('[name=ticket]').inputValue();
  await page.getByLabel('Confirm the exact identity subject').fill(subject);
  await page.getByRole('button', {name:'Apply membership change'}).press('Enter');
  await expect(page.getByRole('row').filter({hasText:subject})).toContainText('developer');
  const applied = policy();
  expect(applied.alpha.assignments).toEqual([{issuer:JSON.parse(await file('bob.identity')).issuer,subject,role:'developer',runtimeApprover:true}]);
  expect(applied.beta).toEqual(initial.beta);
  expect((await page.request.post(path, {headers, form:{...apply, ticket:fresh}, maxRedirects:0})).status()).toBe(303);
  expect((await new AxeBuilder({page}).analyze()).violations).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.getByLabel('Identity subject', {exact:true}).fill(subject);
  await page.getByLabel('Role', {exact:true}).selectOption('remove');
  await page.getByRole('button', {name:'Review change'}).press('Enter');
  await page.getByLabel('Confirm the exact identity subject').fill(subject);
  await page.getByRole('button', {name:'Apply membership change'}).press('Enter');
  await expect(page.getByText('No project members.')).toBeVisible();
  expect(policy()).toEqual(initial);
});
