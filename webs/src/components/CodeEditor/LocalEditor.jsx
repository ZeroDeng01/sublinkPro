import Editor, { DiffEditor, loader } from '@monaco-editor/react';
import * as monaco from 'monaco-editor/editor/editor.api.js';
import 'monaco-editor/features/register.all.js';
import 'monaco-editor/languages/definitions/yaml/register.js';
import 'monaco-editor/languages/definitions/ini/register.js';
import 'monaco-editor/languages/definitions/javascript/register.js';
import 'monaco-editor/languages/features/typescript/register.js';
import 'monaco-editor/languages/definitions/markdown/register.js';
import 'monaco-editor/languages/definitions/xml/register.js';
import 'monaco-editor/languages/definitions/html/register.js';
import 'monaco-editor/languages/definitions/css/register.js';
import { createTokenizationSupport } from 'monaco-editor/languages/features/json/tokenization.js';
import EditorWorker from 'monaco-editor/editor/editor.worker.js?worker';
import TypeScriptWorker from 'monaco-editor/languages/features/typescript/ts.worker.js?worker';

// Monaco 的 JavaScript 语法诊断由 TypeScript 语言服务提供。
self.MonacoEnvironment = {
  getWorker: (_, label) => (label === 'javascript' || label === 'typescript' ? new TypeScriptWorker() : new EditorWorker())
};

// 只做语法着色，不对包含模板占位符的 JSON 启用校验或格式化。
monaco.languages.register({ id: 'json' });
monaco.languages.setTokensProvider('json', createTokenizationSupport(true));

// 国家规则、Hosts 和分流列表是逐行的自定义格式，不按 YAML 解析。
monaco.languages.register({ id: 'sublink' });
monaco.languages.setMonarchTokensProvider('sublink', {
  tokenizer: {
    root: [
      [/#.*$/, 'comment'],
      [/^(\s*[A-Za-z]{2}\s+)(\S+\s+)/, ['type', 'string']],
      [/^[\w+-]+:\/\//, 'keyword'],
      [/^[\w.-]+(?=\s|,)/, 'type'],
      [/\b(?:true|false|enabled|disabled)\b/, 'keyword'],
      [/(?:\d{1,3}\.){3}\d{1,3}(?:\/\d+)?|[\da-fA-F]*:[\da-fA-F:]+(?:\/\d+)?|-?\d+/, 'number'],
      [/\\.|[|^$*+?()[\]{}]/, 'keyword'],
      [/[^#\s|^$*+?()[\]{}\\,]+/, 'string']
    ]
  }
});

loader.config({ monaco });

export { DiffEditor };
export default Editor;
