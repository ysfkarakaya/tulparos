import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { backupTarget, PANEL } from '../src/backupSelection.ts';

test('explicit panel selection survives domain refresh', () => {
  for (const domain of ['', 'customer-a', 'customer-b']) {
    assert.deepEqual(backupTarget(PANEL, domain, true), { selection: PANEL, requestDomain: '' });
  }
});

test('only an explicit administrator choice requests the whole panel', () => {
  assert.equal(backupTarget(PANEL, 'site', false).requestDomain, null);
  assert.equal(backupTarget(null, '', true).requestDomain, null);
  assert.equal(backupTarget(null, 'site', true).requestDomain, 'site');
  assert.equal(backupTarget('other', 'site', false).requestDomain, 'other');
});

test('both languages describe the backup scope and identify the DDNS target', () => {
  for (const locale of ['tr', 'en']) {
    const { ops } = JSON.parse(readFileSync(new URL('../src/locales/' + locale + '.json', import.meta.url)));
    assert.ok(ops.panel && ops.coverage.includes('SQL'));
    assert.ok(ops.ddns.includes('{{name}}'));
  }
});
