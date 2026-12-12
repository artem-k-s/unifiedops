"""Generate deterministic CycloneDX from the modules actually linked into each Go executable."""
import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import quote

NUM = r"(?:0|[1-9][0-9]*)"
ID = rf"(?:{NUM}|[0-9]*[A-Za-z-][A-Za-z0-9-]*)"
SEMVER = rf"{NUM}\.{NUM}\.{NUM}(?:-{ID}(?:\.{ID})*)?(?:\+[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)?"
TARGETS = ("linux-amd64", "linux-arm64", "windows-amd64")


def validate(version):
    if not re.fullmatch(SEMVER, version) or len(version) > 80:
        raise SystemExit("Invalid SemVer")


def binary(version, app, target):
    suffix = ".exe" if target.startswith("windows") else ""
    return f"unifiedops-{version}-{app}-{target}{suffix}"


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def write_json(path, data):
    path.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n", encoding="utf-8")


def build(version, commit, out):
    components, dependencies = {}, []
    for target in TARGETS:
        for app in ("control-plane", "infra-agent"):
            name = binary(version, app, target)
            path = out / name
            info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", path]))
            settings = {s["Key"]: s["Value"] for s in info["Settings"]}
            if (settings["GOOS"] + "-" + settings["GOARCH"] != target
                    or settings["CGO_ENABLED"] != "0" or settings["-trimpath"] != "true"):
                raise SystemExit(f"Unexpected build settings for {name}")
            components[name] = {"bom-ref": name, "type": "application", "name": name,
                                "version": version, "hashes": [{"alg": "SHA-256", "content": digest(path)}]}
            refs = []
            for mod in info["Deps"] + [{"Path": "stdlib", "Version": info["GoVersion"][2:]}]:
                if "Replace" in mod:
                    raise SystemExit("Review module replacements before release")
                ref = "pkg:golang/" + quote(mod["Path"]) + "@" + quote(mod["Version"])
                components[ref] = {"bom-ref": ref, "type": "library", "name": mod["Path"],
                                   "version": mod["Version"], "purl": ref}
                refs.append(ref)
            dependencies.append({"ref": name, "dependsOn": sorted(refs)})
    write_json(out / "sbom.cdx.json", {"bomFormat": "CycloneDX", "specVersion": "1.5", "version": 1,
               "components": [components[k] for k in sorted(components)], "dependencies": dependencies})
    write_json(out / "release.json", {"version": version, "commit": commit, "schema": "026",
                                     "postgres": 15, "go": info["GoVersion"]})
    sums = "".join(f"{digest(p)}  {p.name}\n" for p in sorted(out.iterdir()))
    (out / "SHA256SUMS").write_text(sums, encoding="ascii")


if __name__ == "__main__":
    validate(sys.argv[2])
    if sys.argv[1] == "build":
        build(sys.argv[2], sys.argv[3], Path(sys.argv[4]))
