"""Build release archives from an explicit list of public files."""
import hashlib
import os
import platform
import re
from pathlib import Path
import subprocess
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
                scripts = (("install.cmd", "install.ps1", "MagpieLinkLauncher.psd1", "MagpieLinkLauncher.psm1")
                           if windows else ("install.sh",))
                # Two editions of the same program: cli sets up the tunnel and the ml commands,
                # gui has one more installer that also installs CC GUI and connects it.
                for edition, extra in (("cli", ()), ("gui", ("install-gui.cmd" if windows else "install-gui.sh",))):
                    archive = Path(tmp) / f"magpie-link-{edition}-{system}-{arch}.zip"
                    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as package:
                        package.write(binary, name)
                        for file in DOCUMENTS:
                            package.write(ROOT / file, file)
                        for file in scripts + extra:
                            package.write(ROOT / "package" / file, file)
                    with zipfile.ZipFile(archive) as package:
                        if package.testzip() is not None:
                            raise RuntimeError(f"Invalid archive: {archive.name}")
                    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
                    checksums.append(f"{digest}  {archive.name}")
                    archive.replace(DIST / archive.name)
    (DIST / "SHA256SUMS").write_text("\n".join(checksums) + "\n", encoding="ascii")


if __name__ == "__main__":
    main()
