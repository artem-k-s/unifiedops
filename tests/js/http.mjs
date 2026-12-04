const baseUrl = process.env.UNIFIEDOPS_BASE_URL || 'https://localhost:8444';

export function request(path, options) {
  return fetch(new URL(path, baseUrl), {
    redirect: 'manual',
    signal: AbortSignal.timeout(5_000),
    ...options,
  });
}
