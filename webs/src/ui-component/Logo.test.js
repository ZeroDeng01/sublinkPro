import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const lightLogo = readFileSync(new URL('../assets/images/logo.svg', import.meta.url), 'utf8');
const darkLogo = readFileSync(new URL('../assets/images/logo-dark.svg', import.meta.url), 'utf8');

test('each logo has its own palette without relying on a browser color-scheme query', () => {
  assert.doesNotMatch(lightLogo, /prefers-color-scheme/);
  assert.doesNotMatch(darkLogo, /prefers-color-scheme/);
  assert.deepEqual([...new Set(lightLogo.match(/fill="#[\da-f]+"/gi))], ['fill="#09898b"', 'fill="#405DDB"', 'fill="#172344"']);
  assert.deepEqual([...new Set(darkLogo.match(/fill="#[\da-f]+"/gi))], ['fill="#48d7c8"', 'fill="#8e9fff"', 'fill="#f2f5ff"']);
});

test('theme switching keeps the same logo shape and dimensions', () => {
  assert.equal(lightLogo.match(/<svg [^>]+>/)?.[0], darkLogo.match(/<svg [^>]+>/)?.[0]);
  assert.deepEqual(lightLogo.match(/\bd="[^"]+"/g), darkLogo.match(/\bd="[^"]+"/g));
});
