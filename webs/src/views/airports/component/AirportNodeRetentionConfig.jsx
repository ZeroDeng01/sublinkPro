import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';

import MenuItem from '@mui/material/MenuItem';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';

export default function AirportNodeRetentionConfig({ value, onChange }) {
  const { t } = useTranslation();
  const delayEnabled = value.delayMode !== 'off';
  const speedEnabled = value.speedMode !== 'off';
  const { unlimited } = value;
  const setField = (field, input) => onChange({ ...value, [field]: input });

  return (
    <Stack spacing={2}>
      <Typography variant="body2" color="text.secondary">
        {t('airports.form.retention.description')}
      </Typography>
      <Stack spacing={2} direction={{ xs: 'column', sm: 'row' }}>
        <TextField
          select
          fullWidth
          size="small"
          label={t('airports.form.retention.delay')}
          value={value.delayMode}
          onChange={(event) => setField('delayMode', event.target.value)}
        >
          <MenuItem value="off">{t('airports.form.retention.off')}</MenuItem>
          <MenuItem value="passed">{t('airports.form.retention.passed')}</MenuItem>
          <MenuItem value="below">{t('airports.form.retention.below')}</MenuItem>
        </TextField>
        {value.delayMode === 'below' && (
          <TextField
            type="number"
            fullWidth
            required
            size="small"
            label={t('airports.form.retention.maxDelay')}
            value={value.maxDelayMs}
            onChange={(event) => setField('maxDelayMs', event.target.value)}
            slotProps={{ htmlInput: { min: 1, step: 1 } }}
          />
        )}
      </Stack>
      <Stack spacing={2} direction={{ xs: 'column', sm: 'row' }}>
        <TextField
          select
          fullWidth
          size="small"
          label={t('airports.form.retention.speed')}
          value={value.speedMode}
          onChange={(event) => setField('speedMode', event.target.value)}
        >
          <MenuItem value="off">{t('airports.form.retention.off')}</MenuItem>
          <MenuItem value="passed">{t('airports.form.retention.passed')}</MenuItem>
          <MenuItem value="above">{t('airports.form.retention.above')}</MenuItem>
        </TextField>
        {value.speedMode === 'above' && (
          <TextField
            type="number"
            fullWidth
            required
            size="small"
            label={t('airports.form.retention.minSpeed')}
            value={value.minSpeedMBps}
            onChange={(event) => setField('minSpeedMBps', event.target.value)}
            slotProps={{ htmlInput: { min: 0, step: 'any' } }}
          />
        )}
      </Stack>
      {delayEnabled && speedEnabled && (
        <TextField
          select
          fullWidth
          size="small"
          label={t('airports.form.retention.match')}
          value={value.match}
          onChange={(event) => setField('match', event.target.value)}
        >
          <MenuItem value="any">{t('airports.form.retention.any')}</MenuItem>
          <MenuItem value="all">{t('airports.form.retention.all')}</MenuItem>
        </TextField>
      )}
      {(delayEnabled || speedEnabled) && (
        <>
          <Stack spacing={2} direction={{ xs: 'column', sm: 'row' }}>
            <TextField
              select
              fullWidth
              size="small"
              label={t('airports.form.retention.age')}
              value={unlimited ? 'unlimited' : 'limited'}
              onChange={(event) => setField('unlimited', event.target.value === 'unlimited')}
            >
              <MenuItem value="limited">{t('airports.form.retention.limited')}</MenuItem>
              <MenuItem value="unlimited">{t('airports.form.retention.unlimited')}</MenuItem>
            </TextField>
            {!unlimited && (
              <TextField
                type="number"
                fullWidth
                required
                size="small"
                label={t('airports.form.retention.hours')}
                value={value.maxAgeHours}
                onChange={(event) => setField('maxAgeHours', event.target.value)}
                slotProps={{ htmlInput: { min: 1, step: 1 } }}
              />
            )}
          </Stack>
          <Typography variant="caption" color="text.secondary">
            {t('airports.form.retention.recheckHelp')}
          </Typography>
        </>
      )}
    </Stack>
  );
}

AirportNodeRetentionConfig.propTypes = {
  value: PropTypes.shape({
    delayMode: PropTypes.string.isRequired,
    maxDelayMs: PropTypes.string.isRequired,
    speedMode: PropTypes.string.isRequired,
    minSpeedMBps: PropTypes.string.isRequired,
    match: PropTypes.string.isRequired,
    maxAgeHours: PropTypes.string.isRequired,
    unlimited: PropTypes.bool.isRequired
  }).isRequired,
  onChange: PropTypes.func.isRequired
};
