"""Check file destinations of added inline relative Markdown links."""

import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit

INLINE_LINK = re.compile(r"\]\(<?([^\s)>]+)>?(?:\s+\"[^\"]*\")?\)")


def main(base):
    changed = subprocess.check_output(
        ["git", "diff", "--name-only", "--diff-filter=ACMR", "-z", base, "HEAD", "--", "*.md"]
    )
    failed = False
    for filename in filter(None, changed.decode().split("\0")):
        document = Path(filename)
        diff = subprocess.check_output(
            ["git", "diff", "--no-ext-diff", "--no-renames", "--unified=0", base, "HEAD", "--", filename],
            text=True,
        )
        for line in diff.splitlines():
            if not line.startswith("+") or line.startswith("+++"):
                continue
            for match in INLINE_LINK.finditer(line):
                target = urlsplit(match[1])
                if target.scheme or target.netloc or not target.path or target.path.startswith("/"):
                    continue
                if not (document.parent / unquote(target.path)).exists():
                    print(f"{document}: missing link target {match[1]}", file=sys.stderr)
                    failed = True
    return int(failed)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))
