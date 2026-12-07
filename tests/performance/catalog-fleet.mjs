import assert from 'node:assert/strict';
import { performance } from 'node:perf_hooks';
import { request } from '../js/http.mjs';

const password = process.env.UNIFIEDOPS_TEST_PASSWORD;
assert.ok(password);
const east = '20000000-0000-4000-8000-000000000001';
const west = '20000000-0000-4000-8000-000000000002';

async function login(username) {
  const response = await request('/login', {
    method: 'POST',
    body: new URLSearchParams({ username, password }),
  });
  assert.equal(response.status, 303);
  await response.body?.cancel();
  const header = response.headers.getSetCookie().find(value => value.startsWith('session_token='));
  assert.ok(header);
  return header.split(';', 1)[0];
}

async function get(path, cookie) {
  const response = await request(path, { headers: { cookie } });
  assert.equal(response.status, 200, path);
  return response.json();
}

async function measure(label, path, cookie, verify) {
  const durations = [];
  for (let attempt = 0; attempt < 21; attempt++) {
    const start = performance.now();
    const result = await get(path, cookie);
    const duration = performance.now() - start;
    verify(result);
    if (attempt > 0) durations.push(duration);
  }
  durations.sort((a, b) => a - b);
  const percentile = rank => durations[Math.ceil(durations.length * rank) - 1].toFixed(1);
  console.log(`${label}: p50 ${percentile(.5)} ms, p95 ${percentile(.95)} ms`);
}

const [admin, viewer] = await Promise.all([login('js-test-admin'), login('js-test-viewer')]);
const firstPage = await get('/api/v1/assets?limit=50', admin);
assert.equal(firstPage.assets.length, 50);
assert.ok(firstPage.next_cursor);
const firstIDs = new Set(firstPage.assets.map(asset => asset.id));
const nextPagePath = '/api/v1/assets?limit=50&cursor=' + encodeURIComponent(firstPage.next_cursor);

await measure('Catalog first page', '/api/v1/assets?limit=50', admin, page => {
  assert.equal(page.assets.length, 50);
  assert.ok(page.next_cursor);
});
await measure('Catalog continuation', nextPagePath, admin, page => {
  assert.equal(page.assets.length, 50);
  assert.ok(page.assets.every(asset => !firstIDs.has(asset.id)));
});
await measure('Viewer organization filter', '/api/v1/assets?kind=installed_package&limit=50&organization_id=' + west, viewer, page => {
  assert.equal(page.assets.length, 50);
  assert.ok(page.assets.every(asset => asset.organization_id === west));
});
await measure('Search for a single package', '/api/v1/assets?kind=installed_package&q=FLEET-UNIQUE-MARKER', admin, page => {
  assert.equal(page.assets.length, 1);
  assert.equal(page.assets[0].organization_id, east);
  assert.equal(page.assets[0].name, 'fleet-unique-marker');
});

const hostSearch = await get('/api/v1/assets?kind=host&q=fleet-node-0001', admin);
assert.equal(hostSearch.assets.length, 1);
const [host] = hostSearch.assets;
await measure('Host details and related assets', '/api/v1/assets/' + host.id, admin, detail => {
  assert.ok(detail.observed_in_latest_snapshot);
  assert.equal(detail.relationship_total, 107);
  assert.equal(detail.relationships.length, 50);
});
await measure('Tenant Trivy summary', '/api/v1/security/trivy/summary', admin, summary => {
  assert.equal(summary.image_assets, 300);
  assert.equal(summary.scanned_images, 300);
  assert.equal(summary.excepted_findings, 30);
  assert.equal(summary.severity_counts.critical, 2400);
  assert.equal(summary.priority_findings.length, 50);
});

await measure('Reported image fixes', '/api/v1/security/trivy/fixes?kind=docker_image&q=fleet-package-001', admin, page => {
  assert.equal(page.total, 300);
  assert.equal(page.candidates.length, 25);
  assert.ok(page.candidates.every(candidate => candidate.highest_severity === 'CRITICAL' &&
    candidate.finding_count >= 39 && candidate.fixed_version === '2.4-2'));
});

const denied = await request('/api/v1/assets/' + host.id, { headers: { cookie: viewer } });
assert.equal(denied.status, 404);
await denied.body?.cancel();
const concurrentDurations = [];
await Promise.all(Array.from({ length: 8 }, async (_, worker) => {
  for (let item = 0; item < 6; item++) {
    const start = performance.now();
    if ((worker + item) % 4 === 0) {
      const result = await get('/api/v1/security/trivy/summary', admin);
      assert.equal(result.excepted_findings, 30);
    } else {
      const page = await get('/api/v1/assets?kind=installed_package&limit=50', viewer);
      assert.equal(page.assets.length, 50);
      assert.ok(page.assets.every(asset => asset.organization_id === west));
    }
    concurrentDurations.push(performance.now() - start);
  }
}));
concurrentDurations.sort((a, b) => a - b);
const concurrentP95 = concurrentDurations[Math.ceil(concurrentDurations.length * .95) - 1].toFixed(1);
console.log(`Concurrent catalog and Trivy reads (8 workers, 48 requests): p95 ${concurrentP95} ms`);
console.log('All fleet consistency and organization checks passed.');
