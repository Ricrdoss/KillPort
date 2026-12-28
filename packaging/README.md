# Releasing KillPort

The GitHub workflow publishes release archives, native installers (Windows
Inno Setup `.exe`, macOS universal `.pkg`, Linux `.deb`/`.rpm`/`.apk`) and
`checksums.txt`. Homebrew and Scoop use separate, manually maintained
repositories. The templates here do not register a tap or bucket.

## First publication

The module path in [go.mod](../go.mod) targets `Ricrdoss/KillPort` on
GitHub. If the owner or repository changes, update the module path,
internal imports and installation instructions together. Run
`go mod tidy` and `go test ./...` before publishing.

1. Review the files and commit author information for private data.
   Keep local settings, logs, binaries and build artifacts out of Git.
2. Publish the reviewed source on `main` and set the repository as
   `origin`. The first push runs [CI](../.github/workflows/ci.yml).
   Check Linux, macOS and Windows results before tagging.
3. Enable private vulnerability reporting and restrict creation, updates
   and deletion of `v*` tags to release maintainers. Check that the release
   workflow can write repository contents.

## Before tagging

1. Use a clean checkout of the intended commit on `main` with the actual GitHub
   repository as `origin`. Review the changelog and confirm CI has passed.
2. With Go 1.27.5 and GoReleaser 2.20.7, run `goreleaser check`, then
   `goreleaser release --snapshot --clean`. This replaces `dist/`. Inspect the
   five archives and run the native executable with `version`. Snapshots work
   without a remote. The build date is the commit time in UTC.
3. When ready to publish, create and push a new tag for that commit using
   `vMAJOR.MINOR.PATCH` with no leading zeros. The release workflow
   reruns CI and verifies the commit belongs to `main` before publishing with
   the GitHub Actions token. Ordinary pushes and local snapshots do not publish.

## Prepare packages from the published release

Download the archives and `checksums.txt` from the same GitHub Release into
an empty directory. From that directory verify the downloads with
`sha256sum -c checksums.txt` on Linux or `shasum -a 256 -c checksums.txt` on
macOS. On Windows, compare `Get-FileHash .\killport_*_windows_amd64.zip -Algorithm SHA256`
with the matching line in `checksums.txt`.

Copy the relevant template to the destination below. Replace every
`{{REPOSITORY}}` with the actual GitHub `owner/repository` and `{{VERSION}}`
with the release number **without** its leading `v`. Replace each checksum
token with the 64 hexadecimal digits for the corresponding archive.
In this table, `VERSION` refers to that same number.

| Token | Archive |
| --- | --- |
| `{{DARWIN_ARM64_SHA256}}` | `killport_VERSION_darwin_arm64.tar.gz` |
| `{{DARWIN_AMD64_SHA256}}` | `killport_VERSION_darwin_amd64.tar.gz` |
| `{{LINUX_ARM64_SHA256}}` | `killport_VERSION_linux_arm64.tar.gz` |
| `{{LINUX_AMD64_SHA256}}` | `killport_VERSION_linux_amd64.tar.gz` |
| `{{WINDOWS_AMD64_SHA256}}` | `killport_VERSION_windows_amd64.zip` |

### Homebrew

Copy [the formula](homebrew/killport.rb.tmpl) to `Formula/killport.rb` in your
local tap. Set `TAP` to the tap's short name (`owner/tap`). For a new local
tap, run `brew tap-new "$TAP"` first. Use `brew --repository "$TAP"` to
locate its directory. After substitution, test on macOS and Linux before
submitting the formula to the tap.

```sh
brew install "$TAP/killport"
brew test "$TAP/killport"
```

### Scoop

Copy [the manifest](scoop/killport.json.tmpl) to `bucket/killport.json` in your
local bucket. After substitution, run these commands from the bucket root
on Windows AMD64 and confirm the printed version before submitting it.

```powershell
scoop install .\bucket\killport.json
killport version
```

## Windows installer (Inno Setup)

The release workflow compiles [windows/killport.iss](windows/killport.iss) on
`windows-latest` with Inno Setup 6 and attaches
`killport_VERSION_windows_amd64_setup.exe` alongside its SHA-256 entry in
`checksums.txt`. To build it locally on Windows with Inno Setup 6 installed:

```powershell
go build -trimpath -o bin\killport.exe .\cmd\killport
& "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" /DMyAppVersion=0.0.0 packaging\windows\killport.iss
```

## macOS installer (`.pkg`)

The release workflow runs [macos/build-pkg.sh](macos/build-pkg.sh) on
`macos-latest` to combine `darwin/arm64` and `darwin/amd64` builds into a
universal installer package (`killport_VERSION_darwin_universal.pkg`) using
`lipo`, `pkgbuild` and `productbuild`. To build it locally on macOS:

```sh
GOOS=darwin GOARCH=arm64 go build -trimpath -o bin/killport_darwin_arm64 ./cmd/killport
GOOS=darwin GOARCH=amd64 go build -trimpath -o bin/killport_darwin_amd64 ./cmd/killport
sh packaging/macos/build-pkg.sh \
  --version 0.0.0 \
  --arm64-bin bin/killport_darwin_arm64 \
  --amd64-bin bin/killport_darwin_amd64 \
  --output dist/killport_0.0.0_darwin_universal.pkg
```

## Linux packages (`.deb`, `.rpm`, `.apk`)

GoReleaser builds Linux `deb`, `rpm` and `apk` packages for `amd64` and
`arm64` automatically via the `nfpms` section of
[.goreleaser.yaml](../.goreleaser.yaml). Each package installs
`/usr/bin/killport`, `/usr/share/doc/killport/LICENSE` and
`/usr/share/doc/killport/README.md`.
