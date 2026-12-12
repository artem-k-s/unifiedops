"""Run from a trusted checkout. Do not execute a verifier from the download."""
import argparse
import json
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
        status = subprocess.run(cmd + ["--status-fd", "1", "--verify",
                                "SHA256SUMS.asc", "SHA256SUMS"], cwd=folder,
                                capture_output=True, text=True, check=True).stdout.splitlines()
        valid = [s.split() for s in status if s.startswith("[GNUPG:] VALIDSIG ")]
        require(len(valid) == 1 and valid[0][-1] == fingerprint and valid[0][9] in ("8", "9", "10"),
                "Unapproved signer or digest")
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
        os.rename(root, args.stage)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("--version", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--key", required=True, type=Path)
    parser.add_argument("--fingerprint", required=True)
    parser.add_argument("--target", choices=TARGETS)
    parser.add_argument("--stage", type=Path)
    args = parser.parse_args()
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
    except (OSError, subprocess.CalledProcessError, ValueError, tarfile.TarError) as error:
        raise SystemExit(f"Verification failed: {error}") from error
