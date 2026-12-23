import assert from 'node:assert/strict';
import { test } from 'node:test';
import { DRAWER_STORAGE_KEY, getSavedDrawerOpen, saveDrawerOpen } from './menuStorage.js';

function createStorage(initial = {}) {
  const values = new Map(Object.entries(initial));

  return {
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, value)
  };
}

test('restores the saved sidebar state, including collapsed', () => {
  assert.equal(getSavedDrawerOpen(true, createStorage({ [DRAWER_STORAGE_KEY]: 'false' })), false);
  assert.equal(getSavedDrawerOpen(false, createStorage({ [DRAWER_STORAGE_KEY]: 'true' })), true);
});

test('uses the fallback when no valid sidebar state is saved', () => {
  assert.equal(getSavedDrawerOpen(false, createStorage()), false);
  assert.equal(getSavedDrawerOpen(true, createStorage({ [DRAWER_STORAGE_KEY]: '{invalid' })), true);
  assert.equal(getSavedDrawerOpen(false, createStorage({ [DRAWER_STORAGE_KEY]: '"open"' })), false);
  assert.equal(getSavedDrawerOpen(false, null), false);
});

test('falls back safely when browser storage cannot be read', () => {
  const storage = {
    getItem: () => {
      throw new Error('Storage access denied');
    }
  };

  assert.equal(getSavedDrawerOpen(false, storage), false);
});

test('persists boolean sidebar state and ignores storage write failures', () => {
  const storage = createStorage();

  saveDrawerOpen(false, storage);
  assert.equal(storage.getItem(DRAWER_STORAGE_KEY), 'false');

  saveDrawerOpen(true, storage);
  assert.equal(storage.getItem(DRAWER_STORAGE_KEY), 'true');

  assert.doesNotThrow(() =>
    saveDrawerOpen(true, {
      setItem: () => {
        throw new Error('Storage quota exceeded');
      }
    })
  );
});
