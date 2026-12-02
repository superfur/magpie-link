"""Build release archives from an explicit list of public files."""
import hashlib
import os
import platform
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


def main():
    DIST.mkdir(exist_ok=True)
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
                archive = Path(tmp) / f"magpie-link-{system}-{arch}.zip"
                with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as package:
                    package.write(binary, name)
                    for file in DOCUMENTS:
                        package.write(ROOT / file, file)
                    for file in (("install.cmd", "install.ps1", "MagpieLinkLauncher.psd1", "MagpieLinkLauncher.psm1")
                                 if windows else ("install.sh",)):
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
