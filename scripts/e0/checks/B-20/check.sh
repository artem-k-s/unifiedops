#!/usr/bin/env bash
# B-20 - independent audit archive: append-only hash chain written to an S3 bucket
# with Object Lock (WORM), integrity verification, tamper/deletion detection and an
# archive restore drill.
#
# Contract: exit 0 = PASS, exit 2 = REQUIRED_PENDING, other = FAIL.
# Cloud runner only (Docker). The stand is SeaweedFS (S3 API server that implements
# Object Lock retention/legal hold and refuses protected deletions); the resolved
# image digest is printed so the evidence is bound to an exact build. The MinIO
# community images are no longer published (Docker Hub/Quay return 404/401), so
# SeaweedFS is the first available S3-compatible stand with real Object Lock support.
# No real cloud, no real credentials, no customer data.
set -uo pipefail

IMG="chrislusf/seaweedfs:latest"
SUFFIX="$$"
WEED="e0-b20-weed-${SUFFIX}"
PORT=8333
HOSTPORT=18333
ROOT="$(mktemp -d /tmp/e0-b20.XXXXXX)"

fail() { printf 'B-20: FAIL: %s\n' "$*" >&2; exit 1; }
ok() { printf 'B-20: OK: %s\n' "$*"; }
step() { printf 'B-20: -- %s\n' "$*"; }

cleanup() {
  docker rm -f "$WEED" >/dev/null 2>&1 || true
  rm -rf -- "$ROOT"
}
trap cleanup EXIT INT TERM

command -v docker >/dev/null 2>&1 || fail "docker is not available in this runner"

AK="e0admin$(openssl rand -hex 6)"
SK="$(openssl rand -hex 20)"

cat >"$ROOT/s3.json" <<JSON
{
  "identities": [
    {
      "name": "e0admin",
      "credentials": [{"accessKey": "${AK}", "secretKey": "${SK}"}],
      "actions": ["Admin", "Read", "Write", "List", "Tagging"]
    }
  ]
}
JSON

step "starting the S3-compatible stand with Object Lock support (${IMG})"
docker pull -q "$IMG" >/dev/null 2>"$ROOT/pull.err" || fail "cannot pull ${IMG}: $(tail -n 2 "$ROOT/pull.err")"
step "resolved image: $(docker image inspect --format '{{index .RepoDigests 0}}' "$IMG" 2>/dev/null || echo "${IMG}")"
docker run -d --name "$WEED" -p "${HOSTPORT}:${PORT}" \
  -v "$ROOT/s3.json:/etc/seaweedfs/s3.json:ro" \
  "$IMG" server -dir=/data -ip.bind=0.0.0.0 -s3 -s3.port="${PORT}" -s3.config=/etc/seaweedfs/s3.json \
  >/dev/null 2>&1 || fail "cannot start the S3 stand"

PY=python3
if ! "$PY" -c 'import boto3, botocore' >/dev/null 2>&1; then
  step "installing boto3 (test client only)"
  if ! "$PY" -m pip install --quiet --disable-pip-version-check --break-system-packages boto3 >"$ROOT/pip.log" 2>&1; then
    "$PY" -m venv "$ROOT/venv" >"$ROOT/venv.log" 2>&1 \
      && "$ROOT/venv/bin/pip" install --quiet boto3 >>"$ROOT/pip.log" 2>&1 \
      || fail "cannot install boto3: $(tail -n 3 "$ROOT/pip.log")"
    PY="$ROOT/venv/bin/python"
  fi
fi
"$PY" -c 'import boto3' >/dev/null 2>&1 || fail "boto3 is not importable"

step "running archive scenario (write, retention, integrity, tamper, restore drill)"
"$PY" - "$HOSTPORT" "$AK" "$SK" <<'PY'
import datetime
import hashlib
import json
import sys
import time

import boto3
from botocore.config import Config
from botocore.exceptions import BotoCoreError, ClientError

PORT, AK, SK = sys.argv[1], sys.argv[2], sys.argv[3]
ENDPOINT = "http://127.0.0.1:%s" % PORT
BUCKET = "unifiedops-audit-archive"
BATCHES = 5
EVENTS_PER_BATCH = 3


def ok(msg):
    print("B-20: OK: %s" % msg, flush=True)


def fail(msg):
    print("B-20: FAIL: %s" % msg, file=sys.stderr, flush=True)
    sys.exit(1)


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":")).encode()


def sha256_hex(raw):
    return hashlib.sha256(raw).hexdigest()


def client():
    return boto3.client(
        "s3",
        endpoint_url=ENDPOINT,
        aws_access_key_id=AK,
        aws_secret_access_key=SK,
        region_name="us-east-1",
        config=Config(signature_version="s3v4", s3={"addressing_style": "path"}, retries={"max_attempts": 3}),
    )


def is_denied(exc):
    if not isinstance(exc, ClientError):
        return False
    code = str(exc.response.get("Error", {}).get("Code", ""))
    status = int(exc.response.get("ResponseMetadata", {}).get("HTTPStatusCode", 0) or 0)
    return code in {"AccessDenied", "InvalidRequest", "PreconditionFailed", "MethodNotAllowed"} or status in {403, 409, 405}


def body_for(seq, prev_hash, events):
    payload = {"seq": seq, "events": events, "prev_hash": prev_hash}
    payload["hash"] = sha256_hex(prev_hash.encode() + canonical(events) + str(seq).encode())
    return json.dumps(payload, sort_keys=True, separators=(",", ":")).encode()


def verify_chain(documents):
    """Return (ok, reason) for an ordered list of decoded batch documents."""
    prev = ""
    for index, doc in enumerate(documents, start=1):
        if doc.get("seq") != index:
            return False, "batch order broken at position %d" % index
        if doc.get("prev_hash") != prev:
            return False, "previous-hash link broken at batch %d" % doc.get("seq")
        expected = sha256_hex(prev.encode() + canonical(doc.get("events")) + str(doc.get("seq")).encode())
        if doc.get("hash") != expected:
            return False, "content hash mismatch at batch %d" % doc.get("seq")
        prev = doc["hash"]
    return True, "chain of %d batches verified" % len(documents)


s3 = client()
last_error = None
for _ in range(90):
    try:
        s3.list_buckets()
        last_error = None
        break
    except (ClientError, BotoCoreError) as exc:
        last_error = exc
        time.sleep(2)
if last_error is not None:
    fail("the S3 stand did not answer: %s" % last_error)
ok("S3 stand answers on 127.0.0.1:%s" % PORT)

try:
    s3.create_bucket(Bucket=BUCKET, ObjectLockEnabledForBucket=True)
except ClientError as exc:
    fail("cannot create an Object Lock bucket: %s" % exc)
try:
    s3.put_object_lock_configuration(Bucket=BUCKET, ObjectLockConfiguration={"ObjectLockEnabled": "Enabled"})
except ClientError as exc:
    print("B-20: note: bucket was expected to be created with Object Lock: %s" % exc, flush=True)
try:
    lock = s3.get_object_lock_configuration(Bucket=BUCKET)
except ClientError as exc:
    fail("the stand does not expose Object Lock configuration: %s" % exc)
if lock.get("ObjectLockConfiguration", {}).get("ObjectLockEnabled") != "Enabled":
    fail("Object Lock is not enabled on the archive bucket: %s" % lock)
try:
    if s3.get_bucket_versioning(Bucket=BUCKET).get("Status") != "Enabled":
        s3.put_bucket_versioning(Bucket=BUCKET, VersioningConfiguration={"Status": "Enabled"})
except ClientError as exc:
    fail("cannot verify bucket versioning (required by Object Lock): %s" % exc)
ok("archive bucket has Object Lock enabled and versioning on")

retain_until = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=1)
prev_hash = ""
source_events = []
written = []
for seq in range(1, BATCHES + 1):
    events = [
        {
            "event_id": "e0-%04d-%04d" % (seq, item),
            "action": "auth.login",
            "actor": "user-%d" % item,
            "result": "success",
        }
        for item in range(1, EVENTS_PER_BATCH + 1)
    ]
    source_events.extend(events)
    body = body_for(seq, prev_hash, events)
    key = "audit/batch-%04d.json" % seq
    try:
        response = s3.put_object(
            Bucket=BUCKET,
            Key=key,
            Body=body,
            ContentType="application/json",
            ObjectLockMode="GOVERNANCE",
            ObjectLockRetainUntilDate=retain_until,
        )
    except ClientError as exc:
        fail("cannot append batch %d to the archive: %s" % (seq, exc))
    if not response.get("VersionId"):
        fail("write of batch %d returned no version id; append-only versioning is missing" % seq)
    prev_hash = json.loads(body)["hash"]
    written.append({"seq": seq, "key": key, "version": response["VersionId"], "body": body, "hash": prev_hash})
ok("appended %d audit batches; every write returned a version id" % BATCHES)

manifest = {"schema": "e0-audit-batch/v1", "count": BATCHES, "tip": prev_hash}
manifest_body = canonical(manifest)
try:
    manifest_write = s3.put_object(
        Bucket=BUCKET,
        Key="audit/manifest.json",
        Body=manifest_body,
        ContentType="application/json",
        ObjectLockMode="GOVERNANCE",
        ObjectLockRetainUntilDate=retain_until,
    )
except ClientError as exc:
    fail("cannot write the archive manifest: %s" % exc)
if not manifest_write.get("VersionId"):
    fail("the archive manifest was written without a version id")
ok("archive manifest with the chain tip was written (version present)")

for item in written:
    try:
        retention = s3.get_object_retention(Bucket=BUCKET, Key=item["key"], VersionId=item["version"])
    except ClientError as exc:
        fail("cannot read retention for %s: %s" % (item["key"], exc))
    mode = retention.get("Retention", {}).get("Mode")
    until = retention.get("Retention", {}).get("RetainUntilDate")
    if mode != "GOVERNANCE" or until is None or until <= retain_until - datetime.timedelta(minutes=5):
        fail("retention was not applied to %s: %s" % (item["key"], retention))
ok("immutability retention (GOVERNANCE) is confirmed on every archived batch")

try:
    s3.put_object_legal_hold(Bucket=BUCKET, Key=written[-1]["key"], LegalHold={"Status": "ON"})
    hold = s3.get_object_legal_hold(Bucket=BUCKET, Key=written[-1]["key"])
except ClientError as exc:
    fail("cannot set an independent legal hold on the newest batch: %s" % exc)
if hold.get("LegalHold", {}).get("Status") != "ON":
    fail("legal hold was not applied: %s" % hold)
ok("independent legal hold is active on the newest batch")

try:
    versions = s3.list_object_versions(Bucket=BUCKET, Prefix="audit/").get("Versions", [])
except ClientError as exc:
    fail("cannot list archive versions: %s" % exc)
if len(versions) != BATCHES + 1:
    fail("archive version listing is incomplete: %d versions, expected %d" % (len(versions), BATCHES + 1))
ok("archive lists %d immutable versions (one per write)" % len(versions))

documents = []
for item in written:
    try:
        payload = s3.get_object(Bucket=BUCKET, Key=item["key"], VersionId=item["version"])["Body"].read()
    except ClientError as exc:
        fail("cannot read back %s: %s" % (item["key"], exc))
    if payload != item["body"]:
        fail("archived bytes differ from the bytes that were written for %s" % item["key"])
    document = json.loads(payload)
    if document.get("hash") != item["hash"]:
        fail("archived hash differs from the write-time hash for %s" % item["key"])
    documents.append(document)

chain_ok, reason = verify_chain(documents)
if not chain_ok:
    fail("hash chain verification failed: %s" % reason)
ok("integrity verification passed: %s" % reason)

tip_reader = json.loads(s3.get_object(Bucket=BUCKET, Key="audit/manifest.json")["Body"].read())
if tip_reader.get("tip") != prev_hash or tip_reader.get("count") != BATCHES:
    fail("archive manifest does not match the verified chain tip")
ok("manifest tip matches the verified chain tip")

# Deletion must be refused for a batch, for a page of batches and for the legal hold.
try:
    s3.delete_object(Bucket=BUCKET, Key=written[0]["key"], VersionId=written[0]["version"])
    fail("deletion of an archived batch succeeded; the archive is not append-only")
except ClientError as exc:
    if not is_denied(exc):
        fail("deletion of an archived batch failed for an unexpected reason: %s" % exc)
    ok("deletion of an archived batch is refused (%s)" % exc.response["Error"]["Code"])

try:
    page = s3.delete_objects(
        Bucket=BUCKET,
        Delete={"Objects": [{"Key": written[1]["key"], "VersionId": written[1]["version"]}], "Quiet": False},
    )
except ClientError as exc:
    if not is_denied(exc):
        fail("batch delete of archived batches failed for an unexpected reason: %s" % exc)
    ok("bulk deletion of archived batches is refused (%s)" % exc.response["Error"]["Code"])
else:
    if page.get("Deleted"):
        fail("bulk deletion of archived batches succeeded; the archive is not append-only")
    ok("bulk deletion of archived batches is refused without deleting anything")

try:
    s3.delete_object(Bucket=BUCKET, Key=written[-1]["key"], VersionId=written[-1]["version"])
    fail("deletion of a batch under legal hold succeeded")
except ClientError as exc:
    if not is_denied(exc):
        fail("deletion under legal hold failed for an unexpected reason: %s" % exc)
    ok("deletion of a legal-hold batch is refused (%s)" % exc.response["Error"]["Code"])

# Substitution: a locked version must never change. A write may only append a new
# version, and that new content must be detectable as a chain mismatch.
substituted_version = None
try:
    response = s3.put_object(Bucket=BUCKET, Key=written[1]["key"], Body=b'{"seq":2,"tampered":true}')
    substituted_version = response.get("VersionId")
except ClientError as exc:
    if not is_denied(exc):
        fail("substitution of an archived batch failed for an unexpected reason: %s" % exc)

original = s3.get_object(Bucket=BUCKET, Key=written[1]["key"], VersionId=written[1]["version"])["Body"].read()
if original != written[1]["body"]:
    fail("the locked version changed after a substitution attempt")
if substituted_version is None:
    ok("substitution of archived content is refused and the locked version is intact")
else:
    latest = s3.get_object(Bucket=BUCKET, Key=written[1]["key"])["Body"].read()
    if latest == original:
        fail("substitution wrote an identical body; no evidence of detection")
    try:
        decoded = json.loads(latest)
        matches_chain = decoded.get("hash") == written[1]["hash"]
    except ValueError:
        matches_chain = False
    if matches_chain:
        fail("tampered content is indistinguishable from the recorded hash chain")
    ok("substitution could only append a new version; the locked version is intact and the chain mismatch is detectable")

# The verifier itself must detect a corrupted copy (simulated tampering outside the archive).
tampered = json.loads(json.dumps(documents[2]))
tampered["events"][0]["actor"] = "intruder"
chain_ok, reason = verify_chain(documents[:2] + [tampered] + documents[3:])
if chain_ok:
    fail("integrity verification did not detect a tampered batch")
ok("tampered copy is detected by the hash chain: %s" % reason)

# Restore drill: rebuild the audit log from the immutable archive only.
restored_events = []
for document in documents:
    restored_events.extend(document.get("events", []))
if restored_events != source_events:
    fail("restore drill produced a different audit log (%d vs %d events)" % (len(restored_events), len(source_events)))
ok("restore drill: %d audit events rebuilt from the archive and matched the source log" % len(restored_events))

print("B-20: PASS: append-only archive with Object Lock, hash-chain integrity, tamper/deletion detection and restore drill verified", flush=True)
PY
rc=$?
if [ "$rc" -ne 0 ]; then
  step "collecting stand diagnostics"
  docker inspect --format 'B-20: container state: {{.State.Status}} exit={{.State.ExitCode}}' "$WEED" 2>&1 || true
  docker logs --tail 40 "$WEED" 2>&1 || true
  fail "archive scenario failed (see B-20: FAIL above)"
fi
printf 'B-20: PASS: independent audit archive verified (append-only, hash chain, tamper detection, restore drill)\n'
