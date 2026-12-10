import {expect, test} from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import {readFile} from 'node:fs/promises';

const file = process.env.PARADISE_ROLLBACK_TOKEN;
const target = process.env.PARADISE_ROLLBACK_TARGET;
const origin = 'http://127.0.0.1:13731';
test.skip(!file || !target, 'Requires two signed, ready releases and a current gate decision');
test('review a previous release and restore new traffic', async ({page}) => {
  const token = (await readFile(file!, 'utf8')).trim();
  await page.route(origin+'/**', async route=>route.continue({headers:{...await route.request().allHeaders(),authorization:'Bearer '+token}}));
  await page.goto(origin+'/projects/alpha/agents/traffic/releases');
  await expect(page.locator('[data-rollback]').getByRole('status')).toContainText('Routing revision 3');
  await page.getByRole('button',{name:'Review rollback'}).press('Enter');
  await page.getByLabel('Confirm the target release UID').fill('wrong');
  await expect(page.getByRole('button',{name:'Apply rollback'})).toBeDisabled();
  await page.getByRole('button',{name:'Cancel review'}).press('Enter');
  await page.getByRole('button',{name:'Review rollback'}).press('Enter');
  await page.getByLabel('Confirm the target release UID').fill(target!);
  await page.setViewportSize({width:360,height:800});
  expect((await new AxeBuilder({page}).analyze()).violations).toEqual([]);
  await page.getByRole('button',{name:'Apply rollback'}).press('Enter');
  await expect(page.locator('[data-rollback]').getByRole('status')).toContainText('Rollback accepted. Routing revision 4');
  await expect(page.locator('[data-rollback]').getByRole('status')).toContainText(target!);
});
