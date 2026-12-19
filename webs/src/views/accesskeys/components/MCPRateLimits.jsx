import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';
import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';

const limits = [
  { scope: 'transport', perSecond: 120, burst: 480 },
  { scope: 'tools', perSecond: 60, burst: 240 }
];

const budget = PropTypes.shape({
  perSecond: PropTypes.oneOfType([PropTypes.number, PropTypes.string]).isRequired,
  burst: PropTypes.oneOfType([PropTypes.number, PropTypes.string]).isRequired
});

export default function MCPRateLimits({ value, onChange }) {
  const { t } = useTranslation();

  return (
    <Stack spacing={2}>
      <Box>
        <Typography variant="h4">{t('mcp.rateLimits.title')}</Typography>
        <Typography color="text.secondary" variant="body2">
          {t('mcp.rateLimits.help')}
        </Typography>
      </Box>
      {limits.map(({ scope, ...maximum }) => (
        <Box
          key={scope}
          component="fieldset"
          sx={{ border: 0, p: 0, m: 0, minWidth: 0, display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' } }}
        >
          <Typography component="legend" variant="subtitle2" sx={{ mb: 1, p: 0 }}>
            {t(`mcp.rateLimits.${scope}`)}
          </Typography>
          {Object.entries(maximum).map(([field, max]) => (
            <TextField
              key={field}
              id={`mcp-rate-${scope}-${field}`}
              label={t(`mcp.rateLimits.${field}`)}
              type="number"
              size="small"
              required
              value={value[scope][field]}
              slotProps={{ htmlInput: { min: 1, max, step: 1 } }}
              onChange={(event) => {
                const input = event.target.value;
                onChange({ ...value, [scope]: { ...value[scope], [field]: input === '' ? '' : Number(input) } });
              }}
            />
          ))}
        </Box>
      ))}
    </Stack>
  );
}

MCPRateLimits.propTypes = {
  value: PropTypes.shape({ transport: budget.isRequired, tools: budget.isRequired }).isRequired,
  onChange: PropTypes.func.isRequired
};
