import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Box, Button, Chip, CircularProgress, LinearProgress, MenuItem, Paper, Stack, TextField, Typography } from '@mui/material';
import { getRuleProviderProxy, saveRuleProviderProxy, testRuleProviderProxy } from 'api/ruleProviders';
import { formatNumber } from 'i18n/locales';

export default function GitHubProxySettings({ disabled }) {
  const { t, i18n } = useTranslation();
  const [config, setConfig] = useState(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);
  const [results, setResults] = useState(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = await getRuleProviderProxy();
      setConfig(response.data);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  const save = async (event) => {
    const server = event.target.value;
    setSaving(true);
    setError('');
    setSaved(false);
    try {
      const response = await saveRuleProviderProxy(server);
      // 只有服务器保存成功后才切换选中值，失败仍显示原来的配置。
      setConfig(response.data);
      setSaved(true);
    } catch (err) {
      setError(err.message);
    } finally {
      setSaving(false);
    }
  };

  const test = async () => {
    setTesting(true);
    setResults(null);
    setError('');
    setSaved(false);
    try {
      const response = await testRuleProviderProxy();
      setResults(response.data.results);
    } catch (err) {
      setError(err.message);
    } finally {
      setTesting(false);
    }
  };

  const busy = loading || saving || testing;
  const passed = results?.filter((result) => result.ok).length;
  return (
    <Paper variant="outlined" sx={{ p: 1.5 }}>
      <Stack spacing={1.5}>
        <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.5} alignItems={{ md: 'center' }} justifyContent="space-between">
          <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>
            {t('ruleProviders.proxy.title')}
          </Typography>
          {config && (
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ width: { xs: '100%', md: 'auto' } }}>
              <TextField
                select
                size="small"
                label={t('ruleProviders.proxy.server')}
                value={config.server}
                onChange={save}
                slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
                disabled={disabled || busy}
                sx={{ minWidth: { sm: 290 }, flex: 1 }}
              >
                <MenuItem value="">{t('ruleProviders.proxy.direct')}</MenuItem>
                <MenuItem value="auto">{t('ruleProviders.proxy.auto')}</MenuItem>
                {config.presets.map((server) => (
                  <MenuItem key={server} value={server}>
                    {server}
                  </MenuItem>
                ))}
              </TextField>
              <Button
                variant="outlined"
                disabled={disabled || busy}
                startIcon={testing ? <CircularProgress size={16} /> : null}
                onClick={test}
                sx={{ flexShrink: 0 }}
              >
                {t(testing ? 'ruleProviders.proxy.testing' : 'ruleProviders.proxy.test')}
              </Button>
            </Stack>
          )}
        </Stack>
        <Typography variant="body2" color="text.secondary">
          {t('ruleProviders.proxy.notice')}
        </Typography>
        {loading && <LinearProgress aria-label={t('ruleProviders.proxy.loading')} />}
        {saving && (
          <Typography variant="body2" color="text.secondary">
            {t('ruleProviders.proxy.saving')}
          </Typography>
        )}
        {error && (
          <Alert
            severity="error"
            action={
              !config && (
                <Button color="inherit" disabled={loading} onClick={load}>
                  {t('ruleProviders.retry')}
                </Button>
              )
            }
          >
            {error}
          </Alert>
        )}
        {saved && (
          <Alert severity="success" onClose={() => setSaved(false)}>
            {t('ruleProviders.proxy.saved')}
          </Alert>
        )}
        {results && (
          <>
            <Typography variant="body2" role="status">
              {t('ruleProviders.proxy.testSummary', { passed, total: results.length })}
            </Typography>
            <Box component="ul" sx={{ m: 0, p: 0, maxHeight: 240, overflow: 'auto', listStyle: 'none' }}>
              {results.map((result) => (
                <Box
                  component="li"
                  key={result.server}
                  sx={{
                    display: 'grid',
                    gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'minmax(0, 1fr) auto' },
                    gap: 1,
                    alignItems: 'center',
                    py: 1,
                    borderBottom: '1px solid',
                    borderColor: 'divider',
                    '&:last-child': { borderBottom: 0 }
                  }}
                >
                  <Typography variant="body2" sx={{ minWidth: 0, overflowWrap: 'anywhere' }}>
                    {result.server}
                  </Typography>
                  <Stack direction="row" spacing={1.5} alignItems="center">
                    <Chip
                      size="small"
                      variant="outlined"
                      color={result.ok ? 'success' : 'error'}
                      label={t(result.ok ? 'ruleProviders.proxy.available' : 'ruleProviders.proxy.unavailable')}
                    />
                    <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
                      {t('ruleProviders.proxy.ms', { ms: formatNumber(result.ms, i18n.resolvedLanguage || i18n.language) })}
                    </Typography>
                  </Stack>
                  {result.error && (
                    <Box component="details" sx={{ gridColumn: '1 / -1', minWidth: 0 }}>
                      <Typography component="summary" variant="caption" sx={{ cursor: 'pointer', color: 'error.main' }}>
                        {t('ruleProviders.proxy.errorDetails')}
                      </Typography>
                      <Typography variant="caption" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                        {result.error}
                      </Typography>
                    </Box>
                  )}
                </Box>
              ))}
            </Box>
          </>
        )}
      </Stack>
    </Paper>
  );
}
