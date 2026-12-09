export function messageFromError(t, error, fallbackKey) {
  const response = error.response?.data;
  if (response?.i18nKey) {
    return t(response.i18nKey, response.i18nParams || {});
  }
  return t(fallbackKey, { message: response?.msg || error.message });
}

export function formatBytes(size) {
  const value = Number(size) || 0;
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  return `${(value / 1024 / 1024).toFixed(2)} MiB`;
}
