import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { chromium } from 'playwright-core';

const browser = await chromium.launch({ channel: 'chrome' });
try {
  const page = await browser.newPage({ baseURL: 'http://127.0.0.1:9090', locale: 'tr-TR' });
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  await page.goto('/');
  await page.locator('form input').first().fill('paneladmin');
  await page.locator('form input[type=email]').fill('admin@example.test');
  await page.locator('form input[type=password]').fill('Test!4' + randomUUID());
  await page.locator('form input[type=checkbox]').check();
  const setup = page.waitForResponse(r => r.url().endsWith('/api/v1/auth/setup'));
  await page.locator('form button[type=submit]').click();
  assert.ok((await setup).ok(), 'setup failed');
  await page.locator('main[data-page]').waitFor();
  for (const [width, height] of [[1440, 900], [390, 844]]) {
    await page.setViewportSize({ width, height });
    const loaded = page.waitForResponse(r => r.url().endsWith('/api/v1/backups'));
    await page.goto('/backups');
    assert.ok((await loaded).ok(), 'backups API failed');
    await page.locator('main[data-page=backups] form button[type=submit]').first().waitFor();
    if (width === 1440) {
      const form = page.locator('main[data-page=backups] form').first();
      await form.locator('[aria-haspopup=listbox]').first().click();
      await page.getByRole('option', { name: /Panel ve siteler|Panel and sites/i }).click();
      const created = page.waitForResponse(r => r.url().endsWith('/api/v1/backups') && r.request().method() === 'POST');
      await form.locator('button[type=submit]').click();
      const result = await created;
      assert.equal(result.request().postDataJSON().domain_id, '');
      assert.ok(result.ok(), 'panel backup creation returned ' + result.status());
      await form.getByText(/Panel ve siteler|Panel and sites/i).first().waitFor();
      console.log('Panel-wide backup request and creation passed');
    }
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), 'page overflow');
    console.log('Backup page passed at width', width);
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
