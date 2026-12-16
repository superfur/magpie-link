# Releasing

**English** · [简体中文](zh-CN/release.md)

1. Use this project folder as the repository root. Before the first commit run `git status --short` and make sure only project files are included. Personal configuration is created by `init` in the user's own folder. `dist/` is local build output; the workflow builds it again.
2. Set the new version in three places and keep them identical: `version` in `lang.go`, a new section in `CHANGELOG.md`, and the tag you are about to create. Every change that users can notice gets a line in that section, in both languages; collect them under `## Unreleased` until the version is set. The workflow refuses to package a tag that does not match `lang.go`, or a version without a changelog section.
3. After pushing, open Actions → Test and package. Once the tests pass on all three systems, the `package` job uploads `release-files`, which you can download from the run page. You can also start the workflow by hand with Run workflow.
4. Make sure the commit to release is visible on the remote, then tag it:

   ```sh
   git tag v1.0.0
   git push origin v1.0.0
   ```

5. The `release` job verifies the twelve packages (a `cli` and a `gui` edition for each system and CPU) and the four `tar.gz` files the one-line installer uses on macOS and Linux, creates a GitHub Release with the same name, uses the version's changelog section as its notes and attaches the ZIPs and `SHA256SUMS`. Users pick their system and CPU on the Releases page. The permission comes from the workflow's `contents: write`; if your organisation disables write access, a repository administrator has to change that.
6. Update the Homebrew formula on `main`: set `url` in `Formula/magpie-link.rb` to the new tag and `sha256` to the checksum of that source archive (`curl -sL <url> | shasum -a 256`), then commit and push. The repository doubles as the tap, so `brew upgrade` picks it up.
7. After downloading, compare the matching line of `SHA256SUMS` with a locally computed value: `shasum -a 256` on macOS, `sha256sum` on Linux, `Get-FileHash -Algorithm SHA256` in Windows PowerShell.

The `package` job runs on macOS because the macOS binaries are built with cgo for the tray icon; the Linux and Windows binaries are cross-compiled there as pure Go. Each package contains the program, the install scripts (the `gui` edition has `install-gui` as well, which also installs CC GUI; its pinned version and checksums live in `package/platform.ps1` and `package/platform.sh`), the documentation in both languages, the example configuration and the third-party notices, taken from an explicit list in `scripts/package.py`. The project itself is released under the MIT License (`LICENSE`).

## Refreshing the pictures

`python3 scripts/diagram.py` writes `docs/images/workflow.svg` and `workflow.zh-CN.svg`. The PNG copies used by the README are those SVGs rendered at 1280×800 in a browser. The panel screenshots are taken from the real page with sample data, so they never contain a personal account or server address.
