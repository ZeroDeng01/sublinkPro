import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  createAirportRetentionForm,
  getAirportHwidHeaderState,
  getAirportTestState,
  parseAirportPriority,
  parseAirportRetentionForm,
  withGeneratedAirportHwid
} from './utils.js';

test('airport retention defaults to off and uses 24 hours when enabled', () => {
  const form = createAirportRetentionForm();
  assert.deepEqual(parseAirportRetentionForm(form).policy, {
    delayMode: 'off',
    maxDelayMs: 0,
    speedMode: 'off',
    minSpeedMBps: 0,
    match: 'any',
    maxAgeHours: 24
  });
  assert.equal(parseAirportRetentionForm({ ...form, delayMode: 'passed' }).policy.maxAgeHours, 24);
});

test('airport retention edits unlimited validity and validates thresholds and hours', () => {
  const policy = { delayMode: 'below', maxDelayMs: 250, speedMode: 'above', minSpeedMBps: 1.25, match: 'all', maxAgeHours: 0 };
  const form = createAirportRetentionForm(policy);
  assert.deepEqual(parseAirportRetentionForm(form).policy, policy);
  assert.equal(parseAirportRetentionForm({ ...form, maxDelayMs: '2.5' }).error, 'delay');
  assert.equal(parseAirportRetentionForm({ ...form, minSpeedMBps: '' }).error, 'speed');
  assert.equal(parseAirportRetentionForm({ ...form, unlimited: false, maxAgeHours: '0' }).error, 'age');
  assert.equal(parseAirportRetentionForm({ ...form, unlimited: false, maxAgeHours: '36' }).policy.maxAgeHours, 36);
});

test('enabling X-HWID fills a blank header row and preserves other headers', () => {
  const blank = { key: '', value: '' };
  const custom = { key: 'X-Provider', value: 'custom' };
  const requestHeaders = [blank, custom];
  const generated = withGeneratedAirportHwid(requestHeaders);

  assert.equal(generated.length, 2);
  assert.equal(generated[0].key, 'X-HWID');
  assert.match(generated[0].value, /^[0-9a-f]{32}$/);
  assert.equal(generated[1], custom);
  assert.deepEqual(requestHeaders, [{ key: '', value: '' }, custom]);
  assert.equal(withGeneratedAirportHwid(generated), generated);
});

test('enabling X-HWID appends a new header when all rows are in use', () => {
  const custom = { key: 'X-Provider', value: 'custom' };
  const generated = withGeneratedAirportHwid([custom]);
  const anotherAirport = withGeneratedAirportHwid([]);

  assert.equal(generated.length, 2);
  assert.equal(generated[0], custom);
  assert.match(generated[1].value, /^[0-9a-f]{32}$/);
  assert.notEqual(generated[1].value, anotherAirport[0].value);
});

test('enabling X-HWID fills an existing empty HWID before a blank row', () => {
  const blank = { key: '', value: '' };
  const generated = withGeneratedAirportHwid([blank, { key: ' x-hwid ', value: ' ' }]);

  assert.equal(generated.length, 2);
  assert.equal(generated[0], blank);
  assert.equal(generated[1].key, 'X-HWID');
  assert.match(generated[1].value, /^[0-9a-f]{32}$/);
});

test('enabling X-HWID preserves a manually configured value and flags duplicate headers', () => {
  const existing = [{ key: 'x-HwId', value: 'provider-assigned' }];
  const duplicate = [...existing, { key: ' X-HWID ', value: '' }];

  assert.deepEqual(getAirportHwidHeaderState(existing), { insertionIndex: null, duplicate: false });
  assert.equal(withGeneratedAirportHwid(existing), existing);
  assert.deepEqual(getAirportHwidHeaderState(duplicate), { insertionIndex: null, duplicate: true });
  assert.equal(withGeneratedAirportHwid(duplicate), duplicate);
});

test('airport sort priority accepts signed integers and uses zero for a blank field', () => {
  assert.equal(parseAirportPriority(''), 0);
  assert.equal(parseAirportPriority('0'), 0);
  assert.equal(parseAirportPriority(' 10 '), 10);
  assert.equal(parseAirportPriority('-1'), -1);
  assert.equal(parseAirportPriority('-2147483648'), -2147483648);
  assert.equal(parseAirportPriority('2147483647'), 2147483647);
});

test('airport sort priority rejects invalid inputs and values outside the API range', () => {
  for (const value of ['1.5', '1e3', '-', 'abc', '-2147483649', '2147483648']) {
    assert.equal(parseAirportPriority(value), null, value);
  }
});

test('airport checks distinguish recorded failures from never tested nodes', () => {
  assert.equal(getAirportTestState({ hasTestedNodes: true, delayPassCount: 0, speedPassCount: 0 }, 2), 'tested');
  assert.equal(getAirportTestState({ hasTestedNodes: false, delayPassCount: 0, speedPassCount: 0 }, 2), 'untested');
  assert.equal(getAirportTestState(undefined, 2), 'untested');
});

test('zero nodes have a separate empty state', () => {
  assert.equal(getAirportTestState({ hasTestedNodes: false, delayPassCount: 0, speedPassCount: 0 }, 0), 'empty');
});

test('latency only, partial success and older successful responses retain pass counts', () => {
  assert.equal(getAirportTestState({ hasTestedNodes: true, delayPassCount: 1, speedPassCount: 0 }, 4), 'tested');
  assert.equal(getAirportTestState({ delayPassCount: 42, speedPassCount: 0 }, 45), 'tested');
  assert.equal(getAirportTestState({ delayPassCount: 0, speedPassCount: 1 }, 2), 'tested');
});
