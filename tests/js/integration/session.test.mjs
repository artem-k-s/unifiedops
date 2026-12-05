import assert from 'node:assert/strict';
import { test } from 'node:test';

import { request } from '../http.mjs';

const password = process.env.UNIFIEDOPS_TEST_PASSWORD;
assert.ok(password, 'Set UNIFIEDOPS_TEST_PASSWORD and load the integration fixtures');

const eastOrg = '20000000-0000-4000-8000-000000000001';
const westOrg = '20000000-0000-4000-8000-000000000002';
const otherOrg = '20000000-0000-4000-8000-000000000003';
const eastAgent = '40000000-0000-4000-8000-000000000001';
const westAgent = '40000000-0000-4000-8000-000000000002';
const otherAgent = '40000000-0000-4000-8000-000000000003';
const operatorUser = '30000000-0000-4000-8000-000000000002';
const viewerUser = '30000000-0000-4000-8000-000000000003';
const otherUser = '30000000-0000-4000-8000-000000000004';

function submitLogin(username, submittedPassword) {
  return request('/login', {
    method: 'POST',
    body: new URLSearchParams({ username, password: submittedPassword }),
  });
}

function sessionHeader(response) {
  return response.headers.getSetCookie().find((header) => header.startsWith('session_token='));
}

function authenticatedRequest(path, cookie) {
  return request(path, { headers: { cookie } });
}

async function logout(cookie) {
  const response = await request('/logout', { method: 'POST', headers: { cookie } });
  await response.body?.cancel();
  return response;
}

async function signIn(t, username) {
  const response = await submitLogin(username, password);
  await response.body?.cancel();
  assert.equal(response.status, 303);
  assert.equal(response.headers.get('location'), '/', `Expected ${username} to sign in`);

  const header = sessionHeader(response);
  const cookie = header?.split(';', 1)[0];
  assert.ok(cookie && cookie !== 'session_token=', 'Expected a session cookie');
  t.after(() => logout(cookie));
  assert.ok(/(?:^|;\s*)HttpOnly(?:;|$)/i.test(header), 'Expected an HttpOnly session cookie');
  if (new URL(process.env.UNIFIEDOPS_BASE_URL ?? 'https://127.0.0.1:18444').protocol === 'https:') {
    assert.ok(/(?:^|;\s*)Secure(?:;|$)/i.test(header), 'Expected a Secure cookie over HTTPS');
  }
  return cookie;
}

test('rejects a wrong password for a known user', async () => {
  const response = await submitLogin('js-test-viewer', `wrong-${password}`);

  await response.body?.cancel();
  assert.equal(response.status, 303);
  assert.equal(response.headers.get('location'), '/login?error=invalid_credentials');
  assert.ok(!sessionHeader(response), 'An invalid login must not issue a session cookie');
});

test('accepts a signed-in session and invalidates it on logout', async (t) => {
  const cookie = await signIn(t, 'js-test-viewer');
  const dashboard = await authenticatedRequest('/', cookie);
  await dashboard.body?.cancel();
  assert.equal(dashboard.status, 200);
  assert.equal(dashboard.headers.get('cache-control'), 'no-store');

  const logoutResponse = await logout(cookie);
  assert.equal(logoutResponse.status, 303);
  assert.equal(logoutResponse.headers.get('location'), '/login');
  assert.ok(/(?:^|;\s*)Max-Age=0(?:;|$)/i.test(sessionHeader(logoutResponse) ?? ''), 'Expected the server to clear the session cookie');

  const signedOut = await authenticatedRequest('/', cookie);
  await signedOut.body?.cancel();
  assert.equal(signedOut.status, 303);
  assert.equal(signedOut.headers.get('location'), '/login?error=session_expired');
});

const roleCases = [
  {
    role: 'admin',
    orgId: eastOrg,
    orgStatus: 200,
    agentNames: ['js-east-agent', 'js-west-agent', 'js-unassigned-agent'],
    usernames: ['js-test-admin', 'js-test-operator', 'js-test-viewer'],
  },
  {
    role: 'operator',
    orgId: eastOrg,
    orgStatus: 403,
    agentNames: ['js-east-agent'],
    usernames: ['js-test-operator'],
  },
  {
    role: 'viewer',
    orgId: westOrg,
    orgStatus: 403,
    agentNames: ['js-west-agent'],
    usernames: ['js-test-viewer'],
  },
];

for (const { role, orgId, orgStatus, agentNames, usernames } of roleCases) {
  test(`${role} sees only authorized listings and organization details`, async (t) => {
    const cookie = await signIn(t, `js-test-${role}`);

    const agents = await authenticatedRequest('/api/v1/agents', cookie);
    assert.equal(agents.status, 200);
    const agentList = await agents.json();
    assert.equal(agentList.total, agentNames.length);
    assert.deepEqual(agentList.data.map((agent) => agent.hostname).sort(), [...agentNames].sort());

    const users = await authenticatedRequest('/api/v1/users', cookie);
    assert.equal(users.status, 200);
    const userList = await users.json();
    assert.equal(userList.total, usernames.length);
    assert.deepEqual(userList.data.map((user) => user.username).sort(), [...usernames].sort());

    const organization = await authenticatedRequest(`/api/v1/organizations/${orgId}`, cookie);
    assert.equal(organization.status, orgStatus);
    if (orgStatus === 200) {
      assert.equal((await organization.json()).data.id, orgId);
    } else {
      await organization.body?.cancel();
    }
  });
}

test('admin can read its tenant resources and statistics', async (t) => {
  const cookie = await signIn(t, 'js-test-admin');
  const agent = await authenticatedRequest(`/api/v1/agents/${westAgent}`, cookie);
  assert.equal(agent.status, 200);
  assert.equal((await agent.json()).id, westAgent);

  const user = await authenticatedRequest(`/api/v1/users/${viewerUser}`, cookie);
  assert.equal(user.status, 200);
  assert.equal((await user.json()).id, viewerUser);

  const stats = await authenticatedRequest('/api/v1/stats', cookie);
  assert.equal(stats.status, 200);
  assert.equal((await stats.json()).total_agents, 3);

  for (const path of [
    `/api/v1/agents/${otherAgent}`,
    `/api/v1/agents/${otherAgent}/activity`,
    `/api/v1/users/${otherUser}`,
    `/api/v1/organizations/${otherOrg}`,
    `/api/v1/organizations/${otherOrg}/agents`,
    `/api/v1/stats?organization_id=${otherOrg}`,
  ]) {
    const response = await authenticatedRequest(path, cookie);
    await response.body?.cancel();
    assert.equal(response.status, 404, path);
  }
});

test('operator can read its organization resources and statistics', async (t) => {
  const cookie = await signIn(t, 'js-test-operator');
  for (const path of [`/api/v1/agents/${eastAgent}`, `/api/v1/agents/${eastAgent}/services`, `/api/v1/users/${operatorUser}`]) {
    const response = await authenticatedRequest(path, cookie);
    await response.body?.cancel();
    assert.equal(response.status, 200, path);
  }

  const agents = await authenticatedRequest(`/api/v1/organizations/${eastOrg}/agents`, cookie);
  assert.equal(agents.status, 200);
  assert.deepEqual((await agents.json()).data.map((agent) => agent.id), [eastAgent]);

  const stats = await authenticatedRequest(`/api/v1/stats?organization_id=${eastOrg}`, cookie);
  assert.equal(stats.status, 200);
  assert.equal((await stats.json()).total_agents, 1);

  for (const path of [
    `/agents/${westAgent}`,
    `/metrics/${westAgent}`,
    `/api/v1/agents/${westAgent}`,
    `/api/v1/agents/${westAgent}/services`,
    `/api/v1/users/${viewerUser}`,
    `/api/v1/organizations/${westOrg}/agents`,
    `/api/v1/stats?organization_id=${westOrg}`,
  ]) {
    const response = await authenticatedRequest(path, cookie);
    await response.body?.cancel();
    assert.equal(response.status, 404, path);
  }
});

test('agent inventory shows the missing snapshot and hides agents outside the viewer organization', async (t) => {
  const cookie = await signIn(t, 'js-test-viewer');
  const detail = await authenticatedRequest(`/agents/${westAgent}`, cookie);
  assert.equal(detail.status, 200);
  assert.ok((await detail.text()).includes(`href="/agents/${westAgent}/inventory"`));

  const inventory = await authenticatedRequest(`/agents/${westAgent}/inventory`, cookie);
  assert.equal(inventory.status, 200);
  assert.match(await inventory.text(), /This agent has no inventory snapshot available/);

  const other = await authenticatedRequest(`/agents/${eastAgent}/inventory`, cookie);
  await other.body?.cancel();
  assert.equal(other.status, 404);
});

test('image security filters reports to the viewer organization', async (t) => {
  const cookie = await signIn(t, 'js-test-viewer');
  const page = await authenticatedRequest(`/security/images?organization_id=${westOrg}`, cookie);
  assert.equal(page.status, 200);
  const html = await page.text();
  assert.ok(html.includes(`value="${westOrg}" selected`));
  assert.ok(!html.includes(`value="${eastOrg}"`));
  assert.match(html, /No Trivy reports have been imported/);

  const other = await authenticatedRequest(`/security/images?organization_id=${eastOrg}`, cookie);
  await other.body?.cancel();
  assert.equal(other.status, 404);
});
