export function gateway(): URL {
  const url = new URL(process.env.PARADISE_MODEL_GATEWAY ?? '');
  const cluster = /^[a-z0-9-]+\.[a-z0-9-]+\.svc$/.test(url.hostname);
  const local = url.hostname === '127.0.0.1' || url.hostname === '[::1]';
  if (!(local && ['http:', 'https:'].includes(url.protocol) || cluster && url.protocol === 'https:')
      || url.username || url.password || url.search || url.hash
      || !/^\/v1\/projects\/[a-z0-9-]+\/model\/v1$/.test(url.pathname)) {
    throw new Error('Expected a project gateway on loopback or a TLS cluster service');
  }
  return url;
}
