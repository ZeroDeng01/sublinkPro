import { lazy, Suspense, useId } from 'react';
import PropTypes from 'prop-types';
import Box from '@mui/material/Box';
import FormControl from '@mui/material/FormControl';
import FormLabel from '@mui/material/FormLabel';
import FormHelperText from '@mui/material/FormHelperText';
import useMediaQuery from '@mui/material/useMediaQuery';
import CircularProgress from '@mui/material/CircularProgress';
import { getEditorLanguage } from './language';
import YamlWorker from './yaml.worker.js?worker';

const Editor = lazy(() => import('./LocalEditor'));
const Diff = lazy(() => import('./LocalEditor').then((module) => ({ default: module.DiffEditor })));

// 规则集可通过改名或导入切换语言，只有 YAML 模式需要解析。
export function setupYamlDiagnostics(editor, monaco) {
  const model = editor.getModel();
  let worker;
  let timer;

  function stop() {
    clearTimeout(timer);
    worker?.terminate();
    worker = undefined;
  }

  function validate() {
    clearTimeout(timer);
    if (!worker) return;
    timer = setTimeout(() => worker.postMessage({ version: model.getVersionId(), text: model.getValue() }), 400);
  }

  function changeLanguage() {
    stop();
    monaco.editor.setModelMarkers(model, 'yaml', []);
    if (model.getLanguageId() !== 'yaml') return;

    worker = new YamlWorker();
    worker.onmessage = ({ data }) => {
      // 解析期间可能已继续输入，旧结果不能覆盖当前内容。
      if (data.version !== model.getVersionId()) return;
      const markers = data.errors.map(({ offset, message }) => {
        const { lineNumber, column } = model.getPositionAt(offset);
        return {
          severity: monaco.MarkerSeverity.Error,
          message,
          startLineNumber: lineNumber,
          startColumn: column,
          endLineNumber: lineNumber,
          endColumn: model.getLineMaxColumn(lineNumber)
        };
      });
      monaco.editor.setModelMarkers(model, 'yaml', markers);
    };
    validate();
  }

  model.onDidChangeContent(validate);
  model.onDidChangeLanguage(changeLanguage);
  model.onWillDispose(stop);
  changeLanguage();
}

export default function CodeEditor({ diff = false, height = '350px', theme = 'vs-dark', options, ...props }) {
  const compact = useMediaQuery((theme) => theme.breakpoints.down('md'));
  const Component = diff ? Diff : Editor;

  return (
    <Suspense
      fallback={
        <Box sx={{ height, display: 'grid', placeItems: 'center' }}>
          <CircularProgress />
        </Box>
      }
    >
      <Component
        height={height}
        theme={theme}
        options={{
          minimap: { enabled: !compact },
          fontSize: compact ? 12 : 14,
          lineNumbers: 'on',
          lineNumbersMinChars: compact ? 3 : 5,
          wordWrap: 'on',
          automaticLayout: true,
          scrollBeyondLastLine: false,
          ...options
        }}
        {...props}
      />
    </Suspense>
  );
}

CodeEditor.propTypes = {
  diff: PropTypes.bool,
  height: PropTypes.oneOfType([PropTypes.string, PropTypes.number]),
  theme: PropTypes.string,
  options: PropTypes.object
};

export function TextBlockEditor({
  label,
  ariaLabel = label,
  helperText,
  required,
  readOnly,
  placeholder,
  height = 140,
  language,
  filename,
  onMount,
  value,
  onChange,
  sx
}) {
  const helpId = useId();
  return (
    <FormControl
      fullWidth
      role="group"
      required={required}
      aria-label={ariaLabel}
      aria-describedby={helperText ? helpId : undefined}
      sx={sx}
    >
      {label && (
        <FormLabel component="span" sx={{ fontSize: '0.875rem', mb: 0.75 }}>
          {label}
        </FormLabel>
      )}
      <Box
        sx={{
          minWidth: 0,
          border: 1,
          borderRadius: 1,
          overflow: 'hidden',
          borderColor: 'divider',
          '& .monaco-editor .editorPlaceholder': { color: 'var(--vscode-editorLineNumber-activeForeground)' },
          '&:focus-within': { borderColor: 'primary.main' }
        }}
      >
        <CodeEditor
          height={height}
          language={language || getEditorLanguage(value, filename)}
          onMount={onMount}
          value={value}
          onChange={onChange}
          options={{
            ariaLabel,
            ariaRequired: required,
            readOnly,
            domReadOnly: readOnly,
            renderValidationDecorations: 'on',
            tabFocusMode: true,
            autoIndentOnPaste: false,
            placeholder,
            renderLineHighlightOnlyWhenFocus: true,
            padding: { top: 8, bottom: 8 },
            lineNumbersMinChars: 3,
            scrollbar: { alwaysConsumeMouseWheel: false }
          }}
        />
      </Box>
      {helperText && <FormHelperText id={helpId}>{helperText}</FormHelperText>}
    </FormControl>
  );
}

TextBlockEditor.propTypes = {
  label: PropTypes.string,
  ariaLabel: PropTypes.string,
  language: PropTypes.string,
  filename: PropTypes.string,
  onMount: PropTypes.func,
  helperText: PropTypes.node,
  required: PropTypes.bool,
  readOnly: PropTypes.bool,
  placeholder: PropTypes.string,
  height: PropTypes.oneOfType([PropTypes.number, PropTypes.string]),
  value: PropTypes.string,
  onChange: PropTypes.func,
  sx: PropTypes.object
};
