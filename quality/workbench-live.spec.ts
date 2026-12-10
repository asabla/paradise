import { expect, test } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const fixture = process.env.PARADISE_WORKBENCH_FIXTURE;
const origin = 'http://127.0.0.1:13222';
const runtime = 'http://127.0.0.1:13224';
const prefix = '/workbench/runtime/alpha/shared';
test.skip(!fixture, 'Requires Keycloak, Kubernetes and the configured reference runtime');

test('submit an explicit runtime test and read its owner-bound result', async ({page}, info) => {
  const developer = (await readFile(join(fixture!, 'bob.token'), 'utf8')).trim();
  const viewer = (await readFile(join(fixture!, 'alice.token'), 'utf8')).trim();
  const path = origin + '/projects/alpha/agents/shared/test';
  expect((await page.request.get(path, {headers:{Authorization:'Bearer '+viewer}})).status()).toBe(403);
  expect((await page.request.get(origin+'/projects/alpha/agents/stale/test', {headers:{Authorization:'Bearer '+developer}})).status()).toBe(404);
  let submits=0;
  // Gateway fixture: route the exact configured prefix to the real runtime.
  // The browser code never sees the token. The actual runtime authenticates
  // and authorizes every request; no response data is synthesized here.
  await page.route(origin+'/**', async route => {
    const request=route.request(), url=new URL(request.url());
    if (url.pathname.startsWith(prefix+'/')) {
      if(request.method()==='POST'){
        expect(request.headers()['origin']).toBe(origin);
        submits++;
      }
      const response=await route.fetch({url:runtime+url.pathname.slice(prefix.length)+url.search,headers:{...await request.allHeaders(),authorization:'Bearer '+developer},maxRedirects:0});
      await route.fulfill({response});
    } else {
      await route.continue({headers:{...await request.allHeaders(),authorization:'Bearer '+developer}});
    }
  });
  await page.goto(origin+'/projects/alpha/agents/shared/overview');
  await page.getByRole('link',{name:'Test run',exact:true}).click();
  await expect(page.getByRole('button',{name:'Run test'})).toBeEnabled();
  await page.getByLabel('Execution profile').selectOption('job');
  await page.getByLabel('JSON input').fill('{"value":"hello"}');
  await page.getByRole('button',{name:'Run test'}).click();
  await expect(page.locator('[data-run]')).toHaveText(/^[0-9a-f-]{36}$/);
  const run=(await page.locator('[data-run]').textContent())!;
  await expect.poll(async()=>{
    await page.getByRole('button',{name:'Refresh run'}).click();
    return await page.locator('[data-state]').textContent();
  }).toBe('completed');
  await expect(page.locator('[data-result]')).toContainText('hello');
  expect(submits).toBe(1);
  const response = await page.request.get(runtime+'/runtime/v1/projects/alpha/runs/'+run,{headers:{Authorization:'Bearer '+developer}});
  expect(response.ok()).toBe(true);
  expect((await response.json()).result.value).toBe('hello');
  expect((await page.request.get(runtime+'/runtime/v1/projects/alpha/runs/'+run,{headers:{Authorization:'Bearer '+viewer}})).status()).toBe(403);
  await page.setViewportSize({width:1440,height:900});
  await page.screenshot({path:info.outputPath('runtime-workbench-desktop.png'),fullPage:true});
  await page.setViewportSize({width:390,height:800});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  expect((await new AxeBuilder({page}).analyze()).violations).toEqual([]);
  await page.screenshot({path:info.outputPath('runtime-workbench.png'),fullPage:true});
  await page.reload();
  await page.getByLabel('Run ID',{exact:true}).fill(run);
  await page.getByRole('button',{name:'Open run'}).click();
  await expect(page.locator('[data-result]')).toContainText('hello');
  expect(submits).toBe(1);
});
