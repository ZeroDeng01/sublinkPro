import { useState, useEffect, useCallback } from 'react';
import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';

import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import Chip from '@mui/material/Chip';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Divider from '@mui/material/Divider';
import IconButton from '@mui/material/IconButton';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import useMediaQuery from '@mui/material/useMediaQuery';
import { useTheme } from '@mui/material/styles';

import AddIcon from '@mui/icons-material/Add';
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline';
import EditOutlinedIcon from '@mui/icons-material/EditOutlined';
import FingerprintIcon from '@mui/icons-material/Fingerprint';
import KeyOutlinedIcon from '@mui/icons-material/KeyOutlined';
import SaveIcon from '@mui/icons-material/Save';

import {
  beginPasskeyRegistration,
  deletePasskey,
  finishPasskeyRegistration,
  listPasskeys,
  renamePasskey,
  updatePasskeySettings
} from 'api/auth';
import { isWebAuthnSupported, prepareCreationOptions, serializeRegistrationCredential } from 'utils/webauthn';

const TTL_PRESETS = [0, 7, 30, 90, 365];

function formatDateTime(value, fallback) {
  if (!value) {
    return fallback;
  }
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) {
    return fallback;
  }
  return d.toLocaleString();
}

export default function PasskeySettingsSection({ totpEnabled, showMessage, loading, setLoading, onChanged }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const fullScreenDialog = useMediaQuery(theme.breakpoints.down('sm'));
  const webAuthnSupported = isWebAuthnSupported();

  const [passkeys, setPasskeys] = useState([]);
  const [sessionTtlDays, setSessionTtlDays] = useState(0);
  const [customDaysInput, setCustomDaysInput] = useState('30');
  const [useCustomDays, setUseCustomDays] = useState(false);

  // Add passkey dialog
  const [addDialogOpen, setAddDialogOpen] = useState(false);
  const [newPasskeyName, setNewPasskeyName] = useState('');
  const [registerPassword, setRegisterPassword] = useState('');
  const [registerCode, setRegisterCode] = useState('');

  // Rename dialog
  const [renameTarget, setRenameTarget] = useState(null);
  const [renameValue, setRenameValue] = useState('');

  // Delete dialog
  const [deleteTarget, setDeleteTarget] = useState(null);
  const [deletePassword, setDeletePassword] = useState('');
  const [deleteCode, setDeleteCode] = useState('');

  const fetchPasskeys = useCallback(async () => {
    try {
      const response = await listPasskeys();
      const data = response.data || {};
      const items = Array.isArray(data.passkeys) ? data.passkeys : [];
      const ttl = Number.isInteger(data.sessionTtlDays) ? data.sessionTtlDays : 0;
      setPasskeys(items);
      setSessionTtlDays(ttl);
      if (ttl > 0 && !TTL_PRESETS.includes(ttl)) {
        setUseCustomDays(true);
        setCustomDaysInput(String(ttl));
      } else {
        setUseCustomDays(false);
        if (ttl > 0) {
          setCustomDaysInput(String(ttl));
        }
      }
    } catch (error) {
      console.error('获取通行密钥列表失败:', error);
    }
  }, []);

  useEffect(() => {
    fetchPasskeys();
  }, [fetchPasskeys]);

  const handleSelectPreset = (days) => {
    setUseCustomDays(false);
    setSessionTtlDays(days);
    if (days > 0) {
      setCustomDaysInput(String(days));
    }
  };

  const handleSelectCustom = () => {
    setUseCustomDays(true);
    const parsed = parseInt(customDaysInput, 10);
    if (!Number.isNaN(parsed) && parsed > 0) {
      setSessionTtlDays(parsed);
    }
  };

  const handleSaveSessionTtl = async () => {
    const targetDays = useCustomDays ? parseInt(customDaysInput, 10) : sessionTtlDays;
    if (Number.isNaN(targetDays) || targetDays < 0 || targetDays > 3650 || (useCustomDays && targetDays <= 0)) {
      showMessage(t('settings.profilePanel.passkey.messages.invalidTtl'), 'warning');
      return;
    }

    setLoading(true);
    try {
      const response = await updatePasskeySettings({ sessionTtlDays: targetDays });
      const saved = response.data?.sessionTtlDays ?? targetDays;
      setSessionTtlDays(saved);
      showMessage(t('settings.profilePanel.passkey.messages.ttlSaved'));
      if (onChanged) {
        onChanged();
      }
    } catch (error) {
      showMessage(
        t('settings.profilePanel.passkey.messages.ttlSaveFailed', {
          message: error.response?.data?.message || error.message || t('common.unknown')
        }),
        'error'
      );
    } finally {
      setLoading(false);
    }
  };

  const handleOpenAddDialog = () => {
    setNewPasskeyName('');
    setRegisterPassword('');
    setRegisterCode('');
    setAddDialogOpen(true);
  };

  const handleRegisterPasskey = async () => {
    if (!webAuthnSupported) {
      showMessage(t('auth.passkey.unsupported'), 'error');
      return;
    }
    if (!registerPassword.trim()) {
      showMessage(t('settings.profilePanel.messages.currentPasswordRequired'), 'warning');
      return;
    }
    if (totpEnabled && !registerCode.trim()) {
      showMessage(t('settings.profilePanel.messages.currentTotpRequired'), 'warning');
      return;
    }

    setLoading(true);
    try {
      const beginRes = await beginPasskeyRegistration({
        password: registerPassword.trim(),
        code: totpEnabled ? registerCode.trim() : ''
      });
      const beginData = beginRes.data || {};
      const publicKey = prepareCreationOptions(beginData.options);
      const credential = await navigator.credentials.create({ publicKey });
      if (!credential) {
        showMessage(t('auth.passkey.cancelled'), 'info');
        return;
      }

      await finishPasskeyRegistration({
        challengeId: beginData.challengeId,
        name: newPasskeyName.trim(),
        credential: serializeRegistrationCredential(credential)
      });

      setAddDialogOpen(false);
      showMessage(t('settings.profilePanel.passkey.messages.added'));
      await fetchPasskeys();
      if (onChanged) {
        onChanged();
      }
    } catch (error) {
      if (error?.name === 'NotAllowedError' || error?.name === 'AbortError') {
        showMessage(t('auth.passkey.cancelled'), 'info');
      } else {
        showMessage(
          t('settings.profilePanel.passkey.messages.addFailed', {
            message: error.response?.data?.message || error.message || t('common.unknown')
          }),
          'error'
        );
      }
    } finally {
      setLoading(false);
    }
  };

  const handleRenameConfirm = async () => {
    if (!renameTarget || !renameValue.trim()) {
      showMessage(t('settings.profilePanel.passkey.messages.nameRequired'), 'warning');
      return;
    }

    setLoading(true);
    try {
      await renamePasskey(renameTarget.id, { name: renameValue.trim() });
      setRenameTarget(null);
      setRenameValue('');
      showMessage(t('settings.profilePanel.passkey.messages.renamed'));
      await fetchPasskeys();
    } catch (error) {
      showMessage(
        t('settings.profilePanel.passkey.messages.renameFailed', {
          message: error.response?.data?.message || error.message || t('common.unknown')
        }),
        'error'
      );
    } finally {
      setLoading(false);
    }
  };

  const handleDeleteConfirm = async () => {
    if (!deleteTarget) {
      return;
    }
    if (!deletePassword.trim()) {
      showMessage(t('settings.profilePanel.messages.currentPasswordRequired'), 'warning');
      return;
    }
    if (totpEnabled && !deleteCode.trim()) {
      showMessage(t('settings.profilePanel.messages.currentTotpRequired'), 'warning');
      return;
    }

    setLoading(true);
    try {
      await deletePasskey(deleteTarget.id, {
        password: deletePassword.trim(),
        code: totpEnabled ? deleteCode.trim() : ''
      });
      setDeleteTarget(null);
      setDeletePassword('');
      setDeleteCode('');
      showMessage(t('settings.profilePanel.passkey.messages.deleted'));
      await fetchPasskeys();
      if (onChanged) {
        onChanged();
      }
    } catch (error) {
      showMessage(
        t('settings.profilePanel.passkey.messages.deleteFailed', {
          message: error.response?.data?.message || error.message || t('common.unknown')
        }),
        'error'
      );
    } finally {
      setLoading(false);
    }
  };

  const neutralSurfaceSx = {
    border: '0.5px solid',
    borderColor: 'divider',
    bgcolor: 'background.paper'
  };

  const neutralChipSx = (selected) => ({
    minHeight: 36,
    border: '0.5px solid',
    borderColor: 'divider',
    bgcolor: selected ? 'action.selected' : 'background.paper',
    color: selected ? 'primary.main' : 'text.primary',
    fontWeight: selected ? 600 : 400,
    '&:hover': {
      bgcolor: selected ? 'action.selected' : 'action.hover'
    }
  });

  return (
    <Stack spacing={2.5}>
      <Card variant="outlined" sx={neutralSurfaceSx}>
        <CardHeader
          title={t('settings.profilePanel.passkey.title')}
          avatar={<FingerprintIcon color="primary" />}
          action={
            <Button
              variant="outlined"
              color="inherit"
              size="small"
              startIcon={<AddIcon />}
              onClick={handleOpenAddDialog}
              disabled={loading || !webAuthnSupported}
              sx={{
                minHeight: 40,
                borderWidth: '0.5px',
                borderColor: 'divider',
                color: 'primary.main',
                bgcolor: 'background.paper',
                '&:hover': {
                  borderWidth: '0.5px',
                  borderColor: 'divider',
                  bgcolor: 'action.hover'
                }
              }}
            >
              {t('settings.profilePanel.passkey.actions.add')}
            </Button>
          }
        />
        <CardContent sx={{ pt: 0 }}>
          <Stack spacing={2}>
            {!webAuthnSupported && <Alert severity="warning">{t('auth.passkey.unsupported')}</Alert>}

            {passkeys.length === 0 ? (
              <Box sx={{ p: 2, borderRadius: 1, ...neutralSurfaceSx }}>
                <Typography variant="body2" color="text.secondary">
                  {t('settings.profilePanel.passkey.empty')}
                </Typography>
              </Box>
            ) : (
              <Stack spacing={1.25}>
                {passkeys.map((pk) => (
                  <Box
                    key={pk.id}
                    sx={{
                      p: 1.75,
                      borderRadius: 1,
                      ...neutralSurfaceSx,
                      display: 'flex',
                      flexDirection: { xs: 'column', sm: 'row' },
                      alignItems: { xs: 'flex-start', sm: 'center' },
                      justifyContent: 'space-between',
                      gap: 1.5
                    }}
                  >
                    <Stack spacing={0.5} sx={{ minWidth: 0 }}>
                      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                        <KeyOutlinedIcon fontSize="small" color="action" aria-hidden="true" />
                        <Typography variant="subtitle2" sx={{ wordBreak: 'break-word' }}>
                          {pk.name}
                        </Typography>
                        {pk.backupState && (
                          <Chip
                            size="small"
                            label={t('settings.profilePanel.passkey.syncedBadge')}
                            sx={{
                              border: '0.5px solid',
                              borderColor: 'divider',
                              bgcolor: 'action.hover',
                              color: 'text.secondary'
                            }}
                          />
                        )}
                      </Stack>
                      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={{ xs: 0.25, sm: 2 }}>
                        <Typography variant="caption" color="text.secondary">
                          {t('settings.profilePanel.passkey.createdAt', {
                            time: formatDateTime(pk.createdAt, t('common.unknown'))
                          })}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          {t('settings.profilePanel.passkey.lastUsedAt', {
                            time: formatDateTime(pk.lastUsedAt, t('settings.profilePanel.passkey.neverUsed'))
                          })}
                        </Typography>
                      </Stack>
                    </Stack>

                    <Stack direction="row" spacing={0.5} sx={{ flexShrink: 0 }}>
                      <Tooltip title={t('settings.profilePanel.passkey.actions.rename')}>
                        <IconButton
                          aria-label={t('settings.profilePanel.passkey.actions.rename')}
                          onClick={() => {
                            setRenameTarget(pk);
                            setRenameValue(pk.name);
                          }}
                          disabled={loading}
                          sx={{ minWidth: 44, minHeight: 44 }}
                        >
                          <EditOutlinedIcon fontSize="small" />
                        </IconButton>
                      </Tooltip>
                      <Tooltip title={t('common.delete')}>
                        <IconButton
                          aria-label={t('common.delete')}
                          onClick={() => {
                            setDeleteTarget(pk);
                            setDeletePassword('');
                            setDeleteCode('');
                          }}
                          disabled={loading}
                          sx={{ minWidth: 44, minHeight: 44, color: 'error.main' }}
                        >
                          <DeleteOutlineIcon fontSize="small" />
                        </IconButton>
                      </Tooltip>
                    </Stack>
                  </Box>
                ))}
              </Stack>
            )}

            <Divider />

            <Stack spacing={1.5}>
              <Typography variant="subtitle2">{t('settings.profilePanel.passkey.sessionTtl.title')}</Typography>

              <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                {TTL_PRESETS.map((days) => {
                  const selected = !useCustomDays && sessionTtlDays === days;
                  const label =
                    days === 0
                      ? t('settings.profilePanel.passkey.sessionTtl.permanent')
                      : t('settings.profilePanel.passkey.sessionTtl.daysOption', { days });
                  return (
                    <Chip
                      key={days}
                      label={label}
                      clickable
                      onClick={() => handleSelectPreset(days)}
                      sx={neutralChipSx(selected)}
                    />
                  );
                })}
                <Chip
                  label={t('common.custom')}
                  clickable
                  onClick={handleSelectCustom}
                  sx={neutralChipSx(useCustomDays)}
                />
              </Stack>

              {useCustomDays && (
                <TextField
                  type="number"
                  size="small"
                  label={t('settings.profilePanel.passkey.sessionTtl.customDaysLabel')}
                  value={customDaysInput}
                  onChange={(e) => setCustomDaysInput(e.target.value)}
                  inputProps={{ min: 1, max: 3650 }}
                  helperText={t('settings.profilePanel.passkey.sessionTtl.customDaysHelper')}
                  sx={{ maxWidth: 260 }}
                />
              )}

              <Typography variant="caption" color="text.secondary">
                {t('settings.profilePanel.passkey.sessionTtl.revocationNote')}
              </Typography>

              <Box>
                <Button
                  variant="outlined"
                  color="inherit"
                  startIcon={<SaveIcon />}
                  onClick={handleSaveSessionTtl}
                  disabled={loading}
                  sx={{
                    minHeight: 44,
                    borderWidth: '0.5px',
                    borderColor: 'divider',
                    color: 'primary.main',
                    bgcolor: 'background.paper',
                    '&:hover': {
                      borderWidth: '0.5px',
                      borderColor: 'divider',
                      bgcolor: 'action.hover'
                    }
                  }}
                >
                  {t('settings.profilePanel.passkey.actions.saveTtl')}
                </Button>
              </Box>
            </Stack>
          </Stack>
        </CardContent>
      </Card>

      <Dialog
        open={addDialogOpen}
        onClose={loading ? undefined : () => setAddDialogOpen(false)}
        maxWidth="xs"
        fullWidth
        fullScreen={fullScreenDialog}
      >
        <DialogTitle>{t('settings.profilePanel.passkey.addDialog.title')}</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2} sx={{ pt: 0.5 }}>
            <TextField
              fullWidth
              label={t('settings.profilePanel.passkey.fields.name')}
              placeholder={t('settings.profilePanel.passkey.fields.namePlaceholder')}
              value={newPasskeyName}
              onChange={(e) => setNewPasskeyName(e.target.value)}
              inputProps={{ maxLength: 128 }}
            />
            <TextField
              fullWidth
              type="password"
              label={t('settings.profilePanel.fields.currentPassword')}
              value={registerPassword}
              onChange={(e) => setRegisterPassword(e.target.value)}
              autoComplete="current-password"
            />
            {totpEnabled && (
              <TextField
                fullWidth
                label={t('settings.profilePanel.fields.currentCode')}
                value={registerCode}
                onChange={(e) => setRegisterCode(e.target.value.replace(/\s+/g, '').slice(0, 8))}
                inputProps={{ inputMode: 'numeric', pattern: '[0-9]*' }}
              />
            )}
          </Stack>
        </DialogContent>
        <DialogActions sx={{ px: 3, py: 2 }}>
          <Button onClick={() => setAddDialogOpen(false)} color="inherit" disabled={loading}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="outlined"
            color="inherit"
            onClick={handleRegisterPasskey}
            disabled={loading}
            startIcon={<FingerprintIcon />}
            sx={{
              borderWidth: '0.5px',
              borderColor: 'divider',
              color: 'primary.main',
              '&:hover': { borderWidth: '0.5px', borderColor: 'divider', bgcolor: 'action.hover' }
            }}
          >
            {t('settings.profilePanel.passkey.actions.continueRegister')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={Boolean(renameTarget)}
        onClose={loading ? undefined : () => setRenameTarget(null)}
        maxWidth="xs"
        fullWidth
        fullScreen={fullScreenDialog}
      >
        <DialogTitle>{t('settings.profilePanel.passkey.renameDialog.title')}</DialogTitle>
        <DialogContent dividers>
          <TextField
            fullWidth
            autoFocus
            label={t('settings.profilePanel.passkey.fields.name')}
            value={renameValue}
            onChange={(e) => setRenameValue(e.target.value)}
            inputProps={{ maxLength: 128 }}
            sx={{ mt: 0.5 }}
          />
        </DialogContent>
        <DialogActions sx={{ px: 3, py: 2 }}>
          <Button onClick={() => setRenameTarget(null)} color="inherit" disabled={loading}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="outlined"
            color="inherit"
            onClick={handleRenameConfirm}
            disabled={loading}
            sx={{
              borderWidth: '0.5px',
              borderColor: 'divider',
              color: 'primary.main',
              '&:hover': { borderWidth: '0.5px', borderColor: 'divider', bgcolor: 'action.hover' }
            }}
          >
            {t('common.save')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={Boolean(deleteTarget)}
        onClose={loading ? undefined : () => setDeleteTarget(null)}
        maxWidth="xs"
        fullWidth
        fullScreen={fullScreenDialog}
      >
        <DialogTitle>{t('settings.profilePanel.passkey.deleteDialog.title')}</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2} sx={{ pt: 0.5 }}>
            <Alert severity="warning">
              {t('settings.profilePanel.passkey.deleteDialog.warning', { name: deleteTarget?.name || '' })}
            </Alert>
            <TextField
              fullWidth
              type="password"
              label={t('settings.profilePanel.fields.currentPassword')}
              value={deletePassword}
              onChange={(e) => setDeletePassword(e.target.value)}
              autoComplete="current-password"
            />
            {totpEnabled && (
              <TextField
                fullWidth
                label={t('settings.profilePanel.fields.currentCode')}
                value={deleteCode}
                onChange={(e) => setDeleteCode(e.target.value.replace(/\s+/g, '').slice(0, 8))}
                inputProps={{ inputMode: 'numeric', pattern: '[0-9]*' }}
              />
            )}
          </Stack>
        </DialogContent>
        <DialogActions sx={{ px: 3, py: 2 }}>
          <Button onClick={() => setDeleteTarget(null)} color="inherit" disabled={loading}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="outlined"
            color="inherit"
            onClick={handleDeleteConfirm}
            disabled={loading}
            sx={{
              borderWidth: '0.5px',
              borderColor: 'divider',
              color: 'error.main',
              '&:hover': { borderWidth: '0.5px', borderColor: 'divider', bgcolor: 'action.hover' }
            }}
          >
            {t('common.delete')}
          </Button>
        </DialogActions>
      </Dialog>
    </Stack>
  );
}

PasskeySettingsSection.propTypes = {
  totpEnabled: PropTypes.bool,
  showMessage: PropTypes.func.isRequired,
  loading: PropTypes.bool,
  setLoading: PropTypes.func.isRequired,
  onChanged: PropTypes.func
};
