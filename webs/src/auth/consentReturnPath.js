export default function consentReturnPath(state) {
  const { pathname, search } = state?.from || {};
  if (pathname === '/accesskey/mcp/consent' && /^\?id=[0-9a-f-]{36}$/i.test(search || '')) {
    return pathname + search;
  }
  return null;
}
