import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

const { color } = JSON.parse(readFileSync('../design/tokens.json', 'utf8')) as {
  color: Record<'light' | 'dark', Record<string, string>>;
};

for (const theme of ['light', 'dark'] as const) {
  test(`brand review follows system and explicit theme in ${theme} mode`, async ({ page }, testInfo) => {
    const assets: Record<string, string> = {
      '/': 'brand/review.html',
      '/tokens.css': 'tokens.css',
      '/review.css': 'brand/review.css',
      '/mark.svg': 'brand/mark.svg',
      '/mark-dark.svg': 'brand/mark-dark.svg'
    };
    await page.route('http://paradise.test/**', route => {
      const asset = assets[new URL(route.request().url()).pathname];
      return asset
        ? route.fulfill({ path: resolve('../design', asset) })
        : route.fulfill({ status: 404 });
    });
    await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
    await page.goto('http://paradise.test/');
    await expect(page.locator('html')).toHaveCSS('color-scheme', theme);
    await expect(page.locator('html')).toHaveCSS('--paradise-motion-standard', '0ms');
    const palette = await page.locator('html').evaluate((element, names) => {
      const styles = getComputedStyle(element);
      return Object.fromEntries(names.map(name => {
        const token = name.replace(/[A-Z]/g, letter => '-' + letter.toLowerCase());
        return [name, styles.getPropertyValue('--paradise-' + token).trim()];
      }));
    }, Object.keys(color[theme]));
    expect(palette).toEqual(color[theme]);
    const marks = page.getByRole('img', { name: 'Paradise garden gate' });
    await expect(marks).toHaveCount(3);
    const sizes = [16, 24, 48];
    for (const [index, size] of sizes.entries()) {
      await expect(marks.nth(index)).toHaveCSS('width', `${size}px`);
      await expect(marks.nth(index)).toHaveCSS('height', `${size}px`);
      await expect(marks.nth(index)).toHaveJSProperty('complete', true);
      expect(await marks.nth(index).evaluate(img => (img as HTMLImageElement).naturalWidth)).toBeGreaterThan(0);
    }
    await expect(marks.first()).toHaveAttribute('src', theme === 'dark' ? 'mark-dark.svg' : 'mark.svg');
    const result = await new AxeBuilder({ page }).analyze();
    expect(result.violations).toEqual([]);

    await page.screenshot({ path: testInfo.outputPath(`brand-${theme}.png`), fullPage: true });

    const override = theme === 'dark' ? 'light' : 'dark';
    await page.getByRole('radio', { name: override === 'dark' ? 'Dark' : 'Light', exact: true }).check();
    await expect(page.locator('html')).toHaveCSS('color-scheme', override);
    await expect(marks.first()).toHaveAttribute('src', override === 'dark' ? 'mark-dark.svg' : 'mark.svg');
  });
}
