# Packages

## Homebrew (macOS and Linux)

The canonical Formula lives in
[formeo/homebrew-tap](https://github.com/formeo/homebrew-tap), not in this
repository. It installs the v1.0.0 release binaries on macOS (Intel and Apple
Silicon) and Linux (amd64 and arm64):

```sh
brew tap formeo/tap
brew install fbrescue
```

If Homebrew asks to trust the third-party tap, run `brew trust formeo/tap`
and retry. On Linux, Homebrew may install its own toolchain along with a
source Formula; the release archive remains the smallest download for users
who do not otherwise use Homebrew.

For a new release, update the four URL/SHA-256 pairs in `Formula/fbrescue.rb`
in the tap repository. Take the hashes from the release's `SHA256SUMS`, then
run:

```sh
brew audit --strict --formula formeo/tap/fbrescue
brew reinstall formeo/tap/fbrescue
brew test formeo/tap/fbrescue
```

## winget

`winget/manifests/f/formeo/fbrescue/<version>/` is the manifest for
[winget-pkgs](https://github.com/microsoft/winget-pkgs), in the same
directory layout. It installs the Windows release archive as a portable
command, `fbrescue`. The manifests validate against the official 1.6.0
schemas.

To submit a version, on Windows with
[wingetcreate](https://github.com/microsoft/winget-create):

```
wingetcreate submit --token <GitHub token> packaging\winget\manifests\f\formeo\fbrescue\0.4.0
```

or copy the directory to a fork of `microsoft/winget-pkgs` and open a pull
request. Once accepted: `winget install formeo.fbrescue`.

For a new version, `wingetcreate update` writes the new manifest from the
release:

```
wingetcreate update formeo.fbrescue --version 0.5.0 ^
  --urls https://github.com/formeo/fbrescue/releases/download/v0.5.0/fbrescue_v0.5.0_windows_amd64.zip ^
  --submit --token <GitHub token>
```

The SHA-256 in the installer manifest must match `SHA256SUMS` of the
release.
