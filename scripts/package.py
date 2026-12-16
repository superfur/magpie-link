"""Build release archives from an explicit list of public files."""
import hashlib
import os
import platform
import re
from pathlib import Path
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / "dist"
DOCUMENTS = (
    "README.md", "README.zh-CN.md", "LICENSE", "CHANGELOG.md", "THIRD-PARTY-NOTICES.txt", "config.example.json",
    "docs/client.md", "docs/server.md", "docs/release.md",
    "docs/zh-CN/client.md", "docs/zh-CN/server.md", "docs/zh-CN/release.md",
    "docs/images/workflow.png", "docs/images/workflow.zh-CN.png",
    "docs/images/panel.png", "docs/images/panel.zh-CN.png",
)


def release_notes():
    """The CHANGELOG.md section of the version in lang.go; every release must have one."""
    version = re.search(r'^const version = "([^"]+)"$', (ROOT / "lang.go").read_text(encoding="utf-8"), re.M).group(1)
    sections = re.split(r"^## ", (ROOT / "CHANGELOG.md").read_text(encoding="utf-8"), flags=re.M)[1:]
    for section in sections:
        title, _, body = section.partition("\n")
        if title.split()[0] == version and body.strip():
            return body.strip() + "\n"
    raise RuntimeError(f"CHANGELOG.md has no section for {version}")


def add_program(package, file, name):
    """Add a program or script that stays executable and keeps its line endings, whatever system packages it."""
    info = zipfile.ZipInfo.from_file(file, name)
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system, info.external_attr = 3, 0o100755 << 16
    data = Path(file).read_bytes()
    if name.endswith((".sh", ".command")):
        data = data.replace(b"\r\n", b"\n")
    package.writestr(info, data)


def executable(info):
    info.mode, info.uid, info.gid, info.uname, info.gname = 0o755, 0, 0, "", ""
    return info


def publish(archive, checksums):
    checksums.append(f"{hashlib.sha256(archive.read_bytes()).hexdigest()}  {archive.name}")
    archive.replace(DIST / archive.name)


def main():
    DIST.mkdir(exist_ok=True)
    (DIST / "RELEASE_NOTES.md").write_text(release_notes(), encoding="utf-8", newline="\n")
    checksums = []
    for system in ("darwin", "linux", "windows"):
        for arch in ("amd64", "arm64"):
            windows = system == "windows"
            name = "magpie-link.exe" if windows else "magpie-link"
            # The macOS tray icon needs cgo, which is only available when packaging on a Mac.
            cgo = "1" if system == "darwin" and platform.system() == "Darwin" else "0"
            env = dict(os.environ, CGO_ENABLED=cgo, GOOS=system, GOARCH=arch, MACOSX_DEPLOYMENT_TARGET="13.0")
            with tempfile.TemporaryDirectory(dir=DIST) as tmp:
                binary = Path(tmp) / name
                subprocess.run(
                    ["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
                     "-ldflags=-s -w", "-o", str(binary), "."],
                    check=True, cwd=ROOT, env=env,
                )
                # Thin wrappers around "magpie-link install"; the .command files can be double-clicked on macOS.
                suffixes = {"windows": ("cmd",), "darwin": ("sh", "command"), "linux": ("sh",)}[system]
                # Two editions of the same program: cli sets up the tunnel and the ml commands,
                # gui has one more installer that also installs CC GUI and connects it.
                for edition, installers in (("cli", ("install",)), ("gui", ("install", "install-gui"))):
                    archive = Path(tmp) / f"magpie-link-{edition}-{system}-{arch}.zip"
                    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as package:
                        add_program(package, binary, name)
                        for file in DOCUMENTS:
                            package.write(ROOT / file, file)
                        for installer in installers:
                            for suffix in suffixes:
                                add_program(package, ROOT / "package" / f"{installer}.{suffix}", f"{installer}.{suffix}")
                    with zipfile.ZipFile(archive) as package:
                        if package.testzip() is not None:
                            raise RuntimeError(f"Invalid archive: {archive.name}")
                    publish(archive, checksums)
                if not windows:  # for package/get.sh: servers often have tar but no unzip
                    archive = Path(tmp) / f"magpie-link-cli-{system}-{arch}.tar.gz"
                    with tarfile.open(archive, "w:gz") as package:
                        package.add(binary, name, filter=executable)
                        package.add(ROOT / "LICENSE", "LICENSE")
                        package.add(ROOT / "THIRD-PARTY-NOTICES.txt", "THIRD-PARTY-NOTICES.txt")
                    publish(archive, checksums)
    (DIST / "SHA256SUMS").write_text("\n".join(checksums) + "\n", encoding="ascii", newline="\n")


if __name__ == "__main__":
    main()
