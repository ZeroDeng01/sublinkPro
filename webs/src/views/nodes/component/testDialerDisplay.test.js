import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getTestDialerDisplay } from './testDialerDisplay.js';

const t = (key, params) => (params ? `${key} #${params.id}` : key);

test('a test-only dialer displays its effective name', () => {
  assert.equal(getTestDialerDisplay(7, [{ EffectiveName: 'Current name', Name: 'Older name' }], null, t), 'Current name');
  assert.equal(getTestDialerDisplay(7, [{ Name: 'Saved name' }], null, t), 'Saved name');
  assert.equal(getTestDialerDisplay(7, [{}], null, t), 'nodes.details.values.unnamedDialer #7');
});

test('a test-only dialer distinguishes loading, a missing target, and a failed lookup', () => {
  assert.equal(getTestDialerDisplay(7, undefined, null, t), 'nodes.dialer.loading');
  assert.equal(getTestDialerDisplay(7, [], null, t), 'nodes.details.values.dialerUnavailable #7');
  assert.equal(getTestDialerDisplay(7, undefined, new Error('Offline'), t), 'nodes.details.values.dialerLookupFailed #7');
  assert.equal(getTestDialerDisplay(undefined, undefined, null, t), 'common.none');
});
