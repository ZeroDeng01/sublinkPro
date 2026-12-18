import { useMemo } from 'react';
import PropTypes from 'prop-types';
import { useTranslation } from 'react-i18next';
import FormControlLabel from '@mui/material/FormControlLabel';
import Radio from '@mui/material/Radio';
import RadioGroup from '@mui/material/RadioGroup';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import SearchableNodeSelect from 'components/SearchableNodeSelect';

export default function NodeDialerFields({ value, onChange, nodes, loading, onFocus, airport, nodeId, batch = false, sx }) {
  const { t } = useTranslation();
  const { dialerProxyName: name = '', dialerProxyNodeId: id = 0, dialerProxyMode: mode = '' } = value;
  const hasAirport = Boolean(airport);
  const canInherit = hasAirport || batch;
  const defaultSource = hasAirport ? 'inherit' : 'off';
  let source = mode || id || name || batch ? 'specified' : defaultSource;
  if (mode === 'inherit') source = canInherit ? 'inherit' : 'off';
  if (mode === 'off') source = 'off';
  const usage = mode === 'test_only' ? 'test_only' : !mode && batch ? 'keep' : 'shared';
  const availableNodes = useMemo(() => (nodeId ? nodes.filter((node) => node.ID !== nodeId) : nodes), [nodeId, nodes]);
  const target = nodes.find((node) => node.ID === id);
  const namedTarget =
    !id && name && mode !== 'group'
      ? nodes.find((node) => node.Name === name) || nodes.find((node) => node.EffectiveName === name || node.LinkName === name)
      : undefined;
  const legacyTarget = namedTarget?.ID === nodeId ? undefined : namedTarget;
  const selected = id ? target || { ID: id, Name: name || `#${id}` } : usage !== 'test_only' && name ? name : null;
  const airportId = airport?.testDialerNodeId;
  const inherited = airportId && airportId !== nodeId ? nodes.find((node) => node.ID === airportId) : undefined;
  let testPath = t('nodes.dialer.direct');
  if (source !== 'off') {
    if (target || legacyTarget) {
      testPath = t('nodes.dialer.selectedPath', { name: (target || legacyTarget).Name });
    } else if (id && !loading) {
      testPath = t('nodes.dialer.unavailable', { id });
    } else if (inherited) {
      testPath = t('nodes.dialer.inheritedPath', { name: inherited.Name });
    } else if (airportId && airportId !== nodeId && !loading) {
      testPath = t('nodes.dialer.unavailable', { id: airportId });
    }
  }
  const exportPath = source === 'specified' && usage !== 'test_only' ? (id ? target?.Name || '' : name) : '';

  return (
    <Stack spacing={1}>
      <TextField
        select
        label={t('nodes.dialer.source')}
        value={source}
        SelectProps={{ native: true }}
        onChange={(event) => {
          const sourceMode = event.target.value;
          onChange({
            dialerProxyMode: sourceMode === 'specified' ? (batch ? '' : 'shared') : sourceMode,
            dialerProxyNodeId: 0,
            dialerProxyName: ''
          });
        }}
        sx={sx}
      >
        {canInherit && <option value="inherit">{t('nodes.dialer.inherit')}</option>}
        <option value="specified">{t('nodes.dialer.specified')}</option>
        <option value="off">{t('nodes.dialer.off')}</option>
      </TextField>
      {source === 'specified' && (
        <>
          <SearchableNodeSelect
            nodes={availableNodes}
            loading={loading}
            value={selected}
            valueField="ID"
            label={t('nodes.dialog.fields.dialerProxy')}
            helperText={t(usage === 'test_only' ? 'nodes.dialer.nodeOnly' : 'nodes.dialer.nodeOrGroup')}
            freeSolo={usage !== 'test_only'}
            onFocus={onFocus}
            onChange={(option) => {
              const selectedNode = typeof option === 'object' ? option : availableNodes.find((node) => node.Name === option);
              onChange({
                dialerProxyName: selectedNode?.Name || (typeof option === 'string' ? option : ''),
                dialerProxyNodeId: selectedNode?.ID || 0,
                dialerProxyMode: usage === 'keep' ? '' : usage === 'shared' && !selectedNode && option ? 'group' : usage
              });
            }}
            sx={sx}
          />
          <RadioGroup
            value={usage}
            aria-label={t('nodes.dialer.usage')}
            onChange={(_, next) =>
              onChange({
                dialerProxyMode: next === 'keep' ? '' : next === 'shared' && mode === 'group' ? 'group' : next,
                dialerProxyNodeId: id || (next === 'test_only' ? legacyTarget?.ID || 0 : 0)
              })
            }
          >
            {batch && <FormControlLabel value="keep" control={<Radio />} label={t('nodes.dialer.keep')} />}
            <FormControlLabel value="shared" control={<Radio />} label={t('nodes.dialer.shared')} />
            <FormControlLabel value="test_only" control={<Radio />} label={t('nodes.dialer.testOnly')} />
          </RadioGroup>
        </>
      )}
      {!batch && (
        <>
          <Typography variant="caption" color="text.secondary">
            {t('nodes.dialer.testResult', { path: loading ? t('nodes.dialer.loading') : testPath })}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {t('nodes.dialer.exportResult', { path: exportPath || t('common.none') })}
          </Typography>
        </>
      )}
    </Stack>
  );
}

NodeDialerFields.propTypes = {
  value: PropTypes.object.isRequired,
  onChange: PropTypes.func.isRequired,
  nodes: PropTypes.array.isRequired,
  loading: PropTypes.bool,
  onFocus: PropTypes.func,
  airport: PropTypes.object,
  nodeId: PropTypes.number,
  batch: PropTypes.bool,
  sx: PropTypes.object
};
