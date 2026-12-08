import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

for (const mode of ['light', 'dark'] as const) {
  for (const width of [320, 1280]) {
    test(`navigate the portal at ${width}px in ${mode} mode`, async ({ page }, testInfo) => {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' });
      await page.goto('/');
      const search = page.getByRole('searchbox', { name: 'Search profiles' });
      await expect(search).toBeEnabled();
      await expect(page.locator('html')).toHaveCSS('color-scheme', mode);
      const navigation = page.getByRole('navigation', { name: 'Primary' });
      if (width === 320) {
        await expect(navigation).toBeHidden();
        await expect(page.getByRole('button', { name: 'Menu' })).toBeVisible();
      } else {
        const sidebar = await navigation.boundingBox();
        const content = await page.getByRole('main').boundingBox();
        expect(sidebar && content && sidebar.x + sidebar.width <= content.x).toBe(true);
        await expect(page.getByRole('button', { name: 'Menu' })).toBeHidden();
      }
      await page.keyboard.press('Tab');
      await expect(page.getByText('Skip to content')).toBeFocused();
      await page.keyboard.press('Enter');
      await expect(page.getByRole('main')).toBeFocused();
      await page.keyboard.press('Tab');
      await expect(search).toBeFocused();
      await page.keyboard.type('langgraph');
      await expect(page.getByRole('status')).toHaveText('1 profile');
      await page.keyboard.press('Tab');
      await page.keyboard.press('Tab');
      const profile = page.getByRole('button', { name: 'langgraph' });
      await expect(profile).toBeFocused();
      await page.keyboard.press('Enter');
      await expect(page.getByRole('dialog', { name: 'langgraph' })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Close' })).toBeFocused();
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      await page.keyboard.press('Escape');
      await expect(profile).toBeFocused();
      await search.fill('no-matching-profile');
      await expect(page.getByRole('status')).toHaveText('No matching profiles.');
      await search.fill('');
      await page.getByRole('combobox', { name: 'Category', exact: true }).selectOption('custom');
      await expect(page.getByRole('status')).toHaveText('1 profile');
      await page.getByRole('combobox', { name: 'Category', exact: true }).selectOption('');
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
      const hasOverflow = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
      expect(hasOverflow).toBe(false);
      await page.screenshot({ path: testInfo.outputPath(`portal-${mode}-${width}.png`), fullPage: true });

      if (width === 320) {
        const menu = page.getByRole('button', { name: 'Menu' });
        await menu.focus();
        await page.keyboard.press('Enter');
        await expect(menu).toHaveAttribute('aria-expanded', 'true');
        await page.keyboard.press('Escape');
        await expect(menu).toBeFocused();
        await page.keyboard.press('Enter');
      }
      await page.getByRole('link', { name: 'Deployment contract' }).click();
      await expect(page.getByRole('heading', { name: 'Deployment contract' })).toBeVisible();
      await expect(page.getByText('agents.paradise.dev/v1alpha1')).toBeVisible();
    });
  }
}

test('show loading and recover when the catalog is unavailable', async ({ page }) => {
  let resume!: () => void;
  const gate = new Promise<void>(resolve => { resume = resolve; });
  await page.route('**/catalog/frameworks.json', async route => {
    await gate;
    await route.fulfill({ status: 503 });
  });
  await page.goto('/frameworks');
  await expect(page.getByRole('status')).toHaveText('Loading profiles…');
  resume();
  await expect(page.getByRole('status')).toHaveText('Could not load framework profiles.');
  await page.unroute('**/catalog/frameworks.json');
  await page.getByRole('button', { name: 'Retry' }).click();
  await expect(page.getByRole('searchbox')).toBeFocused();
  await expect(page.getByRole('button', { name: 'custom' })).toBeVisible();
});
