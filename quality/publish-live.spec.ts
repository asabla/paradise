import { expect, test } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const fixture = process.env.PARADISE_PUBLISH_FIXTURE;
const origin = 'http://127.0.0.1:13731';
test.skip(!fixture, 'Requires the project API, registry trust, OIDC and Kubernetes fixture');

test('review an immutable image and publish a new project Agent', async ({page}, info) => {
  const token = await readFile(join(fixture!, 'portal-access'), 'utf8');
  await page.route(origin + '/**', async route => route.continue({
    headers: {...await route.request().allHeaders(), authorization: 'Bearer ' + token}
  }));
  await page.goto(origin + '/projects/alpha/new');
  await page.getByText('Check a local build', {exact:true}).click();
  const receipt = page.getByLabel('Local build receipt');
  await receipt.setInputFiles(join(fixture!, 'build-failed.json'));
  await expect(page.getByRole('status')).toContainText('Local build failed');
  await receipt.setInputFiles(join(fixture!, 'build-ready.json'));
  await expect(page.getByRole('status')).toContainText('Local image built');
  await expect(page.getByLabel('Signed image digest')).toHaveValue('');
  await page.getByLabel('Agent name').fill('portal-example');
  await page.getByLabel('Framework').selectOption('custom');
  await page.getByLabel('Signed image digest').fill('failed-build:latest');
  await page.getByRole('button', {name:'Preview deployment'}).press('Enter');
  await expect(page.getByRole('alert')).toContainText('SHA-256 digest');
  await page.getByLabel('Signed image digest').fill(process.env.PARADISE_PUBLISH_IMAGE!);
  await page.getByRole('button', {name:'Preview deployment'}).press('Enter');
  await expect(page.getByRole('heading', {name:'Review deployment'})).toBeVisible();
  await expect(page.getByText(process.env.PARADISE_PUBLISH_IMAGE!, {exact:true})).toBeVisible();
  const verifyTicket = await page.locator('input[name=ticket]').inputValue();
  const call = (from:string,ticket:string) => page.request.post(origin+'/projects/alpha/new',{
    headers:{Origin:from,Authorization:'Bearer '+token},form:{action:'publish',ticket}
  });
  expect((await call('https://foreign.example.invalid',verifyTicket)).status()).toBe(403);
  expect((await call(origin,verifyTicket+'0')).status()).toBe(409);
  await page.setViewportSize({width:360,height:800});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  expect((await new AxeBuilder({page}).analyze()).violations).toEqual([]);
  await page.screenshot({path:info.outputPath('review.png'),fullPage:true});
  await page.getByRole('button', {name:'Publish Agent'}).press('Enter');
  await expect(page.getByRole('heading', {name:'Deployment submitted'})).toBeVisible();
  expect((await call(origin,verifyTicket)).status()).toBe(409);
});
