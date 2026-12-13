const extensions = {
  yaml: 'yaml',
  yml: 'yaml',
  json: 'json',
  jsonc: 'json',
  json5: 'json',
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  pac: 'javascript',
  ini: 'ini',
  sgmodule: 'ini',
  properties: 'ini',
  md: 'markdown',
  xml: 'xml',
  html: 'html',
  htm: 'html',
  css: 'css',
  hosts: 'sublink'
};

export function getEditorLanguage(value, filename = '') {
  const extension = filename
    .split(/[?#]/, 1)[0]
    .match(/\.(\w+)$/)?.[1]
    .toLowerCase();
  if (Object.hasOwn(extensions, extension)) return extensions[extension];

  // 无后缀和 .txt、.conf 等通用文件只看开头，避免输入时反复解析整份规则。
  const sample = (value || '')
    .slice(0, 2048)
    .replace(/^[ \t]*(?:#|;|\/\/).*$/gm, '')
    .trimStart();
  if (/^\{(?!\{)|^\[\s*(?:["{[\]\d-]|true\b|false\b|null\b)/.test(sample)) return 'json';
  if (/^\[[^\]\n]+\]/.test(sample)) return 'ini';
  if (/^(?:function\s|(?:export\s+)?(?:const|let|var)\s|export default\b|import\s)/.test(sample)) return 'javascript';
  if (/^(?:---\s|-\s|[\w.-]+:(?:\s|$))/.test(sample)) return 'yaml';
  if (/^[\w.-]+\s*=/.test(sample) || /^(conf|cfg|config|toml)$/.test(extension)) return 'ini';
  if (['list', 'rule', 'rules', 'ruleset'].includes(extension)) return 'sublink';
  if (/^(?:[A-Z][A-Z0-9-]+,|[\w+-]+:\/\/|(?:\d{1,3}\.){3}\d|[\w.-]+\s+[\da-f:.]*[.:])/i.test(sample)) return 'sublink';
  return 'plaintext';
}
