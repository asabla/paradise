import { readFileSync } from 'node:fs';
import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

const css = readFileSync('../design/tokens.css', 'utf8');

for (const theme of ['light', 'dark'] as const) {
  test(`accessible brand assets in ${theme} mode`, async ({ page }) => {
    const asset = theme === 'dark' ? 'mark-dark.svg' : 'mark.svg';
    const mark = readFileSync(`../design/brand/${asset}`, 'utf8');
    // Use a document URL so axe can inspect every frame.
    await page.route('http://paradise.test/', route => route.fulfill({
      contentType: 'text/html',
      body: `<!doctype html><html lang="en"><title>Paradise</title><style>${css}
        body { color: var(--paradise-text); background: var(--paradise-canvas); }
        svg { width: 48px; height: 48px; }
        </style><main><h1>Paradise</h1>${mark}</main></html>`
    }));
    await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
    await page.goto('http://paradise.test/');
    await expect(page.getByRole('img', { name: 'Paradise garden gate' })).toBeVisible();
    await expect(page.locator('html')).toHaveCSS('color-scheme', theme);
    await expect(page.locator('html')).toHaveCSS('--paradise-motion-standard', '0ms');
    const result = await new AxeBuilder({ page }).analyze();
    expect(result.violations).toEqual([]);
  });
}
