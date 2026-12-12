# Flow CLI Packaging (`/opt/flow-cli`)

This directory packages `flow-cli` for Linux, macOS, FreeBSD, OpenBSD, and Windows. Packages install three executables:

- `flow`
- `crypto_tool`
- `db_importer`

Unix packages install under `/opt/flow-cli`; package metadata uses `flow-cli` and does not conflict with the unrelated `flow` package name.

## Layout

```text
/opt/flow-cli/
├── bin/
├── share/info/
├── share/man/
├── share/xsd/
└── share/licenses/
```

Unix package builds add `/opt/flow-cli/bin` to `PATH`, `/opt/flow-cli/share/info` to `INFOPATH`, and `/opt/flow-cli/share/man` to `MANPATH` through an OS-appropriate profile/path drop-in.

## Build

From the repository root:

```sh
sh ./packaging/scripts/build-all.sh host
sh ./packaging/scripts/build-all.sh deb amd64
sh ./packaging/scripts/build-all.sh deb arm64
sh ./packaging/scripts/build-all.sh rpm amd64
sh ./packaging/scripts/build-all.sh arch amd64
sh ./packaging/scripts/build-all.sh macos universal
sh ./packaging/scripts/build-all.sh freebsd amd64
sh ./packaging/scripts/build-all.sh openbsd amd64
sh ./packaging/scripts/build-all.sh windows amd64
```

PowerShell on Windows:

```powershell
.\packaging\scripts\Build-Windows.ps1 -Format all -Arch both
```

For Windows PowerShell builds, the version comes from `-Version`, then
`$env:VERSION`, then the latest reachable Git tag. Artifact filenames preserve
a leading `v`, if supplied. MSI product versions are numeric and omit the leading
`v` and any prerelease or build suffixes.

Set optional Go linker flags without literal outer quotes, for example:

```powershell
$env:FLOW_EXTRA_LDFLAGS = '-X github.com/etl-madness/flow.DefaultSchema=etl'
```

The PowerShell builders also accept a single `-X` assignment accidentally
wrapped in literal quotes. Quotes needed within individual linker arguments
are passed through unchanged.

## Linux

Debian/Ubuntu:

```sh
sudo apt install ./packaging/dist/flow-cli_<version>-1_amd64.deb
/opt/flow-cli/bin/flow-cli -help
sudo apt purge flow-cli
```

RHEL/Fedora/openSUSE:

```sh
sudo dnf install ./packaging/dist/flow-cli-<version>-1.x86_64.rpm
/opt/flow-cli/bin/flow-cli -help
sudo dnf remove flow-cli
```

Arch:

```sh
sudo pacman -U ./packaging/dist/flow-cli-<version>-1-x86_64.pkg.tar.zst
/opt/flow-cli/bin/flow-cli -help
sudo pacman -Rns flow-cli
```

Activate the environment in the current shell:

```sh
. /etc/profile.d/flow-cli.sh
```

## macOS

```sh
sudo installer -pkg ./packaging/dist/flow-cli-<version>-darwin-universal.pkg -target /
/opt/flow-cli/bin/flow-cli -help
```

macOS package metadata uses identifier `com.etlmadness.flow-cli`. Path drop-ins are installed under `/private/etc/paths.d/flow-cli` and `/private/etc/manpaths.d/flow-cli`.

## FreeBSD

```sh
sudo pkg add ./packaging/dist/flow-cli-<version>-freebsd-amd64.pkg
. /usr/local/etc/profile.d/flow-cli.sh
/opt/flow-cli/bin/flow-cli -help
sudo pkg delete flow-cli
```

## OpenBSD

```sh
doas pkg_add -D unsigned ./packaging/dist/openbsd-amd64/flow-cli-<version>.tgz
. /etc/profile.d/flow-cli.sh
/opt/flow-cli/bin/flow-cli -help
doas pkg_delete flow-cli
```

## Windows

The Windows build produces `flow-cli-<version>-windows-<arch>.zip` and optionally an MSI/WinGet package. The WinGet package identifier is `ETLMadness.FlowCLILite`.
The MSI installs as `ETL Madness Flow CLI Lite` under `C:\Program Files\ETL Madness\Flow CLI Lite`, separately from an existing `ETL Madness Flow` installation.
Its `bin` directory is appended to the system `PATH`; if both products provide the same command names, the first matching directory on `PATH` takes precedence. Use the full executable path to choose explicitly.

```powershell
msiexec /i .\packaging\dist\flow-cli-<version>-windows-amd64.msi /qn /norestart
```
