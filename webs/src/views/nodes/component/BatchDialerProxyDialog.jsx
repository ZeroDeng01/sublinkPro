import PropTypes from 'prop-types';

// material-ui
import { useTheme } from '@mui/material/styles';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Typography from '@mui/material/Typography';
import useResolvedColorScheme from 'hooks/useResolvedColorScheme';
import { useTranslation } from 'react-i18next';

// project imports
import NodeDialerFields from './NodeDialerFields';
import { getNodeDialogPaperSx, getNodeFieldControlSx, getNodeThemeTokens } from '../nodeTheme';

/**
 * 批量修改前置代理对话框
 */
export default function BatchDialerProxyDialog({
  open,
  selectedCount,
  value,
  setValue,
  proxyNodeOptions,
  loadingProxyNodes,
  onClose,
  onSubmit
}) {
  const theme = useTheme();
  const { t } = useTranslation();
  const { isDark } = useResolvedColorScheme();
  const tokens = getNodeThemeTokens(theme, isDark);
  const fieldControlSx = getNodeFieldControlSx(tokens);
  const { dialerProxyMode, dialerProxyNodeId, dialerProxyName } = value;
  const valid =
    dialerProxyMode === 'off' ||
    dialerProxyMode === 'inherit' ||
    Boolean(dialerProxyNodeId || (dialerProxyMode !== 'test_only' && dialerProxyName?.trim()));

  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth PaperProps={{ sx: getNodeDialogPaperSx(theme, tokens) }}>
      <DialogTitle
        sx={{ color: tokens.primaryText, bgcolor: tokens.mutedPanelSurface, borderBottom: '1px solid', borderColor: tokens.panelBorder }}
      >
        {t('nodes.batch.dialerProxyDialog.title')}
      </DialogTitle>
      <DialogContent dividers sx={{ bgcolor: 'transparent', borderColor: tokens.panelBorder }}>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          {t('nodes.batch.dialerProxyDialog.description', { count: selectedCount })}
        </Typography>
        <NodeDialerFields
          value={value}
          onChange={(changes) => setValue({ ...value, ...changes })}
          nodes={proxyNodeOptions}
          loading={loadingProxyNodes}
          batch
          sx={fieldControlSx}
        />
        <Alert severity="warning" sx={{ mt: 1, borderColor: tokens.softBorder, bgcolor: tokens.nestedPanelSurface }}>
          {t('nodes.batch.dialerProxyDialog.warning')}
        </Alert>
      </DialogContent>
      <DialogActions sx={{ bgcolor: tokens.mutedPanelSurface, borderTop: '1px solid', borderColor: tokens.panelBorder }}>
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" onClick={onSubmit} disabled={!valid}>
          {t('nodes.batch.dialerProxyDialog.confirm')}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

BatchDialerProxyDialog.propTypes = {
  open: PropTypes.bool.isRequired,
  selectedCount: PropTypes.number.isRequired,
  value: PropTypes.object.isRequired,
  setValue: PropTypes.func.isRequired,
  proxyNodeOptions: PropTypes.array.isRequired,
  loadingProxyNodes: PropTypes.bool.isRequired,
  onClose: PropTypes.func.isRequired,
  onSubmit: PropTypes.func.isRequired
};
