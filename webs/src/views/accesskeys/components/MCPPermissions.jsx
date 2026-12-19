import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';
import Box from '@mui/material/Box';
import TextField from '@mui/material/TextField';

export default function MCPPermissions({ modules, value, onChange, disabled = false }) {
  const { t } = useTranslation();

  const selectPermission = (module, access) => {
    const next = { ...value };
    if (access) next[module] = access;
    else delete next[module];
    onChange(next);
  };

  return (
    <Box sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, pt: 1 }}>
      {modules.map(({ name, write }) => (
        <TextField
          key={name}
          id={`mcp-permission-${name}`}
          select
          SelectProps={{ native: true }}
          slotProps={{ inputLabel: { shrink: true } }}
          fullWidth
          size="small"
          label={t(`mcp.modules.${name}`, { defaultValue: name })}
          value={value[name] || ''}
          onChange={(event) => selectPermission(name, event.target.value)}
          disabled={disabled}
        >
          <option value="">{t('mcp.permissions.none')}</option>
          <option value="read">{t('mcp.permissions.read')}</option>
          {write && <option value="write">{t('mcp.permissions.write')}</option>}
        </TextField>
      ))}
    </Box>
  );
}

MCPPermissions.propTypes = {
  modules: PropTypes.arrayOf(PropTypes.shape({ name: PropTypes.string.isRequired, write: PropTypes.bool.isRequired })).isRequired,
  value: PropTypes.objectOf(PropTypes.string).isRequired,
  onChange: PropTypes.func.isRequired,
  disabled: PropTypes.bool
};
