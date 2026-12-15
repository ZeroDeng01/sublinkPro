import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import CircularProgress from '@mui/material/CircularProgress';
import Collapse from '@mui/material/Collapse';
import Divider from '@mui/material/Divider';
import FormControlLabel from '@mui/material/FormControlLabel';
import Stack from '@mui/material/Stack';
import Switch from '@mui/material/Switch';
import Typography from '@mui/material/Typography';

import BackupIcon from '@mui/icons-material/Backup';
import CloudDownloadIcon from '@mui/icons-material/CloudDownload';
import RefreshIcon from '@mui/icons-material/Refresh';
import SaveIcon from '@mui/icons-material/Save';
import {
  createLocalBackup,
  downloadLocalBackup,
  downloadSystemBackup,
  getLocalBackupSettings,
  listLocalBackups,
  restoreLocalBackup,
  updateLocalBackupSettings
} from 'api/settings';
import CronExpressionGenerator, { validateCronExpression } from 'components/CronExpressionGenerator';
import { downloadBackup } from 'utils/downloadBackup';
import { formatBytes, messageFromError } from './backupUtils';
import BackupRetentionField, { validRetentionCount } from './BackupRetentionField';
import BackupRestoreDialog from './BackupRestoreDialog';

const defaultConfig = { scheduleEnabled: false, cronExpr: '0 3 * * *', retentionCount: 10 };

export default function LocalBackupSettings({ showMessage }) {
  const { t, i18n } = useTranslation();
  const [form, setForm] = useState(defaultConfig);
  const [files, setFiles] = useState([]);
  const [loading, setLoading] = useState(true);
  const [listing, setListing] = useState(false);
  const [busy, setBusy] = useState('');
  const [restoreFile, setRestoreFile] = useState(null);
  const [restoring, setRestoring] = useState(false);
  const isBusy = Boolean(busy) || restoring;

  const loadFiles = useCallback(async () => {
    setListing(true);
    try {
      const response = await listLocalBackups();
      setFiles(response.data);
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.storageApi.listFailed'), 'error');
    } finally {
      setListing(false);
    }
  }, [showMessage, t]);

  useEffect(() => {
    const load = async () => {
      try {
        const response = await getLocalBackupSettings();
        setForm({ ...defaultConfig, ...response.data });
      } catch (error) {
        showMessage(messageFromError(t, error, 'settings.backup.local.loadFailed'), 'error');
      } finally {
        setLoading(false);
      }
    };
    load();
    loadFiles();
  }, [loadFiles, showMessage, t]);

  const save = async () => {
    setBusy('save');
    try {
      const response = await updateLocalBackupSettings({ ...form, retentionCount: Number(form.retentionCount) });
      setForm({ ...defaultConfig, ...response.data });
      showMessage(t('settings.backup.local.saved'));
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.messages.saveFailed'), 'error');
    } finally {
      setBusy('');
    }
  };

  const create = async () => {
    setBusy('create');
    try {
      const response = await createLocalBackup();
      showMessage(t('settings.backup.local.created', { name: response.data?.name || '' }));
      await loadFiles();
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.local.createFailed'), 'error');
    } finally {
      setBusy('');
    }
  };

  const download = async (file) => {
    const name = file?.name || `sublink-pro-backup-${new Date().toISOString().replace(/[:.]/g, '-')}.zip`;
    setBusy('download');
    try {
      await downloadBackup(file ? downloadLocalBackup(name) : downloadSystemBackup(), name);
    } catch (error) {
      showMessage(messageFromError(t, error, 'settings.backup.download.failed'), 'error');
    } finally {
      setBusy('');
    }
  };

  const scheduleInvalid = form.scheduleEnabled && !validateCronExpression(form.cronExpr || '');
  const retentionInvalid = !validRetentionCount(form.retentionCount);

  return (
    <Card variant="outlined">
      <CardHeader
        avatar={<BackupIcon color="primary" />}
        title={t('settings.backup.local.title')}
        subheader={t('settings.backup.local.subheader')}
      />
      <CardContent>
        <Stack spacing={2.5}>
          <Alert severity="warning">{t('settings.backup.local.sensitive')}</Alert>
          <Stack direction="row" spacing={1.5} useFlexGap flexWrap="wrap">
            <Button variant="contained" startIcon={<CloudDownloadIcon />} disabled={isBusy} onClick={() => download()}>
              {t('settings.backup.download.current')}
            </Button>
            <Button variant="outlined" startIcon={<BackupIcon />} disabled={isBusy} onClick={create}>
              {busy === 'create' ? t('settings.backup.local.creating') : t('settings.backup.local.create')}
            </Button>
          </Stack>
          <Typography variant="caption" color="text.secondary">
            {t('settings.backup.local.taskHistory')}
          </Typography>
          {loading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}>
              <CircularProgress size={24} />
            </Box>
          ) : (
            <>
              <Divider />
              <BackupRetentionField
                value={form.retentionCount}
                onChange={(retentionCount) => setForm((prev) => ({ ...prev, retentionCount }))}
              />
              <Divider />
              <FormControlLabel
                control={
                  <Switch
                    checked={Boolean(form.scheduleEnabled)}
                    onChange={(event) =>
                      setForm((prev) => ({
                        ...prev,
                        scheduleEnabled: event.target.checked,
                        cronExpr: prev.cronExpr || defaultConfig.cronExpr
                      }))
                    }
                  />
                }
                label={
                  <>
                    <Typography component="span" variant="subtitle1" display="block">
                      {t('settings.backup.form.scheduleEnabled')}
                    </Typography>
                    <Typography component="span" variant="body2" color="text.secondary">
                      {t('settings.backup.local.scheduleHelper')}
                    </Typography>
                  </>
                }
              />
              <Collapse in={Boolean(form.scheduleEnabled)}>
                <CronExpressionGenerator
                  value={form.cronExpr || '0 3 * * *'}
                  onChange={(cronExpr) => setForm((prev) => ({ ...prev, cronExpr }))}
                  label={t('settings.backup.form.cronExpr')}
                  error={scheduleInvalid}
                />
              </Collapse>
              <Box>
                <Button variant="outlined" startIcon={<SaveIcon />} onClick={save} disabled={isBusy || scheduleInvalid || retentionInvalid}>
                  {busy === 'save' ? t('settings.backup.actions.saving') : t('settings.backup.actions.save')}
                </Button>
              </Box>
            </>
          )}
          <Divider />
          <Stack direction="row" alignItems="center" justifyContent="space-between">
            <Typography variant="h4">{t('settings.backup.local.files')}</Typography>
            <Button size="small" startIcon={<RefreshIcon />} onClick={loadFiles} disabled={listing || isBusy}>
              {listing ? t('settings.backup.actions.refreshing') : t('settings.backup.local.refreshFiles')}
            </Button>
          </Stack>
          {!files.length ? (
            <Alert severity="info">{t('settings.backup.local.empty')}</Alert>
          ) : (
            <Stack spacing={1}>
              {files.map((file) => (
                <Box
                  key={file.name}
                  sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.5, bgcolor: 'background.paper' }}
                >
                  <Stack direction={{ xs: 'column', sm: 'row' }} alignItems={{ sm: 'center' }} justifyContent="space-between" spacing={1.5}>
                    <Box sx={{ minWidth: 0 }}>
                      <Typography variant="body2" fontWeight={600} sx={{ overflowWrap: 'anywhere' }}>
                        {file.name}
                      </Typography>
                      <Typography variant="caption" color="text.secondary">
                        {formatBytes(file.size)} · {new Date(file.modifiedAt).toLocaleString(i18n.language)}
                      </Typography>
                    </Box>
                    <Stack direction="row" spacing={1} useFlexGap flexWrap="wrap">
                      <Button size="small" startIcon={<CloudDownloadIcon />} disabled={isBusy} onClick={() => download(file)}>
                        {t('settings.backup.download.file')}
                      </Button>
                      <Button
                        color="error"
                        size="small"
                        startIcon={<CloudDownloadIcon />}
                        disabled={isBusy}
                        onClick={() => setRestoreFile(file)}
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
      </CardContent>
      <BackupRestoreDialog
        source="local"
        file={restoreFile}
        onClose={() => setRestoreFile(null)}
        restore={restoreLocalBackup}
        restoring={restoring}
        setRestoring={setRestoring}
        showMessage={showMessage}
      />
    </Card>
  );
}
