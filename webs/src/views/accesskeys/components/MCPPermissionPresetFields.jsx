import { useState } from 'react';
import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';
import Button from '@mui/material/Button';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import MCPPermissions from './MCPPermissions';
import { permissionPreset } from './mcpPermissionPresets';

export default function MCPPermissionPresetFields({ modules, value, onChange }) {
  const { t } = useTranslation();
  const [preset, setPreset] = useState('read');
  const [expanded, setExpanded] = useState(false);

  const choosePreset = (event) => {
    const next = event.target.value;
    setPreset(next);
    setExpanded(next === 'custom');
    if (next !== 'custom') onChange(permissionPreset(modules, next));
  };

  return (
    <Stack spacing={1} alignItems="flex-start">
      <TextField
        id="mcp-key-permission-preset"
        select
        SelectProps={{ native: true }}
        slotProps={{ inputLabel: { shrink: true } }}
        label={t('mcp.presets.label')}
        helperText={t('mcp.presets.help')}
        fullWidth
        value={preset}
        onChange={choosePreset}
      >
        <option value="read">{t('mcp.presets.read')}</option>
        <option value="write">{t('mcp.presets.write')}</option>
        <option value="custom">{t('mcp.presets.custom')}</option>
      </TextField>
      <Button size="small" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
        {t(expanded ? 'mcp.presets.hideDetails' : 'mcp.presets.showDetails')}
      </Button>
      {expanded && (
        <Stack alignSelf="stretch">
          <MCPPermissions
            modules={modules}
            value={value}
            onChange={(permissions) => {
              setPreset('custom');
              onChange(permissions);
            }}
          />
        </Stack>
      )}
    </Stack>
  );
}

MCPPermissionPresetFields.propTypes = {
  modules: PropTypes.arrayOf(
    PropTypes.shape({ name: PropTypes.string.isRequired, write: PropTypes.bool.isRequired, explicit: PropTypes.bool })
  ).isRequired,
  value: PropTypes.objectOf(PropTypes.string).isRequired,
  onChange: PropTypes.func.isRequired
};
