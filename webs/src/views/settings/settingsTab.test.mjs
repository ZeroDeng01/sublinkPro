import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getSettingsTab } from './settingsTab.js';

test('only administrators can navigate directly to the backup tab', () => {
  assert.equal(getSettingsTab('backup', true), 8);
  assert.equal(getSettingsTab('backup', false), undefined);
});

test('settings shortcuts resolve existing destinations and ignore unknown targets', () => {
  assert.equal(getSettingsTab('globalNodeProcessing', false), 4);
  assert.equal(getSettingsTab('ai', false), 5);
  assert.equal(getSettingsTab('unknown', true), undefined);
  assert.equal(getSettingsTab(undefined, true), undefined);
});
