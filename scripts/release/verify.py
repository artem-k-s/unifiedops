"""Run from a trusted checkout. Do not execute a verifier from the download."""
import argparse
import json
import sqlite3
import stat
from contextlib import closing
import os
import re
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

from manifest import TARGETS, binary, digest, validate


def require(condition, reason):
    if not condition:
        raise SystemExit(reason)


def authenticate(folder, public_key, fingerprint):
    require(re.fullmatch(r"[A-F0-9]{40}", fingerprint), "Expected full primary fingerprint")
    with tempfile.TemporaryDirectory() as home:
        cmd = ["gpg", "--no-options", "--homedir", home, "--batch", "--no-tty",
               "--no-auto-key-retrieve"]
        subprocess.run(cmd + ["--import", str(public_key.resolve())], check=True, capture_output=True)
        keys = subprocess.check_output(cmd + ["--with-colons", "--list-keys", fingerprint],
                                       text=True).splitlines()
        records = {}
        for line in keys:
            fields = line.split(":")
            if fields[0] in ("pub", "sub"):
                record = fields
            elif fields[0] == "fpr":
                records[fields[9]] = record
        root = records[fingerprint]
        require(root[0] == "pub" and root[16] == "ed25519"
                and re.sub("[A-Z]", "", root[11]) == "c" and root[6]
                and root[1] not in ("e", "r", "d", "i"), "Invalid certification root")
        status = subprocess.run(cmd + ["--status-fd", "1", "--verify",
                                "SHA256SUMS.asc", "SHA256SUMS"], cwd=folder,
                                capture_output=True, text=True, check=True).stdout.splitlines()
        valid = [s.split() for s in status if s.startswith("[GNUPG:] VALIDSIG ")]
        require(len(valid) == 1 and valid[0][-1] == fingerprint and valid[0][9] in ("8", "9", "10"),
                "Unapproved signer or digest")
        signer = records[valid[0][2]]
        require(signer[0] == "sub" and signer[16] == "ed25519" and "s" in signer[11]
                and signer[6] and signer[1] not in ("e", "r", "d", "i"), "Invalid signing subkey")
        require(not any(s.split()[1] in {"EXPKEYSIG", "EXPSIG", "REVKEYSIG", "BADSIG", "ERRSIG"}
                        for s in status if s.startswith("[GNUPG:] ")), "Invalid signature status")


def verify(args, folder):
    validate(args.version)
    require(re.fullmatch("[0-9a-f]{40}", args.commit), "Full commit SHA required")
    archive = f"unifiedops-{args.version}-pilot.tar.gz"
    names = {archive, "RELEASE-NOTES.md", "release.json", "sbom.cdx.json"}
    names.update(binary(args.version, app, target) for app in ("control-plane", "infra-agent")
                 for target in TARGETS)
    expected = names | {"SHA256SUMS", "SHA256SUMS.asc"}
    require({p.name for p in args.directory.iterdir()} == expected, "Unexpected or missing artifacts")
    for name in expected:
        path = args.directory / name
        require(not path.is_symlink() and path.is_file(), "Regular files required")
        shutil.copyfile(path, folder / name)
    authenticate(folder, args.key, args.fingerprint.upper())
    sums = "".join(f"{digest(folder / name)}  {name}\n" for name in sorted(names))
    require((folder / "SHA256SUMS").read_bytes() == sums.encode("ascii"), "Checksum mismatch")
    meta = json.loads((folder / "release.json").read_bytes())
    require((meta["version"], meta["commit"], meta["schema"], meta["postgres"]) ==
            (args.version, args.commit, "026", 15), "Unexpected version, source or schema")
    return folder / archive


def precedence(version):
    validate(version)
    core, _, pre = version.split("+")[0].partition("-")
    parts = tuple((0, int(x)) if x.isdigit() else (1, x) for x in pre.split("."))
    return tuple(map(int, core.split("."))), not pre, parts


def journal(path, bootstrap):
    require(os.name == "posix" and path.is_absolute() and ".." not in path.parts,
            "Use an absolute local POSIX journal path")
    uid = os.geteuid()
    for parent in reversed(path.parents):
        info = parent.lstat()
        sticky = info.st_uid == 0 and info.st_mode & stat.S_ISVTX
        require(stat.S_ISDIR(info.st_mode) and info.st_uid in (0, uid)
                and (not info.st_mode & 0o022 or sticky), "Unsafe journal ancestor")
    require(info.st_uid == uid and stat.S_IMODE(info.st_mode) == 0o700,
            "Private journal directory required")
    if bootstrap:
        os.close(os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
    for suffix in ("", "-journal", "-wal", "-shm"):
        try:
            item = Path(str(path) + suffix).lstat()
        except FileNotFoundError:
            if suffix:
                continue
            raise
        require(stat.S_ISREG(item.st_mode) and item.st_uid == uid and item.st_nlink == 1
                and stat.S_IMODE(item.st_mode) == 0o600, "Unsafe journal file")
    return sqlite3.connect(path.as_uri() + "?mode=rw", uri=True)


def authorize(args):
    with closing(journal(args.state, args.bootstrap)) as db, db:
        db.execute("BEGIN IMMEDIATE")
        if args.bootstrap:
            db.execute("""CREATE TABLE history(version TEXT, sha TEXT, target TEXT,
                        ticket TEXT UNIQUE, operator INTEGER, utc TEXT DEFAULT CURRENT_TIMESTAMP,
                        status TEXT NOT NULL DEFAULT 'reserved'
                        CHECK(status IN ('reserved','installed','failed')),
                        finished TEXT, finished_by INTEGER)""")
        rows = db.execute("SELECT version,sha,target,ticket,status FROM history ORDER BY rowid").fetchall()
        require(bool(rows) != args.bootstrap, "Unexpected release history")
        if rows:
            require(rows[-1][2] == args.target, "Different deployment target")
            require(rows[-1][4] != "reserved", "Resolve pending reservation first")
            if args.rollback:
                require(re.fullmatch(r"[A-Za-z0-9_-]{3,80}", args.rollback)
                        and not any(r[3] == args.rollback for r in rows), "Invalid or reused ticket")
                installed = [r for r in rows if r[4] == "installed"]
                require(installed and precedence(args.version) < precedence(installed[-1][0])
                        and any(r[:2] == (args.version, args.commit) for r in installed),
                        "Rollback requires an earlier installed release")
            else:
                require(precedence(args.version) > max(precedence(r[0]) for r in rows),
                        "Downgrade or replay")
        db.execute("INSERT INTO history(version,sha,target,ticket,operator) VALUES(?,?,?,?,?)",
                   (args.version, args.commit, args.target, args.rollback, os.geteuid()))
        return db.execute("SELECT last_insert_rowid()").fetchone()[0]


def finish(state, reservation, version, commit, status):
    require(status in ("installed", "failed"), "Invalid outcome")
    with closing(journal(state, False)) as db, db:
        result = db.execute("""UPDATE history SET status=?, finished=CURRENT_TIMESTAMP, finished_by=?
                            WHERE rowid=? AND version=? AND sha=? AND status='reserved'""",
                            (status, os.geteuid(), reservation, version, commit))
        require(result.rowcount == 1, "No matching pending reservation")


def stage(args, folder, archive):
    # Extract the exact bytes that passed verification. Never overwrite an installed version.
    require(not args.stage.exists() and not args.stage.is_symlink(), "Use a new staging directory")
    with tempfile.TemporaryDirectory(dir=args.stage.parent) as temp:
        dest = Path(temp)
        if args.target.startswith("linux"):
            with tarfile.open(archive, "r:gz") as tar:
                for item in tar:
                    require(item.name.startswith("unifiedops/") or item.name == "unifiedops", "Bad prefix")
                    require(item.isdir() or item.isfile(), "Links and devices forbidden")
                    tar.extract(item, dest, filter="data")
            root = dest / "unifiedops"
            require((root / "VERSION").read_text().strip() == args.version, "Kit version mismatch")
            release = root / "control-plane-go/release"
            release.mkdir()
            cp = folder / binary(args.version, "control-plane", args.target)
            shutil.copyfile(cp, release / "control-plane")
            (root / "release.sha256").write_text(digest(cp) + "  control-plane-go/release/control-plane\n")
        else:
            root = dest / "unifiedops"
            root.mkdir()
            shutil.copyfile(folder / binary(args.version, "control-plane", args.target), root / "control-plane.exe")
        agent = root / ("infra-agent.exe" if args.target.startswith("windows") else "infra-agent")
        shutil.copyfile(folder / binary(args.version, "infra-agent", args.target), agent)
        agent.chmod(0o755)
        reservation = authorize(args)
        print("Reserved", reservation, flush=True)
        try:
            os.rename(root, args.stage)
        except OSError:
            finish(args.state, reservation, args.version, args.commit, "failed")
            raise


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path, nargs="?")
    parser.add_argument("--version", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--key", type=Path)
    parser.add_argument("--fingerprint")
    parser.add_argument("--target", choices=TARGETS)
    parser.add_argument("--stage", type=Path)
    parser.add_argument("--state", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--bootstrap", action="store_true")
    mode.add_argument("--rollback", metavar="APPROVAL_ID")
    mode.add_argument("--finish", choices=("installed", "failed"))
    parser.add_argument("--reservation", type=int)
    args = parser.parse_args()
    if args.finish:
        require(args.state and args.reservation and not any((args.directory, args.target, args.stage,
                                                            args.key, args.fingerprint)),
                "Finish requires state and reservation only with version and commit")
        finish(args.state, args.reservation, args.version, args.commit, args.finish)
        print(args.finish, args.reservation)
        return
    require(args.directory and args.key and args.fingerprint and args.reservation is None,
            "Verification requires directory, key and fingerprint")
    require(bool(args.stage) == bool(args.state) and
            (args.stage or not (args.bootstrap or args.rollback)), "Staging requires --state")
    require(bool(args.target) == bool(args.stage), "Use --target with --stage")
    with tempfile.TemporaryDirectory() as temp:
        folder = Path(temp)
        archive = verify(args, folder)
        if args.stage:
            stage(args, folder, archive)
    print("Verified", args.version, args.commit)


if __name__ == "__main__":
    try:
        main()
    except (OSError, sqlite3.Error, subprocess.CalledProcessError, ValueError, tarfile.TarError) as error:
        raise SystemExit(f"Verification failed: {error}") from error
