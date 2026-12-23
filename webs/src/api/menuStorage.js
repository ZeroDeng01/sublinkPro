const DRAWER_STORAGE_KEY = 'sublinkpro-sidebar-open';

function getBrowserStorage() {
  if (typeof window === 'undefined') return undefined;

  try {
    return window.localStorage;
  } catch {
    return undefined;
  }
}

export function getSavedDrawerOpen(fallback = true, storage = getBrowserStorage()) {
  if (!storage) return fallback;

  try {
    const value = storage.getItem(DRAWER_STORAGE_KEY);
    if (value === null) return fallback;

    const parsed = JSON.parse(value);
    return typeof parsed === 'boolean' ? parsed : fallback;
  } catch {
    return fallback;
  }
}

export function saveDrawerOpen(isOpen, storage = getBrowserStorage()) {
  if (!storage) return;

  try {
    storage.setItem(DRAWER_STORAGE_KEY, JSON.stringify(Boolean(isOpen)));
  } catch {
    // Keep the sidebar usable when browser storage is unavailable.
  }
}

export { DRAWER_STORAGE_KEY };
