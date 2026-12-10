import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import FormControlLabel from '@mui/material/FormControlLabel';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';

import { useTaskProgress } from 'contexts/TaskProgressContext';
import { messageFromError } from './backupUtils';

export default function BackupRestoreDialog({ source, file, onClose, restore, restoring, setRestoring, showMessage }) {
  const { t } = useTranslation();
  const { tasks } = useTaskProgress();
  const [restoreTaskId, setRestoreTaskId] = useState('');
  const [includeAccessKeys, setIncludeAccessKeys] = useState(true);
  const [includeSubLogs, setIncludeSubLogs] = useState(false);
  const [confirmOverwrite, setConfirmOverwrite] = useState(false);
  const prefix = source === 'webdav' ? 'settings.backup' : `settings.backup.${source}`;

  useEffect(() => {
    const status = tasks.get(restoreTaskId)?.status;
    if (status === 'completed') {
      showMessage(t(`${prefix}.messages.restoreCompleted`));
    } else if (status === 'error' || status === 'cancelled') {
      showMessage(t(`${prefix}.messages.restoreTaskFailed`), 'error');
    } else {
      return;
    }
    setRestoring(false);
    setRestoreTaskId('');
  }, [tasks, restoreTaskId, prefix, showMessage, setRestoring, t]);

  const close = () => {
    setConfirmOverwrite(false);
    onClose();
  };

  const handleRestore = async () => {
    if (!confirmOverwrite || !file) return;
    setRestoring(true);
    try {
      const response = await restore({ filename: file.name, includeAccessKeys, includeSubLogs });
      setRestoreTaskId(response.data.taskId);
      showMessage(t(`${prefix}.messages.restoreStarted`));
      close();
    } catch (error) {
      setRestoring(false);
      showMessage(messageFromError(t, error, 'settings.backup.messages.restoreFailed'), 'error');
    }
  };

  return (
    <Dialog open={Boolean(file)} onClose={() => !restoring && close()} fullWidth maxWidth="sm">
      <DialogTitle>{t(`${prefix}.restore.title`)}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <Alert severity="error">{t('settings.backup.restore.warning', { name: file?.name || '' })}</Alert>
          <FormControlLabel
            control={<Checkbox checked={includeAccessKeys} onChange={(event) => setIncludeAccessKeys(event.target.checked)} />}
            label={t('settings.backup.restore.includeAccessKeys')}
          />
          <FormControlLabel
            control={<Checkbox checked={includeSubLogs} onChange={(event) => setIncludeSubLogs(event.target.checked)} />}
            label={t('settings.backup.restore.includeSubLogs')}
          />
          <FormControlLabel
            control={<Checkbox color="error" checked={confirmOverwrite} onChange={(event) => setConfirmOverwrite(event.target.checked)} />}
            label={<Typography color="error.main">{t('settings.backup.restore.confirm')}</Typography>}
          />
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={close} disabled={restoring}>
          {t('settings.backup.actions.cancel')}
        </Button>
        <Button color="error" variant="contained" onClick={handleRestore} disabled={!confirmOverwrite || restoring}>
          {restoring ? t('settings.backup.actions.restoring') : t('settings.backup.actions.confirmRestore')}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
