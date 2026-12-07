import assert from 'node:assert/strict';
import { test } from 'node:test';

import { request } from '../http.mjs';

test('GET /health returns a healthy JSON response', async () => {
  const response = await request('/health');

  assert.equal(response.status, 200);
  assert.match(response.headers.get('content-type') ?? '', /^application\/json\b/);
  const body = await response.json();
  assert.equal(body.status, 'healthy');
  assert.equal(typeof body.timestamp, 'string');
  assert.ok(Number.isFinite(Date.parse(body.timestamp)), 'Expected a health timestamp');
});

test('GET /login renders the sign-in form', async () => {
  const response = await request('/login');

  assert.equal(response.status, 200);
  assert.match(response.headers.get('content-type') ?? '', /^text\/html\b/);
  const html = await response.text();
  assert.match(html, /<form\b[^>]*\baction="\/login"/i);
  assert.match(html, /<input\b[^>]*\bname="username"/i);
  assert.match(html, /<input\b[^>]*\bname="password"/i);
});

for (const path of ['/', '/api/v1/agents']) {
  test(`GET ${path} redirects guests to /login`, async () => {
    const response = await request(path);

    await response.body?.cancel();
    assert.equal(response.status, 303);
    assert.equal(response.headers.get('location'), '/login');
  });
}

test('POST /login without credentials redirects without issuing a session', async () => {
  const response = await request('/login', {
    method: 'POST',
    body: new URLSearchParams(),
  });

  await response.body?.cancel();
  assert.equal(response.status, 303);
  assert.equal(response.headers.get('location'), '/login?error=missing_credentials');
  assert.equal(response.headers.has('set-cookie'), false);
});

test('POST /api/v1/auth/login reports retirement without issuing credentials', async () => {
  const response = await request('/api/v1/auth/login', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ username: 'fixture', password: 'fixture' }),
  });

  assert.equal(response.status, 410);
  assert.equal(response.headers.get('cache-control'), 'no-store');
  assert.equal(response.headers.has('set-cookie'), false);
  const payload = await response.json();
  assert.equal(payload.error.message, 'Sign in through POST /login');
  assert.ok(!Object.hasOwn(payload, 'access_token'));
});
