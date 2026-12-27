#!/usr/bin/env python3
"""Writes the license notices of the software Trestle ships, which those licenses ask to go with
every copy. Each part carries its own:

  runner    the Go modules in the trestle binary, printed by `trestle licenses`
  apple     Sparkle and the transcript's packages, in the Mac app's About panel with the other two
  adapter   the Claude line's adapter, as the file beside it in lines/claude
  linux     the transcript's packages and what the Linux app links statically, in its packages

Run it after changing a dependency or the adapter's version. Scripts/build-and-test.sh checks them.
`apple` reads what Scripts/build-and-test.sh last built, and `adapter` downloads from GitHub and npm,
except that checking it only compares the adapter's version. `linux` needs the transcript's packages
installed, and downloads the libraries' sources the first time.

Usage:
  Scripts/write-third-party-notices.py [<part>]...            rewrite those, or all
  Scripts/write-third-party-notices.py --check [<part>]...          fail if any is out of date
"""

import base64
import hashlib
import io
import json
import os
import re
import subprocess
import sys
import tarfile
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FILES = {
    "runner": ROOT / "Runner/internal/licenses/ThirdPartyNotices.txt",
    "apple": ROOT / "Apple/Trestle/About/ThirdPartyNotices.txt",
    "adapter": ROOT / "Lines/claude/ThirdPartyNotices.txt",
    "linux": ROOT / "Linux/packaging/ThirdPartyNotices.txt",
}
LICENSE_NAME = re.compile(r"^(licen[sc]e|copying|notice)", re.IGNORECASE)
RUNNER_TARGETS = [("darwin", "arm64", "1"), ("darwin", "amd64", "1"), ("linux", "amd64", "0"), ("linux", "arm64", "0")]


def fail(message):
    sys.exit("error: " + message)


def license_text(name, files):
    """The license and notice files among files, (name, text) pairs, as one text."""
    texts = [text.strip() for file, text in sorted(files) if LICENSE_NAME.match(file)]
    if not texts:
        fail(name + " has no license file")
    return "\n\n".join(texts)


def folder_license(name, folder):
    return license_text(name, [
        (file.name, file.read_text(encoding="utf-8", errors="replace")) for file in Path(folder).iterdir() if file.is_file()
    ])


def notices(intro, entries):
    """entries are (name, url, license). Those with the same license share one copy of it."""
    by_text = {}
    for name, url, text in sorted(entries, key=lambda entry: entry[0].lower()):
        text = "\n".join(line.rstrip() for line in text.splitlines())
        by_text.setdefault(text, []).append(name + "\n" + url)
    sections = ["\n".join(names) + "\n\n" + text for text, names in by_text.items()]
    return "\n\n--\n\n".join([intro] + sections) + "\n"


def runner():
    modules = {}
    for system, arch, cgo in RUNNER_TARGETS:
        listed = subprocess.run(
            ["go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/trestle"],
            cwd=ROOT / "Runner", env={**os.environ, "GOOS": system, "GOARCH": arch, "CGO_ENABLED": cgo},
            check=True, capture_output=True, text=True,
        ).stdout
        for line in filter(None, listed.splitlines()):
            path, version, folder = line.split("\t")
            modules[path] = (path + " " + version, "https://pkg.go.dev/" + path, folder_license(path, folder))
    # Go's own packages carry the same license as its golang.org/x modules, and an installed Go
    # doesn't always have the file.
    go = ("Go’s standard library and runtime", "https://go.dev", modules["golang.org/x/sys"][2])
    return notices("The trestle command includes the following third-party software.", [go, *modules.values()])


def apple():
    pins = json.loads((ROOT / "Apple/Trestle.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved").read_text())["pins"]
    sparkle = next(pin for pin in pins if pin["identity"] == "sparkle")
    derived = ROOT / "build/build-and-test/DerivedData/SourcePackages"
    state = derived / "workspace-state.json"
    if not state.is_file() or sparkle["state"]["revision"] not in state.read_text():
        fail("the last build didn't use Sparkle " + sparkle["state"]["version"] + "; run Scripts/build-and-test.sh first")
    entries = [("Sparkle " + sparkle["state"]["version"], sparkle["location"], folder_license("Sparkle", derived / "checkouts/Sparkle"))]
    return notices("The Trestle app includes the following third-party software.", entries + transcript_packages())


def transcript_packages():
    listed = subprocess.run(
        ["npm", "ls", "--omit=dev", "--all", "--parseable"], cwd=ROOT / "Transcript", check=True, capture_output=True, text=True,
    ).stdout.splitlines()[1:]
    entries = []
    for folder in map(Path, listed):
        package = json.loads((folder / "package.json").read_text())
        entries.append((
            package["name"] + " " + package["version"],
            "https://www.npmjs.com/package/" + package["name"],
            folder_license(package["name"], folder),
        ))
    return entries


def linux():
    declarations = (ROOT / "Linux/cmake/Dependencies.cmake").read_text()
    libraries = re.findall(r"URL ((https://github\.com/[^/]+/([^/]+))/archive/\S+)\s+URL_HASH SHA256=(\w+)", declarations)
    if not libraries or len(libraries) != declarations.count("FetchContent_Declare("):
        fail("can't read every library in Linux/cmake/Dependencies.cmake")
    entries = transcript_packages()
    for url, home, name, checksum in libraries:
        source = ROOT / "build/linux-libraries" / checksum
        if not source.is_file() or hashlib.sha256(source.read_bytes()).hexdigest() != checksum:
            data = download(url)
            if hashlib.sha256(data).hexdigest() != checksum:
                fail(name + "'s source doesn't match its checksum")
            source.parent.mkdir(parents=True, exist_ok=True)
            source.write_bytes(data)
        version = re.search(r"/v?([\d.]+)\.tar\.gz$", url).group(1)
        with tarfile.open(source) as archive:
            files = {member.name.partition("/")[2]: member for member in archive.getmembers() if member.isfile()}
            read = lambda file: archive.extractfile(files[file]).read().decode("utf-8", "replace")
            entries.append((name + " " + version, home, license_text(name, [
                (file, read(file)) for file in files if "/" not in file and LICENSE_NAME.match(file)
            ])))
            if name == "zxing-cpp":
                # Built into ZXing, and its source only names its license.
                header = re.search(r"/\*(.*?)\*/\s*/\*(.*?)\*/", read("core/src/libzueci/zueci.c"), re.DOTALL)
                terms = (ROOT / "Linux/packaging/appimage/licenses/BSD-3-Clause.txt").read_text(encoding="utf-8")
                entries.append((
                    "libzueci, in zxing-cpp " + version, "https://sourceforge.net/projects/libzueci/",
                    comment_text("".join(header.groups())) + "\n\n" + terms,
                ))
    protocol = (ROOT / "Linux/protocols/ext-idle-notify-v1.xml").read_text()
    entries.append((
        "The ext-idle-notify-v1 Wayland protocol", "https://gitlab.freedesktop.org/wayland/wayland-protocols",
        comment_text(re.search(r"<copyright>(.*?)</copyright>", protocol, re.DOTALL).group(1)),
    ))
    return notices("The Trestle app for Linux includes the following third-party software.", entries)


def comment_text(comment):
    return "\n".join(re.sub(r"^\s*\*? ?", "", line) for line in comment.splitlines()).strip()


def download(url):
    with urllib.request.urlopen(url, timeout=60) as response:
        return response.read()


def npm_license(name, package):
    data = download(package["resolved"])
    algorithm, _, expected = package["integrity"].partition("-")
    if base64.b64encode(hashlib.new(algorithm, data).digest()).decode() != expected:
        fail(name + "'s package doesn't match its lock file")
    files = []
    manifest = {}
    with tarfile.open(fileobj=io.BytesIO(data)) as archive:
        for member in archive.getmembers():
            if not member.isfile() or member.name.count("/") != 1:
                continue
            file = member.name.split("/")[1]
            if LICENSE_NAME.match(file) or file == "package.json":
                text = archive.extractfile(member).read().decode("utf-8", "replace")
                if file == "package.json":
                    manifest = json.loads(text)
                else:
                    files.append((file, text))
    if files:
        return license_text(name, files)
    author = manifest.get("author", "")
    author = author.get("name", "") if isinstance(author, dict) else author
    return "\n".join(filter(None, ["Licensed under " + str(manifest.get("license")) + ", as its package says.", author and "By " + author]))


def adapter_version():
    pinned = dict(line.split("=", 1) for line in (ROOT / "Lines/claude/adapter.env").read_text().splitlines() if re.match(r"\w+=", line))
    return pinned["VERSION"]


def adapter():
    version = adapter_version()
    source = "https://raw.githubusercontent.com/agentclientprotocol/claude-agent-acp/v" + version + "/"

    scratch = ROOT / "build/claude-adapter/notices"
    subprocess.run([ROOT / "Scripts/fetch-claude-adapter.sh", "darwin-arm64", scratch], check=True)
    found = re.search(rb"Bun v(\d+\.\d+\.\d+)", (scratch / "claude-agent-acp").read_bytes())
    if not found:
        fail("can't tell which Bun the adapter was built with")
    bun = found.group(1).decode()

    entries = [
        ("claude-agent-acp " + version, "https://github.com/agentclientprotocol/claude-agent-acp", download(source + "LICENSE").decode()),
        ("Bun " + bun, "https://bun.sh", download("https://raw.githubusercontent.com/oven-sh/bun/bun-v" + bun + "/LICENSE.md").decode()),
    ]
    # The binary doesn't say which of these it holds, so this lists all it could.
    packages = [
        (path.rpartition("node_modules/")[2], package)
        for path, package in json.loads(download(source + "package-lock.json"))["packages"].items()
        if path and not package.get("dev") and not package.get("optional")
    ]
    with ThreadPoolExecutor(max_workers=12) as pool:
        texts = pool.map(lambda named: npm_license(*named), packages)
        for (name, package), text in zip(packages, texts):
            entries.append((name + " " + package["version"], "https://www.npmjs.com/package/" + name, text))
    return notices(
        "claude-agent-acp, the Claude line’s adapter, is a separate program that Trestle ships unmodified.\n"
        "It was built with, and may include, the following software.", entries)


PARTS = {"runner": runner, "apple": apple, "adapter": adapter, "linux": linux}


def main():
    arguments = sys.argv[1:]
    check = arguments[:1] == ["--check"]
    names = (arguments[1:] if check else arguments) or list(PARTS)
    if any(name not in PARTS for name in names):
        sys.exit(__doc__[__doc__.index("Usage:"):].rstrip())
    for name in names:
        path = FILES[name]
        if check and name == "adapter":
            current = "\nclaude-agent-acp " + adapter_version() + "\n" in path.read_text(encoding="utf-8")
        else:
            written = PARTS[name]()
            current = check and path.is_file() and path.read_text(encoding="utf-8") == written
        if not check:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(written, encoding="utf-8")
            print("Wrote", path.relative_to(ROOT))
        elif not current:
            fail(str(path.relative_to(ROOT)) + " is out of date; run Scripts/write-third-party-notices.py " + name)


if __name__ == "__main__":
    main()
