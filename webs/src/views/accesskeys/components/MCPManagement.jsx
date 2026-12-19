import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import LinearProgress from '@mui/material/LinearProgress';
import Stack from '@mui/material/Stack';
import Switch from '@mui/material/Switch';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import useMediaQuery from '@mui/material/useMediaQuery';
import { useTheme } from '@mui/material/styles';
import MainCard from 'ui-component/cards/MainCard';
import { copyText } from 'utils/clipboard';
import { formatDateTime } from 'i18n/locales';
import {
  createMCPClient,
  createMCPKey,
  deleteMCPClientRecord,
  deleteMCPGrantRecord,
  deleteMCPKeyRecord,
  getMCPSettings,
  listMCPClients,
  listMCPGrants,
  listMCPKeys,
  revokeMCPClient,
  revokeMCPGrant,
  revokeMCPKey,
  saveMCPSettings
} from 'api/mcp';

import MCPPermissionPresetFields from './MCPPermissionPresetFields';
import MCPRateLimits from './MCPRateLimits';
import { permissionPreset } from './mcpPermissionPresets';

const emptyForm = { name: '', redirectUri: '', expiresAt: '', permanent: false, permissions: {} };
const credentialActions = {
  revoke: { keys: revokeMCPKey, clients: revokeMCPClient, grants: revokeMCPGrant },
  delete: { keys: deleteMCPKeyRecord, clients: deleteMCPClientRecord, grants: deleteMCPGrantRecord }
};

function mcpErrorMessage(err, t) {
  const data = err.response?.data;
  const fallback = data?.msg || t('mcp.errors.unavailable');
  return data?.i18nKey ? t(data.i18nKey, { ...data.i18nParams, defaultValue: fallback }) : fallback;
}

export default function MCPManagement() {
  const { t, i18n } = useTranslation();
  const theme = useTheme();
  const mobile = useMediaQuery(theme.breakpoints.down('sm'));
  const [settings, setSettings] = useState(null);
  const [savedOrigin, setSavedOrigin] = useState('');
  const [modules, setModules] = useState([]);
  const [collections, setCollections] = useState({ keys: [], clients: [], grants: [] });
  const [loading, setLoading] = useState(true);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [originError, setOriginError] = useState('');
  const [copied, setCopied] = useState('');
  const [dialog, setDialog] = useState('');
  const [form, setForm] = useState(emptyForm);
  const [issued, setIssued] = useState(null);
  const [credentialAction, setCredentialAction] = useState(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [response, keys, clients, grants] = await Promise.all([getMCPSettings(), listMCPKeys(), listMCPClients(), listMCPGrants()]);
      setSettings(response.data.settings);
      setSavedOrigin(response.data.settings.publicOrigin);
      setModules(response.data.modules);
      setCollections({ keys: keys.data, clients: clients.data, grants: grants.data });
    } catch (err) {
      setError(mcpErrorMessage(err, t));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    load();
  }, [load]);

  const run = async (operation) => {
    setError('');
    setOriginError('');
    setCopied('');
    setPending(true);
    try {
      await operation();
    } catch (err) {
      const key = err.response?.data?.i18nKey;
      const message = mcpErrorMessage(err, t);
      if (key === 'mcp.errors.origin' || key === 'mcp.errors.httpsRequired') {
        setOriginError(message);
      } else {
        setError(message);
      }
    } finally {
      setPending(false);
    }
  };

  const save = (event) => {
    event.preventDefault();
    run(async () => {
      const response = await saveMCPSettings(settings);
      setSettings(response.data);
      setSavedOrigin(response.data.publicOrigin);
      const grants = await listMCPGrants();
      setCollections((current) => ({ ...current, grants: grants.data }));
    });
  };

  const create = (event) => {
    event.preventDefault();
    run(async () => {
      const base = { name: form.name, permissions: form.permissions };
      const response =
        dialog === 'keys'
          ? await createMCPKey({
              ...base,
              permanent: form.permanent,
              expiresAt: !form.permanent && form.expiresAt ? new Date(form.expiresAt).toISOString() : undefined
            })
          : await createMCPClient({ ...base, redirectUri: form.redirectUri });
      setIssued(response.data);
      setDialog('');
      await load();
    });
  };

  const confirmCredentialAction = () => {
    run(async () => {
      const { action, id, type } = credentialAction;
      await credentialActions[action][type](id);
      setCredentialAction(null);
      await load();
    });
  };

  const copy = async (value) => {
    if (await copyText(value)) setCopied(t('accessKeys.messages.copied'));
    else setError(t('common.copyFailedManual'));
  };

  const connection = `${savedOrigin || 'https://sublink.example.com'}/api/mcp`;
  const codex = `[mcp_servers.sublinkpro]\nurl = "${connection}"\nbearer_token_env_var = "SUBLINK_MCP_TOKEN"`;
  const claude = JSON.stringify(
    { mcpServers: { sublinkpro: { type: 'http', url: connection, headers: { Authorization: 'Bearer ${SUBLINK_MCP_TOKEN}' } } } },
    null,
    2
  );
  const generic = JSON.stringify(
    { mcpServers: { sublinkpro: { type: 'streamable-http', url: connection, headers: { Authorization: 'Bearer YOUR_MCP_KEY' } } } },
    null,
    2
  );

  const issueLabel = issued?.client ? t('mcp.clientSecret') : t('mcp.keyValue');
  const formError = error && (dialog || credentialAction);
  const formatExpiry = (value) => formatDateTime(new Date(value), i18n.resolvedLanguage || i18n.language);
  const itemDetail = (type, item) => {
    if (item.redirectUri) return item.redirectUri;
    if (item.expiresAt) return formatExpiry(item.expiresAt);
    if (type === 'keys') return item.revokedAt ? '' : t('mcp.permanent');
    return item.id;
  };
  const inactive = (type, item) =>
    type === 'grants' ? !item.active : Boolean(item.revokedAt || (item.expiresAt && new Date(item.expiresAt) <= new Date()));
  const itemName = (item) => item.name || collections.clients.find(({ id }) => id === item.clientId)?.name || item.clientId;
  const deleting = credentialAction?.action === 'delete';
  const actionLabel = t(deleting ? 'common.delete' : 'mcp.revoke');

  return (
    <MainCard title={t('mcp.title')}>
      <Stack spacing={3}>
        {loading && <LinearProgress />}
        {error && !formError && <Alert severity="error">{error}</Alert>}
        {copied && !issued && <Alert severity="success">{copied}</Alert>}
        {settings && (
          <>
            <Box component="form" onSubmit={save}>
              <Stack spacing={2} alignItems="flex-start">
                <FormControlLabel
                  label={t('mcp.enabled')}
                  control={
                    <Switch checked={settings.enabled} onChange={(event) => setSettings({ ...settings, enabled: event.target.checked })} />
                  }
                />
                <TextField
                  label={t('mcp.publicOrigin')}
                  placeholder="http://localhost:3000"
                  fullWidth
                  required={settings.enabled}
                  value={settings.publicOrigin}
                  onChange={(event) => {
                    setOriginError('');
                    setSettings({ ...settings, publicOrigin: event.target.value });
                  }}
                  error={Boolean(originError)}
                  helperText={originError || t('mcp.originHelp')}
                />
                {settings.rateLimits && (
                  <MCPRateLimits value={settings.rateLimits} onChange={(rateLimits) => setSettings({ ...settings, rateLimits })} />
                )}
                <Button type="submit" variant="contained" disabled={pending || loading}>
                  {t('common.save')}
                </Button>
              </Stack>
            </Box>
            <Divider />
            <Stack spacing={1}>
              <Typography variant="h4">{t('mcp.connection')}</Typography>
              <TextField fullWidth value={connection} slotProps={{ input: { readOnly: true } }} aria-label={t('mcp.connection')} />
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} useFlexGap sx={{ flexWrap: 'wrap' }}>
                <Button variant="outlined" onClick={() => copy(codex)}>
                  {t('mcp.copyCodex')}
                </Button>
                <Button variant="outlined" onClick={() => copy(claude)}>
                  {t('mcp.copyClaude')}
                </Button>
                <Button variant="outlined" onClick={() => copy(generic)}>
                  {t('mcp.copyGeneric')}
                </Button>
              </Stack>
              <Typography color="text.secondary" variant="body2">
                {t(savedOrigin.startsWith('http://') ? 'mcp.configHelpLocal' : 'mcp.configHelp')}
              </Typography>
            </Stack>
            {['keys', 'clients', 'grants'].map((type) => (
              <Stack key={type} spacing={1}>
                <Divider />
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between">
                  <Typography variant="h4">{t(`mcp.${type}.title`)}</Typography>
                  {type !== 'grants' && (
                    <Button
                      variant="outlined"
                      disabled={pending}
                      onClick={() => {
                        setError('');
                        setForm({ ...emptyForm, permissions: permissionPreset(modules, 'read') });
                        setDialog(type);
                      }}
                    >
                      {t(`mcp.${type}.create`)}
                    </Button>
                  )}
                </Stack>
                {collections[type].length === 0 && <Typography color="text.secondary">{t('mcp.empty')}</Typography>}
                {collections[type].map((item) => (
                  <Stack
                    key={item.id}
                    direction={{ xs: 'column', sm: 'row' }}
                    spacing={1}
                    justifyContent="space-between"
                    sx={{ p: 2, border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'background.default' }}
                  >
                    <Stack sx={{ minWidth: 0, overflowWrap: 'anywhere' }}>
                      <Typography fontWeight={600}>{itemName(item)}</Typography>
                      <Typography variant="caption" color="text.secondary">
                        {[inactive(type, item) && t('mcp.inactive'), itemDetail(type, item)].filter(Boolean).join(' · ')}
                      </Typography>
                      {type === 'clients' && <Typography variant="caption">{item.id}</Typography>}
                      <Typography variant="body2" color="text.secondary">
                        {Object.entries(item.permissions)
                          .map(
                            ([name, access]) => `${t(`mcp.modules.${name}`, { defaultValue: name })} · ${t(`mcp.permissions.${access}`)}`
                          )
                          .join(' / ')}
                      </Typography>
                    </Stack>
                    <Button
                      color="error"
                      disabled={pending}
                      sx={{ flexShrink: 0 }}
                      onClick={() => {
                        setError('');
                        setCredentialAction({
                          type,
                          id: item.id,
                          name: itemName(item),
                          action: inactive(type, item) ? 'delete' : 'revoke'
                        });
                      }}
                    >
                      {t(inactive(type, item) ? 'common.delete' : 'mcp.revoke')}
                    </Button>
                  </Stack>
                ))}
              </Stack>
            ))}
          </>
        )}
        {error && !settings && (
          <Button disabled={loading} onClick={load}>
            {t('mcp.retry')}
          </Button>
        )}
      </Stack>

      <Dialog fullScreen={mobile} fullWidth maxWidth="sm" open={Boolean(dialog)} onClose={() => !pending && setDialog('')}>
        <Box component="form" onSubmit={create} sx={{ display: 'flex', flexDirection: 'column', minHeight: 0 }}>
          <DialogTitle>{dialog && t(`mcp.${dialog}.create`)}</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2}>
              {formError && <Alert severity="error">{error}</Alert>}
              <TextField
                label={t('mcp.name')}
                required
                value={form.name}
                slotProps={{ htmlInput: { maxLength: 120 } }}
                onChange={(event) => setForm({ ...form, name: event.target.value })}
              />
              {dialog === 'clients' && (
                <TextField
                  label={t('mcp.redirectUri')}
                  type="url"
                  required
                  value={form.redirectUri}
                  helperText={t('mcp.redirectUriHelp')}
                  onChange={(event) => setForm({ ...form, redirectUri: event.target.value })}
                />
              )}
              {dialog === 'keys' && (
                <>
                  <TextField
                    label={t('mcp.expiresAt')}
                    type="datetime-local"
                    disabled={form.permanent}
                    value={form.expiresAt}
                    slotProps={{ inputLabel: { shrink: true } }}
                    helperText={form.permanent ? undefined : t('mcp.expirationHelp')}
                    onChange={(event) => setForm({ ...form, expiresAt: event.target.value })}
                  />
                  <FormControlLabel
                    label={t('mcp.permanent')}
                    control={
                      <Checkbox checked={form.permanent} onChange={(event) => setForm({ ...form, permanent: event.target.checked })} />
                    }
                  />
                </>
              )}
              {dialog && (
                <MCPPermissionPresetFields
                  modules={modules}
                  value={form.permissions}
                  onChange={(permissions) => setForm({ ...form, permissions })}
                />
              )}
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button disabled={pending} onClick={() => setDialog('')}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="contained" disabled={pending || Object.keys(form.permissions).length === 0}>
              {t('mcp.create')}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>

      <Dialog
        fullScreen={mobile}
        fullWidth
        maxWidth="sm"
        open={Boolean(issued)}
        onClose={() => {
          setIssued(null);
          setCopied('');
        }}
      >
        <DialogTitle>{issueLabel}</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2}>
            <Alert severity="warning">{t('mcp.showOnce')}</Alert>
            {copied && <Alert severity="success">{copied}</Alert>}
            {issued?.client && (
              <TextField label={t('mcp.clientId')} value={issued.client.id} slotProps={{ input: { readOnly: true } }} fullWidth />
            )}
            {issued && (
              <TextField label={issueLabel} value={issued.secret || issued.token} slotProps={{ input: { readOnly: true } }} fullWidth />
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => copy(issued.secret || issued.token)}>{t('mcp.copy')}</Button>
          <Button
            onClick={() => {
              setIssued(null);
              setCopied('');
            }}
          >
            {t('common.close')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={Boolean(credentialAction)} onClose={() => !pending && setCredentialAction(null)}>
        <DialogTitle>{actionLabel}</DialogTitle>
        <DialogContent>
          {formError && <Alert severity="error">{error}</Alert>}
          <Typography>
            {deleting
              ? t(credentialAction.type === 'clients' ? 'mcp.confirmDeleteClient' : 'mcp.confirmDelete', { name: credentialAction.name })
              : t('mcp.confirmRevoke')}
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button disabled={pending} onClick={() => setCredentialAction(null)}>
            {t('common.cancel')}
          </Button>
          <Button color="error" disabled={pending} onClick={confirmCredentialAction}>
            {actionLabel}
          </Button>
        </DialogActions>
      </Dialog>
    </MainCard>
  );
}
