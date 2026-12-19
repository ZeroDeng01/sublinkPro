import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import LinearProgress from '@mui/material/LinearProgress';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import MainCard from 'ui-component/cards/MainCard';
import { decideMCPConsent, getMCPConsent } from 'api/mcp';

import MCPPermissions from './components/MCPPermissions';

export default function MCPConsent() {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const id = params.get('id');
  const [consent, setConsent] = useState(null);
  const [permissions, setPermissions] = useState({});
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);

  useEffect(() => {
    let active = true;
    if (id) {
      getMCPConsent(id)
        .then(({ data }) => {
          if (active) {
            setConsent(data);
            setPermissions(
              Object.fromEntries(
                Object.keys(data.permissions)
                  .filter((module) => module !== 'sensitive_export')
                  .map((module) => [module, 'read'])
              )
            );
          }
        })
        .catch(() => {
          if (active) setError(t('mcp.errors.invalidConsent'));
        });
    }
    return () => {
      active = false;
    };
  }, [id, t]);

  const decide = async (approve) => {
    setPending(true);
    setError('');
    try {
      const { data } = await decideMCPConsent(id, { approve, permissions: approve ? permissions : {} });
      window.location.replace(data.redirectUrl);
    } catch (err) {
      setError(err.message || t('mcp.errors.invalidConsent'));
      setPending(false);
    }
  };

  const modules = Object.entries(consent?.permissions || {}).map(([name, access]) => ({ name, write: access === 'write' }));

  return (
    <MainCard title={t('mcp.consent.title')}>
      <Stack spacing={2}>
        {(error || !id) && <Alert severity="error">{error || t('mcp.errors.invalidConsent')}</Alert>}
        {id && !consent && !error && <LinearProgress />}
        {consent && (
          <>
            <Typography>{t('mcp.consent.request', { name: consent.clientName })}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
              {consent.redirectUri}
            </Typography>
            <MCPPermissions modules={modules} value={permissions} onChange={setPermissions} disabled={pending} />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="flex-end">
              <Button disabled={pending} onClick={() => decide(false)}>
                {t('mcp.consent.deny')}
              </Button>
              <Button variant="contained" disabled={pending || Object.keys(permissions).length === 0} onClick={() => decide(true)}>
                {t('mcp.consent.allow')}
              </Button>
            </Stack>
          </>
        )}
      </Stack>
    </MainCard>
  );
}
