"""Writes THIRD_PARTY_NOTICES.md: the licences of the libraries in the app.

Run it from anywhere after `npm ci` in frontend/, when the libraries change.
"""
import json, os, pathlib, subprocess

root = pathlib.Path(__file__).resolve().parent.parent
found = {}


def licence_text(folder):
    files = sorted(p for p in pathlib.Path(folder).iterdir()
                   if p.is_file() and p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING")))
    return files[0].read_text(errors="replace").strip() if files else None


for system, cgo in (("linux", "1"), ("darwin", "1"), ("darwin", "0"), ("windows", "0")):
    tags = "production,purego" if (system, cgo) == ("darwin", "0") else "production"
    out = subprocess.run(
        ["go", "list", "-deps", "-tags", tags, "-f",
         "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "."],
        cwd=root, check=True, capture_output=True, text=True,
        env={**os.environ, "GOOS": system, "GOARCH": "arm64" if system == "darwin" else "amd64", "CGO_ENABLED": cgo}).stdout
    for line in filter(None, out.splitlines()):
        name, version, folder = line.split("\t")
        found[f"{name} {version}"] = licence_text(folder)

goroot = subprocess.run(["go", "env", "GOROOT"], check=True, capture_output=True, text=True).stdout.strip()
found["The Go standard library"] = licence_text(goroot)

lock = json.loads((root / "frontend/package-lock.json").read_text())
for path, info in lock["packages"].items():
    name = path.removeprefix("node_modules/")
    # Tailwind is a build tool, but part of its stylesheet ends up in the app.
    if path and not name.startswith("@types/") and name != "csstype" and (not info.get("dev") or name == "tailwindcss"):
        found[f"{name} {info['version']}"] = licence_text(root / "frontend" / path)

# This one comes from the Wails repository, and its package has no licence file.
wails = next(text for name, text in found.items() if name.startswith("github.com/wailsapp/wails"))
found = {n: text or (wails if n.startswith("@wailsio/") else None) for n, text in found.items()}

missing = [n for n, text in found.items() if not text]
if missing:
    raise SystemExit(f"No licence file for: {', '.join(missing)}")

parts = ["# Third-party notices\n\nOpsLocker includes the software and fonts below. `scripts/notices.py` makes this file.\n"]
parts += [f"## {name}\n\n```text\n{text}\n```\n" for name, text in sorted(found.items(), key=lambda x: x[0].lower())]
(root / "THIRD_PARTY_NOTICES.md").write_text("\n".join(parts))
print(f"{len(found)} notices")
