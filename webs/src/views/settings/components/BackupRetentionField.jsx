import TextField from '@mui/material/TextField';
import { useTranslation } from 'react-i18next';

export function validRetentionCount(value) {
  return String(value).trim() !== '' && Number.isInteger(Number(value)) && Number(value) >= 0 && Number(value) <= 1000;
}

export default function BackupRetentionField({ value, onChange, remote = false, sx }) {
  const { t } = useTranslation();
  const invalid = !validRetentionCount(value);
  return (
    <TextField
      fullWidth
      type="number"
      label={t('settings.backup.retention.label')}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      error={invalid}
      helperText={t(
        invalid
          ? 'settings.backup.retention.invalid'
          : remote
            ? 'settings.backup.retention.remoteHelper'
            : 'settings.backup.retention.helper'
      )}
      slotProps={{ htmlInput: { min: 0, max: 1000, step: 1 } }}
      sx={{ width: { xs: '100%', md: 'calc(50% - 8px)' }, ...sx }}
    />
  );
}
