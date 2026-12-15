import { useId } from 'react';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import TextField from '@mui/material/TextField';
import { useTranslation } from 'react-i18next';

export function validRetentionCount(value) {
  return String(value).trim() !== '' && Number.isInteger(Number(value)) && Number(value) >= 0 && Number(value) <= 1000;
}

export default function BackupRetentionField({ value, onChange, remote = false }) {
  const { t } = useTranslation();
  const invalid = !validRetentionCount(value);
  const id = useId();
  return (
    <Stack direction="row" alignItems="center" spacing={2} justifyContent="space-between">
      <Stack spacing={0.5}>
        <Typography component="label" htmlFor={id} variant="subtitle1">
          {t('settings.backup.retention.label')}
        </Typography>
        <Typography id={`${id}-help`} variant="body2" color={invalid ? 'error' : 'text.secondary'}>
          {t(
            invalid
              ? 'settings.backup.retention.invalid'
              : remote
                ? 'settings.backup.retention.remoteHelper'
                : 'settings.backup.retention.helper'
          )}
        </Typography>
      </Stack>
      <TextField
        id={id}
        type="number"
        size="small"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        error={invalid}
        slotProps={{ htmlInput: { min: 0, max: 1000, step: 1, 'aria-describedby': `${id}-help` } }}
        sx={{ width: 100, flexShrink: 0 }}
      />
    </Stack>
  );
}
