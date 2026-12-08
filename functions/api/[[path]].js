export async function onRequest(context) {
  const origin = context.env.API_ORIGIN;
  if (!origin) {
    return new Response('API_ORIGIN is not configured', { status: 502 });
  }

  const incoming = new URL(context.request.url);
  const upstream = new URL(origin);
  upstream.pathname = incoming.pathname;
  upstream.search = incoming.search;

  const headers = new Headers(context.request.headers);
  headers.set('X-Forwarded-Host', incoming.host);
  headers.set('X-Forwarded-Proto', incoming.protocol.replace(':', ''));

  const init = {
    method: context.request.method,
    headers,
    redirect: 'manual',
  };

  if (!['GET', 'HEAD'].includes(context.request.method)) {
    init.body = context.request.body;
  }

  return fetch(new Request(upstream.toString(), init));
}
