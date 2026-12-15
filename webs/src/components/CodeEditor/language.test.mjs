import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getEditorLanguage } from './language.js';

test('explicit file types work before typing and ignore URL queries', () => {
  assert.equal(getEditorLanguage('', 'https://example.org/rules/CN.YML?rev=2#test'), 'yaml');
  for (const filename of ['script.js', 'module.mjs', 'module.cjs', 'user.pac']) {
    assert.equal(getEditorLanguage('', filename), 'javascript');
  }
  assert.equal(getEditorLanguage('// comment', 'config.jsonc'), 'json');
});

test('recognize common pasted configurations without interpreting prose as code', () => {
  assert.equal(getEditorLanguage('# Clash\npayload:\n  - example.com', 'rules.txt'), 'yaml');
  assert.equal(getEditorLanguage('[General]\nloglevel = info', 'surge.conf'), 'ini');
  assert.equal(getEditorLanguage('[{"name":"a"}]'), 'json');
  assert.equal(getEditorLanguage('function main(config) {}'), 'javascript');
  assert.equal(getEditorLanguage('DOMAIN-SUFFIX,example.com'), 'sublink');
  assert.equal(getEditorLanguage('下次更新后检查'), 'plaintext');
});
