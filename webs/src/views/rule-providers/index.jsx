import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  IconButton,
  LinearProgress,
  MenuItem,
  Paper,
  Snackbar,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  Typography,
  useMediaQuery
} from '@mui/material';
import { useTheme } from '@mui/material/styles';
import AddIcon from '@mui/icons-material/Add';
import RefreshIcon from '@mui/icons-material/Refresh';
import EditIcon from '@mui/icons-material/Edit';
import DeleteIcon from '@mui/icons-material/Delete';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import UploadFileIcon from '@mui/icons-material/UploadFile';
import MainCard from 'ui-component/cards/MainCard';
import {
  getRuleProviders,
  getRuleProvider,
  addRuleProvider,
  updateRuleProvider,
  deleteRuleProvider,
  refreshRuleProvider,
  refreshAllRuleProviders
} from 'api/ruleProviders';
import { getSystemDomain } from 'api/settings';
import { copyText } from 'utils/clipboard';
import { formatDateTime, formatNumber } from 'i18n/locales';
import GitHubProxySettings from './components/GitHubProxySettings';

function inferContentKind(value) {
  let path = value;
  if (/^https?:/i.test(value)) {
    try {
      path = new URL(value).pathname;
    } catch {
      return null;
    }
  }
  const extension = path.split('.').pop().toLowerCase();
  if (extension === 'mrs') return 'binary';
  return [
    'txt',
    'yaml',
    'yml',
    'json',
    'js',
    'list',
    'conf',
    'ini',
    'csv',
    'toml',
    'xml',
    'md',
    'html',
    'htm',
    'css',
    'cfg',
    'config',
    'jsonc',
    'json5',
    'pac',
    'sgmodule',
    'module',
    'plugin',
    'snippet',
    'rule',
    'rules',
    'ruleset',
    'properties',
    'hosts'
  ].includes(extension)
    ? 'text'
    : null;
}

const newForm = () => ({
  name: '',
  display_name: '',
  source: 'remote',
  remote_url: '',
  refresh_minutes: 360,
  content_kind: 'text',
  content: ''
});

export default function RuleProvidersPage() {
  const { t, i18n } = useTranslation();
  const theme = useTheme();
  const mobile = useMediaQuery(theme.breakpoints.down('md'));
  const language = i18n.resolvedLanguage || i18n.language;
  const [items, setItems] = useState([]);
  const [systemDomain, setSystemDomain] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [search, setSearch] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState(null);
  const [form, setForm] = useState(null);
  const [deleting, setDeleting] = useState(null);
  const [batch, setBatch] = useState(null);
  const [batchRunning, setBatchRunning] = useState(false);
  const [formError, setFormError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [response, domainResponse] = await Promise.all([getRuleProviders(), getSystemDomain()]);
      setItems(response.data);
      setSystemDomain(domainResponse.data?.systemDomain || '');
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  const filtered = useMemo(
    () => items.filter((item) => `${item.name} ${item.display_name}`.toLowerCase().includes(search.toLowerCase())),
    [items, search]
  );
  const remoteCount = items.filter((item) => item.source === 'remote').length;
  // 与订阅地址一致：优先使用应用配置，不将管理页面域名误当作客户端下载地址。
  const serverUrl = (systemDomain || window.location.origin).replace(/\/+$/, '');
  const downloadURL = (name) => `${serverUrl}/ruleset/${encodeURIComponent(name)}`;
  const updateField = (key) => (event) => setForm((value) => ({ ...value, [key]: event.target.value }));
  const date = (value) => (value ? formatDateTime(value, language, { dateStyle: 'medium', timeStyle: 'short' }) : t('ruleProviders.never'));

  const edit = async (item) => {
    setBusy(true);
    setFormError('');
    try {
      const response = await getRuleProvider(item.id);
      setForm({
        ...response.data,
        content_kind: response.data.content_kind || 'text',
        original_kind: response.data.content_kind || 'text',
        kind_selected: true
      });
    } catch (err) {
      setNotice({ severity: 'error', text: err.message });
    } finally {
      setBusy(false);
    }
  };

  const save = async (event) => {
    event.preventDefault();
    setBusy(true);
    setFormError('');
    try {
      const payload = { ...form, refresh_minutes: form.source === 'remote' ? Number(form.refresh_minutes) : 0 };
      delete payload.file;
      delete payload.original_kind;
      delete payload.kind_selected;
      delete payload.text_loaded;
      if (form.source === 'remote' || form.content_kind === 'binary') delete payload.content;
      if (
        form.source === 'manual' &&
        form.content_kind === 'binary' &&
        !form.file &&
        (!form.id || form.original_kind !== 'binary' || form.content_available === false)
      ) {
        throw new Error(t('ruleProviders.fileRequired'));
      }
      let data = payload;
      if (form.source === 'manual' && form.content_kind === 'binary' && form.file) {
        data = new FormData();
        data.append('metadata', JSON.stringify(payload));
        data.append('file', form.file);
      }
      const response = await (form.id ? updateRuleProvider(data) : addRuleProvider(data));
      const fetchError = response.data.last_fetch_error;
      setForm(null);
      setNotice({
        severity: fetchError ? 'warning' : 'success',
        text: fetchError ? t('ruleProviders.savedFetchFailed', { error: fetchError }) : t('ruleProviders.saved')
      });
      await load();
    } catch (err) {
      setFormError(err.message);
    } finally {
      setBusy(false);
    }
  };

  const refresh = async (item) => {
    setBusy(true);
    try {
      await refreshRuleProvider(item.id);
      setNotice({ severity: 'success', text: t('ruleProviders.refreshed', { name: item.name }) });
    } catch (err) {
      setNotice({ severity: 'error', text: err.message });
    } finally {
      await load();
      setBusy(false);
    }
  };

  const refreshAll = async () => {
    setBusy(true);
    setBatch(null);
    setBatchRunning(true);
    try {
      const response = await refreshAllRuleProviders();
      setBatch(response.data);
    } catch (err) {
      setNotice({ severity: 'error', text: err.message });
    } finally {
      await load();
      setBusy(false);
      setBatchRunning(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    try {
      await deleteRuleProvider(deleting.id);
      setDeleting(null);
      setNotice({ severity: 'success', text: t('ruleProviders.deleted') });
      await load();
    } catch (err) {
      setNotice({ severity: 'error', text: err.message });
    } finally {
      setBusy(false);
    }
  };

  const importFile = async (event) => {
    const file = event.target.files[0];
    event.target.value = '';
    if (!file) return;
    try {
      if (file.size > 4 * 1024 * 1024) throw new Error(t('ruleProviders.fileTooLarge'));
      setFormError('');
      const kind = form.kind_selected ? form.content_kind : inferContentKind(file.name) || form.content_kind;
      if (kind === 'binary') {
        if (!file.size) throw new Error(t('ruleProviders.emptyFile'));
        setForm((value) => ({ ...value, content_kind: 'binary', file, text_loaded: false, name: value.name || file.name }));
        return;
      }
      setForm((value) => ({ ...value, file, text_loaded: false }));
      const bytes = await file.arrayBuffer();
      let content;
      try {
        content = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
      } catch {
        throw new Error(t('ruleProviders.invalidUTF8'));
      }
      setForm((value) => ({ ...value, content_kind: 'text', file, text_loaded: true, content, name: value.name || file.name }));
    } catch (err) {
      setFormError(err.message);
    }
  };

  const selectContentKind = async (event) => {
    const kind = event.target.value;
    setFormError('');
    if (kind === 'text' && form.file && !form.text_loaded) {
      try {
        const bytes = await form.file.arrayBuffer();
        const content = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
        setForm((value) => ({ ...value, content_kind: kind, kind_selected: true, text_loaded: true, content }));
      } catch {
        setFormError(t('ruleProviders.invalidUTF8'));
      }
      return;
    }
    if (kind === 'binary' && form.file && !form.file.size) {
      setFormError(t('ruleProviders.emptyFile'));
      return;
    }
    setForm((value) => ({ ...value, content_kind: kind, kind_selected: true }));
  };

  const copy = async (text, successKey = 'ruleProviders.copied') => {
    const copied = await copyText(text);
    setNotice({ severity: copied ? 'success' : 'warning', text: t(copied ? successKey : 'ruleProviders.copyFailed') });
  };

  const renderActions = (item) => (
    <Stack direction="row" spacing={0.5} justifyContent="flex-end">
      {item.source === 'remote' && (
        <Tooltip title={t('ruleProviders.update')}>
          <span>
            <IconButton size="small" disabled={busy} aria-label={t('ruleProviders.update')} onClick={() => refresh(item)}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
      )}
      <Tooltip title={t('ruleProviders.edit')}>
        <span>
          <IconButton size="small" disabled={busy} aria-label={t('ruleProviders.edit')} onClick={() => edit(item)}>
            <EditIcon fontSize="small" />
          </IconButton>
        </span>
      </Tooltip>
      <Tooltip title={t('ruleProviders.delete')}>
        <span>
          <IconButton size="small" color="error" disabled={busy} aria-label={t('ruleProviders.delete')} onClick={() => setDeleting(item)}>
            <DeleteIcon fontSize="small" />
          </IconButton>
        </span>
      </Tooltip>
    </Stack>
  );

  const renderLinks = (item) => (
    <Stack spacing={0.5} sx={{ minWidth: 0 }}>
      {item.content_kind === 'binary' && <Chip size="small" label={t('ruleProviders.binary')} sx={{ alignSelf: 'flex-start' }} />}
      {item.source === 'remote' && (
        <Stack direction="row" alignItems="center" spacing={0.5}>
          <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
            {t('ruleProviders.remoteAddress')}
          </Typography>
          <Tooltip title={item.remote_url}>
            <Typography variant="body2" color="text.secondary" noWrap sx={{ minWidth: 0 }}>
              {item.remote_url}
            </Typography>
          </Tooltip>
          <Tooltip title={t('ruleProviders.copyRemote')}>
            <IconButton
              size="small"
              aria-label={t('ruleProviders.copyRemote')}
              onClick={() => copy(item.remote_url, 'ruleProviders.remoteCopied')}
            >
              <ContentCopyIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Stack>
      )}
      <Stack direction="row" alignItems="center" spacing={0.5}>
        <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
          {t('ruleProviders.downloadAddress')}
        </Typography>
        <Tooltip title={downloadURL(item.name)}>
          <Typography
            component="a"
            href={downloadURL(item.name)}
            target="_blank"
            rel="noreferrer"
            variant="body2"
            noWrap
            sx={{ color: 'primary.main', minWidth: 0 }}
          >
            {downloadURL(item.name)}
          </Typography>
        </Tooltip>
        <Tooltip title={t('ruleProviders.copy')}>
          <IconButton size="small" aria-label={t('ruleProviders.copy')} onClick={() => copy(downloadURL(item.name))}>
            <ContentCopyIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      </Stack>
      {item.content_available === false && (
        <Chip size="small" color="warning" variant="outlined" label={t('ruleProviders.noContent')} sx={{ alignSelf: 'flex-start' }} />
      )}
      {item.last_fetch_error && (
        <Alert severity="error" sx={{ overflowWrap: 'anywhere' }}>
          {item.last_fetch_error}
        </Alert>
      )}
    </Stack>
  );

  const refreshAllButton = (
    <Button
      variant="outlined"
      size={mobile ? 'small' : 'medium'}
      startIcon={batchRunning ? <CircularProgress size={16} /> : <RefreshIcon />}
      disabled={busy || loading || !remoteCount}
      onClick={refreshAll}
    >
      {t(batchRunning ? 'ruleProviders.updatingAll' : 'ruleProviders.updateAll')}
    </Button>
  );
  const reloadButton = (
    <Tooltip title={t('ruleProviders.reload')}>
      <span>
        <IconButton aria-label={t('ruleProviders.reload')} disabled={loading || busy} onClick={load}>
          <RefreshIcon />
        </IconButton>
      </span>
    </Tooltip>
  );

  return (
    <MainCard
      title={t('ruleProviders.title')}
      secondary={
        <Stack direction="row" spacing={1} alignItems="center">
          {!mobile && refreshAllButton}
          <Button
            variant="contained"
            size={mobile ? 'small' : 'medium'}
            startIcon={<AddIcon />}
            disabled={busy}
            onClick={() => {
              setFormError('');
              setForm(newForm());
            }}
          >
            {t('ruleProviders.add')}
          </Button>
          {!mobile && reloadButton}
        </Stack>
      }
    >
      <Stack spacing={2}>
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5} justifyContent="space-between">
          <TextField
            size="small"
            fullWidth
            label={t('ruleProviders.search')}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            sx={{ maxWidth: { sm: 360 } }}
          />
          {mobile && (
            <Stack direction="row" spacing={1} justifyContent="flex-end" alignItems="center">
              {refreshAllButton}
              {reloadButton}
            </Stack>
          )}
        </Stack>
        <GitHubProxySettings disabled={busy} />
        {batchRunning && (
          <Box>
            <Typography sx={{ mb: 1 }}>{t('ruleProviders.batchRunning')}</Typography>
            <LinearProgress />
          </Box>
        )}
        {batch && (
          <Alert severity={batch.failed ? 'warning' : 'success'} onClose={() => setBatch(null)}>
            {t('ruleProviders.batchResult', batch)}
            {batch.results
              .filter((result) => !result.success)
              .map((result) => (
                <Typography key={result.id} sx={{ mt: 0.5, overflowWrap: 'anywhere' }}>
                  {result.name}: {result.error}
                </Typography>
              ))}
          </Alert>
        )}
        {error && (
          <Alert
            severity="error"
            action={
              <Button color="inherit" onClick={load}>
                {t('ruleProviders.retry')}
              </Button>
            }
          >
            {error}
          </Alert>
        )}
        {(loading || (busy && !batchRunning && !form && !deleting)) && <LinearProgress />}
        {!loading && !error && !filtered.length && (
          <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
            {t(items.length ? 'ruleProviders.noMatches' : 'ruleProviders.empty')}
          </Typography>
        )}
        {mobile ? (
          <Stack spacing={2}>
            {filtered.map((item) => (
              <MainCard key={item.id} content={false} border shadow={theme.shadows[1]}>
                <Box p={2}>
                  <Stack direction="row" spacing={1} justifyContent="space-between" alignItems="center">
                    <Chip label={item.name} color="success" variant="outlined" sx={{ maxWidth: '70%' }} />
                    <Chip size="small" label={t(`ruleProviders.${item.source}`)} color={item.source === 'remote' ? 'primary' : 'default'} />
                  </Stack>
                  {item.display_name && <Typography sx={{ mt: 1, overflowWrap: 'anywhere' }}>{item.display_name}</Typography>}
                  <Stack direction="row" spacing={1} useFlexGap flexWrap="wrap" sx={{ mt: 1 }}>
                    <Typography variant="caption" color="text.secondary">
                      {date(item.source === 'remote' ? item.last_fetch_at : item.updated_at)}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {formatNumber(item.size, language, { style: 'unit', unit: 'byte', unitDisplay: 'short' })}
                    </Typography>
                  </Stack>
                  <Divider sx={{ my: 1 }} />
                  {renderLinks(item)}
                  <Divider sx={{ my: 1 }} />
                  {renderActions(item)}
                </Box>
              </MainCard>
            ))}
          </Stack>
        ) : (
          <TableContainer component={Paper}>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>{t('ruleProviders.name')}</TableCell>
                  <TableCell>{t('ruleProviders.source')}</TableCell>
                  <TableCell>{t('ruleProviders.addresses')}</TableCell>
                  <TableCell>{t('ruleProviders.size')}</TableCell>
                  <TableCell>{t('ruleProviders.lastUpdated')}</TableCell>
                  <TableCell align="right">{t('ruleProviders.actions')}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {filtered.map((item) => (
                  <TableRow key={item.id} hover>
                    <TableCell>
                      <Chip label={item.name} color="success" variant="outlined" size="small" sx={{ maxWidth: 240 }} />
                      {item.display_name && (
                        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, maxWidth: 240, overflowWrap: 'anywhere' }}>
                          {item.display_name}
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      <Chip
                        size="small"
                        label={t(`ruleProviders.${item.source}`)}
                        color={item.source === 'remote' ? 'primary' : 'default'}
                      />
                    </TableCell>
                    <TableCell sx={{ maxWidth: 360 }}>{renderLinks(item)}</TableCell>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {formatNumber(item.size, language, { style: 'unit', unit: 'byte', unitDisplay: 'short' })}
                    </TableCell>
                    <TableCell>{date(item.source === 'remote' ? item.last_fetch_at : item.updated_at)}</TableCell>
                    <TableCell align="right">{renderActions(item)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        )}
      </Stack>
      <Dialog
        open={Boolean(form)}
        fullWidth
        maxWidth="lg"
        fullScreen={mobile}
        onClose={() => {
          if (!busy) setForm(null);
        }}
        slotProps={{ paper: { component: 'form', onSubmit: save } }}
      >
        <DialogTitle>
          <Typography variant="h4">{t(form?.id ? 'ruleProviders.edit' : 'ruleProviders.add')}</Typography>
        </DialogTitle>
        <DialogContent>
          {form && (
            <Stack spacing={2} sx={{ mt: 1 }}>
              <Alert severity="info">{t('ruleProviders.publicNotice')}</Alert>
              {formError && <Alert severity="error">{formError}</Alert>}
              {form.source === 'remote' && form.last_fetch_error && <Alert severity="warning">{form.last_fetch_error}</Alert>}
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                <TextField
                  required
                  autoFocus
                  fullWidth
                  label={t('ruleProviders.name')}
                  helperText={t('ruleProviders.nameHint')}
                  value={form.name}
                  onChange={updateField('name')}
                  slotProps={{ htmlInput: { pattern: '[A-Za-z0-9][A-Za-z0-9._-]{0,63}', maxLength: 64 } }}
                />
                <TextField
                  fullWidth
                  label={t('ruleProviders.displayName')}
                  value={form.display_name}
                  onChange={updateField('display_name')}
                />
              </Stack>
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                <TextField fullWidth select label={t('ruleProviders.source')} value={form.source} onChange={updateField('source')}>
                  <MenuItem value="remote">{t('ruleProviders.remote')}</MenuItem>
                  <MenuItem value="manual">{t('ruleProviders.manual')}</MenuItem>
                </TextField>
                {form.source === 'remote' && (
                  <TextField
                    required
                    fullWidth
                    type="number"
                    label={t('ruleProviders.interval')}
                    value={form.refresh_minutes}
                    onChange={updateField('refresh_minutes')}
                    slotProps={{ htmlInput: { min: 5, step: 1 } }}
                  />
                )}
              </Stack>
              <TextField select label={t('ruleProviders.contentKind')} value={form.content_kind} onChange={selectContentKind}>
                <MenuItem value="text">{t('ruleProviders.text')}</MenuItem>
                <MenuItem value="binary">{t('ruleProviders.binary')}</MenuItem>
              </TextField>
              {form.source === 'remote' && (
                <TextField
                  required
                  type="url"
                  label={t('ruleProviders.remoteURL')}
                  value={form.remote_url}
                  onChange={(event) => {
                    const remote_url = event.target.value;
                    setForm((value) => {
                      const inferred = inferContentKind(remote_url);
                      const previous = inferContentKind(value.remote_url);
                      // 手动决定优先，后续地址编辑只提供未锁定类型的建议。
                      return {
                        ...value,
                        remote_url,
                        content_kind: !value.kind_selected && inferred && inferred !== previous ? inferred : value.content_kind
                      };
                    });
                  }}
                  helperText={t('ruleProviders.remoteHint')}
                />
              )}
              {form.source === 'manual' && (
                <Button component="label" variant="outlined" startIcon={<UploadFileIcon />} sx={{ alignSelf: 'flex-start' }}>
                  {t('ruleProviders.import')}
                  <input hidden type="file" onChange={importFile} />
                </Button>
              )}
              {form.content_kind === 'binary' && form.source === 'manual' && (
                <Typography color="text.secondary">
                  {form.file
                    ? `${form.file.name} · ${formatNumber(form.file.size, language, { style: 'unit', unit: 'byte', unitDisplay: 'short' })}`
                    : form.id && form.original_kind === 'binary' && form.content_available !== false
                      ? `${form.name} · ${formatNumber(form.size, language, { style: 'unit', unit: 'byte', unitDisplay: 'short' })} — ${t('ruleProviders.keepFile')}`
                      : t('ruleProviders.fileRequired')}
                </Typography>
              )}
              {form.content_kind === 'text' && (form.source === 'manual' || form.id) && (
                <TextField
                  multiline
                  minRows={10}
                  maxRows={20}
                  label={t(form.source === 'remote' ? 'ruleProviders.cachedContent' : 'ruleProviders.content')}
                  value={form.content}
                  onChange={updateField('content')}
                  slotProps={{
                    input: { readOnly: form.source === 'remote', sx: { fontFamily: 'monospace', fontSize: 14, lineHeight: 1.6 } }
                  }}
                />
              )}
            </Stack>
          )}
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setForm(null)}>
            {t('ruleProviders.cancel')}
          </Button>
          <Button type="submit" variant="contained" disabled={busy} startIcon={busy ? <CircularProgress size={16} /> : null}>
            {t(busy ? 'ruleProviders.saving' : 'ruleProviders.save')}
          </Button>
        </DialogActions>
      </Dialog>
      <Dialog
        open={Boolean(deleting)}
        onClose={() => {
          if (!busy) setDeleting(null);
        }}
        fullWidth
        maxWidth="xs"
      >
        <DialogTitle>{t('ruleProviders.deleteTitle')}</DialogTitle>
        <DialogContent>
          <Typography sx={{ overflowWrap: 'anywhere' }}>{t('ruleProviders.deleteConfirm', { name: deleting?.name })}</Typography>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setDeleting(null)}>
            {t('ruleProviders.cancel')}
          </Button>
          <Button color="error" disabled={busy} onClick={remove}>
            {t('ruleProviders.delete')}
          </Button>
        </DialogActions>
      </Dialog>
      <Snackbar open={Boolean(notice)} autoHideDuration={6000} onClose={() => setNotice(null)}>
        <Alert severity={notice?.severity} onClose={() => setNotice(null)} sx={{ width: '100%' }}>
          {notice?.text}
        </Alert>
      </Snackbar>
    </MainCard>
  );
}
