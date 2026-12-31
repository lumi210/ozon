export function isChunkLoadError(error: unknown): boolean {
  const text = error instanceof Error ? error.message : String(error || '');
  return /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Loading chunk .* failed|Unable to preload CSS|未能获取动态导入的模块/i.test(text);
}

// sessionStorage survives the page refresh and does not change the device ID.
// A timestamp prevents an unavailable server or offline browser from looping.
export function recoverRelease(error: unknown, destination = location.pathname + location.search + location.hash): boolean {
  if (!isChunkLoadError(error) || !navigator.onLine) return false;
  const key = 'ozon-release-recovery';
  const now = Date.now();
  try {
    const previous = Number(sessionStorage.getItem(key) || 0);
    if (previous && now - previous < 60000) return false;
    sessionStorage.setItem(key, String(now));
  } catch { return false; }
  const url = new URL(destination, location.origin);
  if (url.origin !== location.origin) return false;
  url.searchParams.set('_app_update', String(now));
  location.replace(url.pathname + url.search + url.hash);
  return true;
}
