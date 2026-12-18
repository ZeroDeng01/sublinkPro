export function getTestDialerDisplay(id, dialers, error, t) {
  if (!(id > 0)) return t('common.none');
  const dialer = dialers?.[0];
  if (dialer) return dialer.EffectiveName || dialer.Name || t('nodes.details.values.unnamedDialer', { id });
  if (error) return t('nodes.details.values.dialerLookupFailed', { id });
  if (!dialers) return t('nodes.dialer.loading');
  return t('nodes.details.values.dialerUnavailable', { id });
}
