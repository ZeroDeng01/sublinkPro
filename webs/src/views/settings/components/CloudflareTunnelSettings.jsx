import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import Chip from '@mui/material/Chip';
import CircularProgress from '@mui/material/CircularProgress';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import IconButton from '@mui/material/IconButton';
import InputAdornment from '@mui/material/InputAdornment';
import Link from '@mui/material/Link';
import MenuItem from '@mui/material/MenuItem';
import Stack from '@mui/material/Stack';
import Switch from '@mui/material/Switch';
import TextField from '@mui/material/TextField';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';

import CloudQueueIcon from '@mui/icons-material/CloudQueue';
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline';
import PlayArrowIcon from '@mui/icons-material/PlayArrow';
import RefreshIcon from '@mui/icons-material/Refresh';
import SaveIcon from '@mui/icons-material/Save';
import StopCircleIcon from '@mui/icons-material/StopCircle';
import VpnLockIcon from '@mui/icons-material/VpnLock';

import { getCloudflaredStatus, removeCloudflaredToken, startCloudflared, stopCloudflared, updateCloudflaredConfig } from 'api/settings';

const defaultStatus = {
  installed: false,
  path: '',
  version: '',
  running: false,
  retrying: false,
  enabled: false,
  protocol: 'auto',
  hasToken: false,
  maskedToken: '',
  lastMessage: '',
  lastError: '',
  commandLabel: 'cloudflared tunnel --no-autoupdate --protocol auto run'
};

export default function CloudflareTunnelSettings({ showMessage }) {
  const { t, i18n } = useTranslation();
  const isChinese = (i18n.resolvedLanguage || i18n.language) === 'zh-CN';
  const cloudflaredInstallDocsUrl = isChinese
    ? 'https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/cloudflare-tunnel.zh-CN.md#安装-cloudflared'
    : 'https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/cloudflare-tunnel.md#install-cloudflared';
  const cloudflareTunnelTokenDocsUrl = isChinese
    ? 'https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/cloudflare-tunnel.zh-CN.md#第二步复制-tunnel-token'
    : 'https://github.com/ZeroDeng01/sublinkPro/blob/main/docs/user/features/cloudflare-tunnel.md#step-2-copy-the-tunnel-token';
  const [status, setStatus] = useState(defaultStatus);
  const [token, setToken] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [action, setAction] = useState('');
  const active = status.running || status.retrying;

  const fetchStatus = useCallback(
    async ({ silent = false } = {}) => {
      if (!silent) {
        setLoading(true);
      }
      try {
        const response = await getCloudflaredStatus();
        setStatus({ ...defaultStatus, ...(response.data || {}) });
      } catch (error) {
        showMessage(t('settings.cloudflareTunnel.messages.loadFailed', { message: error.response?.data?.msg || error.message }), 'error');
      } finally {
        if (!silent) {
          setLoading(false);
        }
      }
    },
    [showMessage, t]
  );

  useEffect(() => {
    fetchStatus();
  }, [fetchStatus]);

  useEffect(() => {
    if (!active) {
      return undefined;
    }
    const timer = window.setInterval(() => fetchStatus({ silent: true }), 4000);
    return () => window.clearInterval(timer);
  }, [fetchStatus, active]);

  const runAction = async (name, handler) => {
    setAction(name);
    try {
      const response = await handler();
      setStatus({ ...defaultStatus, ...(response.data || {}) });
      return response;
    } finally {
      setAction('');
    }
  };

  const handleSave = async (event) => {
    event?.preventDefault();
    setSaving(true);
    try {
      const response = await updateCloudflaredConfig({ enabled: status.enabled, token: token.trim(), protocol: status.protocol });
      setStatus({ ...defaultStatus, ...(response.data || {}) });
      setToken('');
      showMessage(t('settings.cloudflareTunnel.messages.saved'));
    } catch (error) {
      showMessage(t('settings.cloudflareTunnel.messages.saveFailed', { message: error.message }), 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleStart = async (event) => {
    event?.preventDefault();
    try {
      await runAction('start', async () => {
        try {
          return await startCloudflared({ token: token.trim(), protocol: status.protocol });
        } catch (error) {
          // A failed start can still schedule a retry. Refresh before re-enabling the controls.
          await fetchStatus({ silent: true });
          throw error;
        }
      });
      setToken('');
      showMessage(t('settings.cloudflareTunnel.messages.started'));
    } catch (error) {
      showMessage(t('settings.cloudflareTunnel.messages.startFailed', { message: error.message }), 'error');
    }
  };

  const handleStop = async (event) => {
    event?.preventDefault();
    try {
      await runAction('stop', stopCloudflared);
      showMessage(t('settings.cloudflareTunnel.messages.stopped'));
    } catch (error) {
      showMessage(t('settings.cloudflareTunnel.messages.stopFailed', { message: error.response?.data?.msg || error.message }), 'error');
    }
  };

  const handleRemoveToken = async (event) => {
    event?.preventDefault();
    try {
      await runAction('remove', removeCloudflaredToken);
      setToken('');
      showMessage(t('settings.cloudflareTunnel.messages.tokenRemoved'));
    } catch (error) {
      showMessage(t('settings.cloudflareTunnel.messages.removeFailed', { message: error.response?.data?.msg || error.message }), 'error');
    }
  };

  const handleRefresh = async (event) => {
    event?.preventDefault();
    setAction('refresh');
    try {
      await fetchStatus({ silent: true });
    } finally {
      setAction('');
    }
  };

  const canStart = status.installed && !active && (status.hasToken || token.trim());
  let processStatus = 'stopped';
  if (status.retrying) {
    processStatus = 'retrying';
  } else if (status.running) {
    processStatus = 'running';
  }

  return (
    <Card variant="outlined">
      <CardHeader
        title="Cloudflare Tunnel"
        subheader={t('settings.cloudflareTunnel.subheader')}
        avatar={<CloudQueueIcon color="primary" />}
        action={
          <Tooltip title={t('settings.cloudflareTunnel.actions.refreshStatus')}>
            <IconButton type="button" onClick={handleRefresh} disabled={loading || Boolean(action)}>
              <RefreshIcon />
            </IconButton>
          </Tooltip>
        }
      />
      <CardContent>
        {loading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
            <CircularProgress size={28} />
          </Box>
        ) : (
          <Stack spacing={2.5} sx={{ maxWidth: 760 }}>
            <Alert severity="info">{t('settings.cloudflareTunnel.alerts.setup')}</Alert>

            {!status.installed && (
              <Alert
                severity="warning"
                sx={{ color: (theme) => (theme.palette.mode === 'dark' ? theme.palette.warning.main : theme.palette.warning.dark) }}
              >
                {t('settings.cloudflareTunnel.alerts.notInstalledPrefix')}{' '}
                <Link href={cloudflaredInstallDocsUrl} target="_blank" rel="noreferrer" color="inherit" underline="always">
                  {t('settings.cloudflareTunnel.alerts.installGuide')}
                </Link>
                {t('settings.cloudflareTunnel.alerts.sentenceEnd')}
              </Alert>
            )}

            <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 2, bgcolor: 'background.default' }}>
              <Stack spacing={1.5}>
                <Typography variant="subtitle2">{t('settings.cloudflareTunnel.status.title')}</Typography>
                <Stack direction="row" spacing={1} useFlexGap flexWrap="wrap">
                  <Chip
                    size="small"
                    color={status.installed ? 'success' : 'default'}
                    variant="outlined"
                    label={
                      status.installed
                        ? t('settings.cloudflareTunnel.status.installed')
                        : t('settings.cloudflareTunnel.status.notInstalled')
                    }
                  />
                  <Chip
                    size="small"
                    color={status.retrying ? 'warning' : status.running ? 'success' : 'default'}
                    variant={status.retrying ? 'filled' : 'outlined'}
                    label={t(`settings.cloudflareTunnel.status.${processStatus}`)}
                  />
                  <Chip
                    size="small"
                    color={status.enabled ? 'info' : 'default'}
                    variant="outlined"
                    label={
                      status.enabled
                        ? t('settings.cloudflareTunnel.status.autoEnabled')
                        : t('settings.cloudflareTunnel.status.autoDisabled')
                    }
                  />
                  <Chip
                    size="small"
                    color={status.hasToken ? 'success' : 'default'}
                    variant="outlined"
                    label={
                      status.hasToken
                        ? t('settings.cloudflareTunnel.status.tokenSaved', { token: status.maskedToken })
                        : t('settings.cloudflareTunnel.status.tokenMissing')
                    }
                  />
                </Stack>
                <Typography variant="body2" color="text.secondary">
                  {t('settings.cloudflareTunnel.status.command', { command: status.commandLabel })}
                </Typography>
                {status.path && (
                  <Typography variant="body2" color="text.secondary">
                    {t('settings.cloudflareTunnel.status.path', { path: status.path })}
                  </Typography>
                )}
                {status.version && (
                  <Typography variant="body2" color="text.secondary">
                    {t('settings.cloudflareTunnel.status.version', { version: status.version })}
                  </Typography>
                )}
              </Stack>
            </Box>

            <Stack spacing={2}>
              <FormControlLabel
                sx={{ mr: 0 }}
                control={
                  <Switch
                    checked={status.enabled}
                    disabled={active}
                    onChange={(e) => setStatus((prev) => ({ ...prev, enabled: e.target.checked }))}
                  />
                }
                label={status.enabled ? t('settings.cloudflareTunnel.form.autoConnect') : t('settings.cloudflareTunnel.form.noAutoConnect')}
              />

              <TextField
                select
                fullWidth
                id="cloudflared-protocol"
                label={t('settings.cloudflareTunnel.form.protocol')}
                value={status.protocol}
                onChange={(e) => setStatus((prev) => ({ ...prev, protocol: e.target.value }))}
                helperText={t('settings.cloudflareTunnel.form.protocolHelper')}
                disabled={active || saving || Boolean(action)}
              >
                <MenuItem value="auto">{t('settings.cloudflareTunnel.form.protocolAuto')}</MenuItem>
                <MenuItem value="http2">HTTP/2 (TCP)</MenuItem>
                <MenuItem value="quic">QUIC (UDP)</MenuItem>
              </TextField>

              <TextField
                fullWidth
                type="password"
                label="Cloudflare Tunnel Token"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={
                  status.hasToken
                    ? t('settings.cloudflareTunnel.form.tokenPlaceholderSaved')
                    : t('settings.cloudflareTunnel.form.tokenPlaceholderNew')
                }
                helperText={
                  <span>
                    {t('settings.cloudflareTunnel.form.tokenHelperPrefix')}{' '}
                    <Link href={cloudflareTunnelTokenDocsUrl} target="_blank" rel="noreferrer">
                      {t('settings.cloudflareTunnel.form.tokenGuide')}
                    </Link>
                    {t('settings.cloudflareTunnel.alerts.sentenceEnd')}
                  </span>
                }
                disabled={active}
                slotProps={{
                  input: {
                    startAdornment: (
                      <InputAdornment position="start">
                        <VpnLockIcon color="action" />
                      </InputAdornment>
                    )
                  }
                }}
              />
            </Stack>

            {(status.lastMessage || status.lastError) && (
              <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 2, bgcolor: 'background.paper' }}>
                <Stack spacing={1}>
                  {status.lastMessage && (
                    <Typography variant="body2" color="text.secondary">
                      {t('settings.cloudflareTunnel.status.lastMessage', { message: status.lastMessage })}
                    </Typography>
                  )}
                  {status.lastError && (
                    <Typography
                      variant="body2"
                      color="text.secondary"
                      sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', fontFamily: 'monospace' }}
                    >
                      {t('settings.cloudflareTunnel.status.lastError', { message: status.lastError })}
                    </Typography>
                  )}
                </Stack>
              </Box>
            )}

            <Divider />

            <Stack direction="row" spacing={1.5} useFlexGap flexWrap="wrap">
              <Button
                type="button"
                variant="outlined"
                onClick={handleSave}
                disabled={saving || Boolean(action) || active}
                startIcon={<SaveIcon />}
              >
                {saving ? t('settings.cloudflareTunnel.actions.saving') : t('settings.cloudflareTunnel.actions.save')}
              </Button>
              <Button
                type="button"
                variant="contained"
                onClick={handleStart}
                disabled={!canStart || saving || Boolean(action)}
                startIcon={<PlayArrowIcon />}
              >
                {action === 'start' ? t('settings.cloudflareTunnel.actions.starting') : t('settings.cloudflareTunnel.actions.start')}
              </Button>
              <Button
                color="error"
                type="button"
                variant="outlined"
                onClick={handleStop}
                disabled={!active || Boolean(action)}
                startIcon={<StopCircleIcon />}
              >
                {action === 'stop' ? t('settings.cloudflareTunnel.actions.stopping') : t('settings.cloudflareTunnel.actions.stop')}
              </Button>
              <Button
                color="error"
                type="button"
                variant="text"
                onClick={handleRemoveToken}
                disabled={!status.hasToken || active || Boolean(action)}
                startIcon={<DeleteOutlineIcon />}
              >
                {t('settings.cloudflareTunnel.actions.removeToken')}
              </Button>
            </Stack>
          </Stack>
        )}
      </CardContent>
    </Card>
  );
}
