import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import Alert from '@mui/material/Alert';
import Autocomplete, { createFilterOptions } from '@mui/material/Autocomplete';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import Checkbox from '@mui/material/Checkbox';
import Chip from '@mui/material/Chip';
import Collapse from '@mui/material/Collapse';
import CircularProgress from '@mui/material/CircularProgress';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import IconButton from '@mui/material/IconButton';
import MenuItem from '@mui/material/MenuItem';
import Stack from '@mui/material/Stack';
import Switch from '@mui/material/Switch';
import TextField from '@mui/material/TextField';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';

import BackupIcon from '@mui/icons-material/Backup';
import CloudDownloadIcon from '@mui/icons-material/CloudDownload';
import CloudUploadIcon from '@mui/icons-material/CloudUpload';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import RefreshIcon from '@mui/icons-material/Refresh';
import SaveIcon from '@mui/icons-material/Save';
import ScienceIcon from '@mui/icons-material/Science';

import {
  getS3BackupSettings,
  updateS3BackupSettings,
  testS3Backup,
  uploadS3Backup,
  listS3Backups,
  downloadS3Backup,
  restoreS3Backup,
  getWebDAVBackupSettings,
  listWebDAVBackups,
  restoreWebDAVBackup,
  testWebDAVBackup,
  updateWebDAVBackupSettings,
  uploadWebDAVBackup
} from 'api/settings';
import CronExpressionGenerator, { validateCronExpression } from 'components/CronExpressionGenerator';
import { copyText } from 'utils/clipboard';
import LocalBackupSettings from './LocalBackupSettings';
import BackupRestoreDialog from './BackupRestoreDialog';
import BackupRetentionField, { validRetentionCount } from './BackupRetentionField';
import { downloadBackup } from 'utils/downloadBackup';
import { messageFromError, formatBytes } from './backupUtils';

const defaultConfig = {
  configured: false,
  baseUrl: '',
  username: '',
  hasPassword: false,
  maskedPassword: '',
  remotePath: 'SublinkPro',
  timeoutSeconds: 60,
  retentionCount: 0,
  allowInsecureHttp: false,
  allowPrivateNetwork: false,
  scheduleEnabled: false,
  cronExpr: '0 3 * * *'
};

const defaultS3Config = {
  ...defaultConfig,
  provider: 's3',
  endpoint: '',
  region: 'us-east-1',
  bucket: '',
  prefix: 'SublinkPro',
  publicBaseUrl: '',
  accessKeyId: '',
  hasSecretAccessKey: false,
  pathStyle: false
};

// OSS standard regions, domestic first. Users may enter any other region.
const aliyunRegions = [
  'cn-beijing',
  'cn-hangzhou',
  'cn-shanghai',
  'cn-wuhan-lr',
  'cn-qingdao',
  'cn-zhangjiakou',
  'cn-huhehaote',
  'cn-wulanchabu',
  'cn-shenzhen',
  'cn-heyuan',
  'cn-guangzhou',
  'cn-chengdu',
  'cn-zhongwei',
  'cn-hongkong',
  'ap-northeast-1',
  'ap-northeast-2',
  'ap-southeast-1',
  'ap-southeast-3',
  'ap-southeast-5',
  'ap-southeast-6',
  'ap-southeast-7',
  'ap-southeast-8',
  'sa-east-1',
  'eu-central-1',
  'eu-west-1',
  'us-west-1',
  'us-east-1',
  'na-south-1',
  'eu-west-2',
  'me-east-1'
];

const aliyunEndpoint = (region) => (region.trim() ? `https://s3.oss-${region.trim()}.aliyuncs.com` : '');

const webDAVOperations = {
  load: getWebDAVBackupSettings,
  save: updateWebDAVBackupSettings,
  test: testWebDAVBackup,
  upload: uploadWebDAVBackup,
  list: listWebDAVBackups,
  restore: restoreWebDAVBackup
};

const s3Operations = {
  load: getS3BackupSettings,
  save: updateS3BackupSettings,
  test: testS3Backup,
  upload: uploadS3Backup,
  list: listS3Backups,
  restore: restoreS3Backup
};

export default function BackupSettings({ showMessage }) {
  return (
    <Stack spacing={2}>
      <LocalBackupSettings showMessage={showMessage} />
      <RemoteBackupSettings showMessage={showMessage} />
      <RemoteBackupSettings showMessage={showMessage} isS3 />
    </Stack>
  );
}

function RemoteBackupSettings({ showMessage, isS3 = false }) {
  const defaults = isS3 ? defaultS3Config : defaultConfig;
  const operations = isS3 ? s3Operations : webDAVOperations;
  const { t, i18n } = useTranslation();
  const [config, setConfig] = useState(defaults);
  const [form, setForm] = useState({ ...defaults, password: '', clearPassword: false, secretAccessKey: '', clearSecretAccessKey: false });
  const [files, setFiles] = useState([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [listing, setListing] = useState(false);
  const listVersion = useRef(0);
  const [downloading, setDownloading] = useState(false);
  const [restoreFile, setRestoreFile] = useState(null);
  const [restoring, setRestoring] = useState(false);

  const syncConfig = useCallback(
    (next) => {
      const value = { ...defaults, ...(next || {}) };
      // A response from an earlier storage configuration must not replace the current list.
      listVersion.current += 1;
      setFiles([]);
      setListing(false);
      setConfig(value);
      setForm({ ...value, password: '', clearPassword: false, secretAccessKey: '', clearSecretAccessKey: false });
    },
    [defaults]
  );

  const loadSettings = useCallback(async () => {
    setLoading(true);
    try {
      const response = await operations.load();
      syncConfig(response.data);
    } catch (error) {
      showMessage(
        messageFromError(t, error, isS3 ? 'settings.backup.s3.messages.loadFailed' : 'settings.backup.messages.loadFailed'),
        'error'
      );
    } finally {
      setLoading(false);
    }
  }, [operations, showMessage, syncConfig, t, isS3]);

  const loadFiles = useCallback(async () => {
    const version = ++listVersion.current;
    setListing(true);
    try {
      const response = await operations.list();
      if (version === listVersion.current) setFiles(response.data || []);
    } catch (error) {
      if (version === listVersion.current) {
        showMessage(messageFromError(t, error, 'settings.backup.messages.listFailed'), 'error');
      }
    } finally {
      if (version === listVersion.current) setListing(false);
    }
  }, [operations, showMessage, t]);

  useEffect(() => {
    loadSettings();
  }, [loadSettings]);

  useEffect(() => {
    if (config.configured) loadFiles();
  }, [config, loadFiles]);

  const payload = () => ({
    ...(isS3
      ? {
          provider: form.provider,
          endpoint: form.endpoint.trim(),
          region: form.region.trim(),
          bucket: form.bucket.trim(),
          accessKeyId: form.accessKeyId.trim(),
          secretAccessKey: form.secretAccessKey,
          clearSecretAccessKey: Boolean(form.clearSecretAccessKey),
          prefix: form.prefix.trim(),
          publicBaseUrl: form.publicBaseUrl.trim(),
          pathStyle: Boolean(form.pathStyle)
        }
      : {
          baseUrl: form.baseUrl.trim(),
          username: form.username.trim(),
          password: form.password,
          clearPassword: Boolean(form.clearPassword),
          remotePath: form.remotePath.trim()
        }),
    timeoutSeconds: Number(form.timeoutSeconds) || 60,
    retentionCount: Number(form.retentionCount),
    allowInsecureHttp: Boolean(form.allowInsecureHttp),
    allowPrivateNetwork: Boolean(form.allowPrivateNetwork),
    scheduleEnabled: Boolean(form.scheduleEnabled),
    cronExpr: form.cronExpr || ''
  });

  const handleSave = async () => {
    setSaving(true);
    try {
      const response = await operations.save(payload());
      syncConfig(response.data);
      showMessage(t(isS3 ? 'settings.backup.s3.messages.saved' : 'settings.backup.messages.saved'));
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.messages.saveFailed'), 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    setTesting(true);
    try {
      const response = await operations.test(payload());
      showMessage(
        t(isS3 ? 'settings.backup.s3.messages.testSuccess' : 'settings.backup.messages.testSuccess', {
          latency: response.data?.latencyMs ?? 0
        })
      );
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.messages.testFailed'), 'error');
    } finally {
      setTesting(false);
    }
  };

  const handleUpload = async () => {
    setUploading(true);
    try {
      const response = await operations.upload();
      showMessage(t('settings.backup.messages.uploadSuccess', { name: response.data?.name || '' }));
      await loadFiles();
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.messages.uploadFailed'), 'error');
    } finally {
      setUploading(false);
    }
  };

  const handleDownload = async (file) => {
    setDownloading(true);
    try {
      await downloadBackup(downloadS3Backup(file.name), file.name);
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.download.failed'), 'error');
    } finally {
      setDownloading(false);
    }
  };

  const copyPublicURL = async (url) => {
    const copied = await copyText(url);
    showMessage(
      t(copied ? 'settings.backup.s3.messages.publicURLCopied' : 'settings.backup.s3.messages.publicURLCopyFailed'),
      copied ? 'success' : 'error'
    );
  };

  const updateAliyunRegion = (region) => {
    setForm((prev) => (prev.region === region ? prev : { ...prev, region, endpoint: aliyunEndpoint(region) }));
  };

  const busy = saving || testing || uploading || restoring || downloading;
  const scheduleInvalid = Boolean(form.scheduleEnabled) && !validateCronExpression(form.cronExpr || '');
  const retentionInvalid = !validRetentionCount(form.retentionCount);

  const timeoutField = (
    <TextField
      fullWidth
      type="number"
      label={t('settings.backup.form.timeoutSeconds')}
      value={form.timeoutSeconds}
      onChange={(event) => setForm((prev) => ({ ...prev, timeoutSeconds: event.target.value }))}
      slotProps={{ htmlInput: { min: 1, max: 600 } }}
    />
  );

  return (
    <Card variant="outlined">
      <CardHeader
        avatar={<BackupIcon color="primary" />}
        title={t(isS3 ? 'settings.backup.s3.title' : 'settings.backup.title')}
        subheader={t(isS3 ? 'settings.backup.s3.subheader' : 'settings.backup.subheader')}
        action={
          <Tooltip title={t('settings.backup.actions.refreshSettings')}>
            <IconButton onClick={loadSettings} disabled={loading || busy}>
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
          <Stack spacing={2.5}>
            <Alert severity="warning">{t(isS3 ? 'settings.backup.s3.alerts.sensitive' : 'settings.backup.alerts.sensitive')}</Alert>
            {form.allowPrivateNetwork && (
              <Alert severity="warning">
                {t(isS3 ? 'settings.backup.s3.alerts.privateNetwork' : 'settings.backup.alerts.privateNetwork')}
              </Alert>
            )}
            {form.allowInsecureHttp && (
              <Alert severity="error">{t(isS3 ? 'settings.backup.s3.alerts.insecureHttp' : 'settings.backup.alerts.insecureHttp')}</Alert>
            )}

            <Stack direction="row" spacing={1} alignItems="center" useFlexGap flexWrap="wrap">
              <Typography variant="body2" color="text.secondary">
                {t('settings.backup.status.label')}
              </Typography>
              <Chip
                size="small"
                color={config.configured ? 'success' : 'default'}
                variant="outlined"
                label={config.configured ? t('settings.backup.status.configured') : t('settings.backup.status.notConfigured')}
              />
              {!isS3 && config.hasPassword && <Chip size="small" variant="outlined" label={t('settings.backup.status.passwordSaved')} />}
              {isS3 && config.hasSecretAccessKey && <Chip size="small" variant="outlined" label={t('settings.backup.s3.secretSaved')} />}
              {config.scheduleEnabled && (
                <Chip size="small" color="info" variant="outlined" label={t('settings.backup.status.scheduleEnabled')} />
              )}
            </Stack>

            {isS3 ? (
              <Box
                sx={{
                  display: 'grid',
                  gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'repeat(2, minmax(0, 1fr))' },
                  gap: 2,
                  alignItems: 'start'
                }}
              >
                <TextField
                  select
                  fullWidth
                  label={t('settings.backup.s3.provider')}
                  value={form.provider}
                  onChange={(event) => {
                    const aliyun = event.target.value === 'aliyun';
                    setForm((prev) => ({
                      ...prev,
                      provider: event.target.value,
                      endpoint: aliyun ? aliyunEndpoint('cn-beijing') : '',
                      region: aliyun ? 'cn-beijing' : 'us-east-1',
                      pathStyle: false
                    }));
                  }}
                  helperText={t('settings.backup.s3.providerHelper')}
                >
                  <MenuItem value="s3">{t('settings.backup.s3.providerGeneric')}</MenuItem>
                  <MenuItem value="aliyun">{t('settings.backup.s3.providerAliyun')}</MenuItem>
                </TextField>
                {form.provider === 'aliyun' ? (
                  <Autocomplete
                    fullWidth
                    freeSolo
                    forcePopupIcon
                    options={aliyunRegions}
                    value={form.region}
                    inputValue={form.region}
                    onChange={(_, value) => updateAliyunRegion(value || '')}
                    onInputChange={(_, value, reason) => {
                      if (reason === 'input' || reason === 'clear') updateAliyunRegion(value);
                    }}
                    filterOptions={createFilterOptions({
                      stringify: (region) => `${region} ${t(`settings.backup.s3.regions.${region}`)}`
                    })}
                    renderOption={(props, region) => {
                      const { key, ...optionProps } = props;
                      return (
                        <li key={key} {...optionProps}>
                          {t(`settings.backup.s3.regions.${region}`)} ({region})
                        </li>
                      );
                    }}
                    renderInput={(params) => (
                      <TextField {...params} label={t('settings.backup.s3.region')} helperText={t('settings.backup.s3.regionHelper')} />
                    )}
                  />
                ) : (
                  <TextField
                    fullWidth
                    label={t('settings.backup.s3.region')}
                    value={form.region}
                    onChange={(event) => setForm((prev) => ({ ...prev, region: event.target.value }))}
                    helperText={t('settings.backup.s3.regionHelper')}
                  />
                )}
                <TextField
                  fullWidth
                  label={t('settings.backup.s3.endpoint')}
                  placeholder="https://s3.example.com"
                  value={form.endpoint}
                  onChange={(event) => setForm((prev) => ({ ...prev, endpoint: event.target.value }))}
                  helperText={t('settings.backup.s3.endpointHelper')}
                />
                <TextField
                  fullWidth
                  label={t('settings.backup.s3.bucket')}
                  value={form.bucket}
                  onChange={(event) => setForm((prev) => ({ ...prev, bucket: event.target.value }))}
                />
                <TextField
                  fullWidth
                  label="Access Key ID"
                  value={form.accessKeyId}
                  onChange={(event) => setForm((prev) => ({ ...prev, accessKeyId: event.target.value }))}
                />
                <Box sx={{ minWidth: 0 }}>
                  <TextField
                    fullWidth
                    type="password"
                    label="Secret Access Key"
                    value={form.secretAccessKey}
                    disabled={form.clearSecretAccessKey}
                    onChange={(event) => setForm((prev) => ({ ...prev, secretAccessKey: event.target.value, clearSecretAccessKey: false }))}
                    helperText={
                      config.hasSecretAccessKey ? t('settings.backup.s3.secretSavedHelper') : t('settings.backup.s3.secretHelper')
                    }
                  />
                  {config.hasSecretAccessKey && (
                    <FormControlLabel
                      control={
                        <Checkbox
                          checked={form.clearSecretAccessKey}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, clearSecretAccessKey: event.target.checked, secretAccessKey: '' }))
                          }
                        />
                      }
                      label={t('settings.backup.s3.clearSecret')}
                    />
                  )}
                </Box>
                <Box sx={{ minWidth: 0 }}>
                  <TextField
                    fullWidth
                    label={t('settings.backup.s3.publicBaseUrl')}
                    value={form.publicBaseUrl}
                    placeholder="https://backup.example.com"
                    onChange={(event) => setForm((prev) => ({ ...prev, publicBaseUrl: event.target.value }))}
                    helperText={t('settings.backup.s3.publicBaseUrlHelper')}
                  />
                  {form.provider === 'aliyun' && (
                    <Button
                      size="small"
                      disabled={!form.bucket.trim() || !form.region.trim()}
                      onClick={() =>
                        setForm((prev) => ({
                          ...prev,
                          publicBaseUrl: `https://${prev.bucket.trim()}.oss-${prev.region.trim()}.aliyuncs.com`
                        }))
                      }
                    >
                      {t('settings.backup.s3.recommendPublicBaseUrl')}
                    </Button>
                  )}
                </Box>
                <TextField
                  fullWidth
                  label={t('settings.backup.s3.prefix')}
                  value={form.prefix}
                  onChange={(event) => setForm((prev) => ({ ...prev, prefix: event.target.value }))}
                  helperText={t('settings.backup.s3.prefixHelper')}
                />
                {timeoutField}
                <BackupRetentionField
                  remote
                  value={form.retentionCount}
                  onChange={(retentionCount) => setForm((prev) => ({ ...prev, retentionCount }))}
                  sx={{ width: '100%' }}
                />
              </Box>
            ) : (
              <>
                <TextField
                  fullWidth
                  label={t('settings.backup.form.baseUrl')}
                  placeholder="https://dav.example.com/remote.php/dav/files/user"
                  value={form.baseUrl}
                  onChange={(event) => setForm((prev) => ({ ...prev, baseUrl: event.target.value }))}
                  helperText={t('settings.backup.form.baseUrlHelper')}
                />
                <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                  <TextField
                    fullWidth
                    label={t('settings.backup.form.username')}
                    value={form.username}
                    onChange={(event) => setForm((prev) => ({ ...prev, username: event.target.value }))}
                  />
                  <TextField
                    fullWidth
                    type="password"
                    label={t('settings.backup.form.password')}
                    value={form.password}
                    onChange={(event) => setForm((prev) => ({ ...prev, password: event.target.value, clearPassword: false }))}
                    placeholder={config.maskedPassword || ''}
                    disabled={form.clearPassword}
                    helperText={
                      config.hasPassword ? t('settings.backup.form.passwordSavedHelper') : t('settings.backup.form.passwordHelper')
                    }
                  />
                </Stack>
                {config.hasPassword && (
                  <FormControlLabel
                    control={
                      <Checkbox
                        checked={form.clearPassword}
                        onChange={(event) => setForm((prev) => ({ ...prev, clearPassword: event.target.checked, password: '' }))}
                      />
                    }
                    label={t('settings.backup.form.clearPassword')}
                  />
                )}
                <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                  <TextField
                    fullWidth
                    label={t('settings.backup.form.remotePath')}
                    value={form.remotePath}
                    onChange={(event) => setForm((prev) => ({ ...prev, remotePath: event.target.value }))}
                    helperText={t('settings.backup.form.remotePathHelper')}
                  />
                  {timeoutField}
                </Stack>
              </>
            )}

            {!isS3 && (
              <BackupRetentionField
                remote
                value={form.retentionCount}
                onChange={(retentionCount) => setForm((prev) => ({ ...prev, retentionCount }))}
              />
            )}
            <Stack spacing={0.5}>
              {isS3 && (
                <Tooltip title={t('settings.backup.s3.addressingHelper')} placement="top-start">
                  <FormControlLabel
                    control={
                      <Switch
                        checked={Boolean(form.pathStyle)}
                        onChange={(event) => setForm((prev) => ({ ...prev, pathStyle: event.target.checked }))}
                      />
                    }
                    label={`${t('settings.backup.s3.addressing')} · ${t(form.pathStyle ? 'settings.backup.s3.pathStyle' : 'settings.backup.s3.virtualHostStyle')}`}
                  />
                </Tooltip>
              )}
              <FormControlLabel
                control={
                  <Switch
                    checked={form.allowPrivateNetwork}
                    onChange={(event) => setForm((prev) => ({ ...prev, allowPrivateNetwork: event.target.checked }))}
                  />
                }
                label={t('settings.backup.form.allowPrivateNetwork')}
              />
              <FormControlLabel
                control={
                  <Switch
                    checked={form.allowInsecureHttp}
                    onChange={(event) => setForm((prev) => ({ ...prev, allowInsecureHttp: event.target.checked }))}
                  />
                }
                label={t(isS3 ? 'settings.backup.s3.form.allowInsecureHttp' : 'settings.backup.form.allowInsecureHttp')}
              />
            </Stack>
            <FormControlLabel
              control={
                <Switch
                  checked={form.scheduleEnabled}
                  onChange={(event) =>
                    setForm((prev) => ({
                      ...prev,
                      scheduleEnabled: event.target.checked,
                      cronExpr: event.target.checked && !prev.cronExpr ? '0 3 * * *' : prev.cronExpr
                    }))
                  }
                />
              }
              label={t('settings.backup.form.scheduleEnabled')}
            />
            <Collapse in={Boolean(form.scheduleEnabled)}>
              <Stack spacing={1.5}>
                <Typography variant="body2" color="text.secondary">
                  {t(isS3 ? 'settings.backup.s3.form.scheduleHelper' : 'settings.backup.form.scheduleHelper')}
                </Typography>
                <CronExpressionGenerator
                  value={form.cronExpr || '0 3 * * *'}
                  onChange={(value) => setForm((prev) => ({ ...prev, cronExpr: value }))}
                  label={t('settings.backup.form.cronExpr')}
                  error={scheduleInvalid}
                />
              </Stack>
            </Collapse>

            <Stack direction="row" spacing={1.5} useFlexGap flexWrap="wrap">
              <Button
                variant="outlined"
                startIcon={<SaveIcon />}
                onClick={handleSave}
                disabled={busy || scheduleInvalid || retentionInvalid}
              >
                {saving ? t('settings.backup.actions.saving') : t('settings.backup.actions.save')}
              </Button>
              <Button
                variant="outlined"
                startIcon={<ScienceIcon />}
                onClick={handleTest}
                disabled={busy || scheduleInvalid || retentionInvalid}
              >
                {testing ? t('settings.backup.actions.testing') : t('settings.backup.actions.test')}
              </Button>
              <Button variant="contained" startIcon={<CloudUploadIcon />} onClick={handleUpload} disabled={busy || !config.configured}>
                {uploading
                  ? t('settings.backup.actions.uploading')
                  : t(isS3 ? 'settings.backup.s3.actions.upload' : 'settings.backup.actions.upload')}
              </Button>
            </Stack>

            {isS3 && (
              <Typography variant="body2" color="text.secondary">
                {t('settings.backup.s3.testHelper', {
                  key: `${form.prefix.trim().replace(/^\/+|\/+$/g, '') || 'SublinkPro'}/connection-test.txt`
                })}
              </Typography>
            )}
            <Divider />

            <Stack direction="row" alignItems="center" justifyContent="space-between">
              <Typography variant="h4">{t('settings.backup.files.title')}</Typography>
              <Button size="small" startIcon={<RefreshIcon />} onClick={() => loadFiles()} disabled={listing || busy || !config.configured}>
                {listing ? t('settings.backup.actions.refreshing') : t('settings.backup.actions.refreshFiles')}
              </Button>
            </Stack>
            {files.length === 0 ? (
              <Alert severity="info">{t('settings.backup.files.empty')}</Alert>
            ) : (
              <Stack spacing={1}>
                {files.map((file) => (
                  <Box
                    key={file.name}
                    sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.5, bgcolor: 'background.paper' }}
                  >
                    <Stack
                      direction={{ xs: 'column', sm: 'row' }}
                      spacing={1.5}
                      justifyContent="space-between"
                      alignItems={{ sm: 'center' }}
                    >
                      <Box sx={{ minWidth: 0 }}>
                        <Typography variant="body2" fontWeight={600} sx={{ overflowWrap: 'anywhere' }}>
                          {file.name}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          {formatBytes(file.size)} · {file.modifiedAt ? new Date(file.modifiedAt).toLocaleString(i18n.language) : '-'}
                        </Typography>
                      </Box>
                      <Stack direction="row" spacing={1} useFlexGap flexWrap="wrap">
                        {isS3 && file.publicUrl && (
                          <Button
                            size="small"
                            startIcon={<ContentCopyIcon />}
                            disabled={busy}
                            onClick={() => copyPublicURL(file.publicUrl)}
                          >
                            {t('settings.backup.s3.copyPublicURL')}
                          </Button>
                        )}
                        {isS3 && (
                          <Button size="small" startIcon={<CloudDownloadIcon />} disabled={busy} onClick={() => handleDownload(file)}>
                            {t('settings.backup.download.file')}
                          </Button>
                        )}
                        <Button
                          color="error"
                          size="small"
                          startIcon={<CloudDownloadIcon />}
                          onClick={() => setRestoreFile(file)}
                          disabled={busy}
                        >
                          {t('settings.backup.actions.restore')}
                        </Button>
                      </Stack>
                    </Stack>
                  </Box>
                ))}
              </Stack>
            )}
          </Stack>
        )}
      </CardContent>

      <BackupRestoreDialog
        source={isS3 ? 's3' : 'webdav'}
        file={restoreFile}
        onClose={() => setRestoreFile(null)}
        restore={operations.restore}
        restoring={restoring}
        setRestoring={setRestoring}
        showMessage={showMessage}
      />
    </Card>
  );
}
