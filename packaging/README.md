# Flow CLI Packaging

This directory packages `flow-cli` for Linux, macOS, FreeBSD, OpenBSD, and Windows. Packages install three executables:

- `flow-cli`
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

`-Arch` accepts `amd64`, `arm64`, or `both`. `-Format all` builds a ZIP and, if WiX is available, both MSIs; without WiX it warns and produces the ZIP only. Use `-RequireMsi` to fail instead of skipping MSIs, or `-Format msi` to build only MSIs. `-Format zip` builds only the portable archive. The scripts also generate WinGet manifests for the artifacts built.

For Windows PowerShell builds, the version comes from `-Version`, then
`$env:VERSION`, then the latest reachable Git tag. Artifact filenames preserve
a leading `v`, if supplied. MSI product versions are numeric and omit the leading
`v` and any prerelease or build suffixes.
For example, `-Version 1.1.1` creates filenames containing `1.1.1`, while `-Version v1.1.1` preserves the `v` in filenames. Use the actual filename when installing.

Set optional Go linker flags without literal outer quotes, for example:

```powershell
$env:FLOW_EXTRA_LDFLAGS = '-X github.com/etl-madness/flowcore.DefaultSchema=etl'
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

The Windows build produces a portable ZIP and, when WiX is available, two MSI installers per architecture:

| Installer | Default directory | Scope |
| --- | --- | --- |
| `flow-cli-<version>-windows-<arch>.msi` | `C:\Program Files\ETL Madness\Flow CLI Lite` | All users; requires administrator privileges |
| `flow-cli-<version>-windows-<arch>-user.msi` | `%LOCALAPPDATA%\Programs\ETL Madness\Flow CLI Lite` | Current user; no administrator privileges required |

For example, replace `<version>` with the actual version and use the matching architecture:

```powershell
# Run from an elevated shell for the machine installer.
msiexec /i ".\packaging\dist\flow-cli-<version>-windows-amd64.msi" /qn /norestart

# Or install for the current user without elevation.
msiexec /i ".\packaging\dist\flow-cli-<version>-windows-amd64-user.msi" /qn /norestart

# Uninstall the chosen scope using its MSI, or Windows Installed Apps.
msiexec /x ".\packaging\dist\flow-cli-<version>-windows-amd64-user.msi" /qn /norestart
```

Each installer appends its `bin` directory to the corresponding machine or user `PATH` and removes its own entry on uninstall. Open a new shell to pick up environment changes. When multiple installations provide the same command, the first matching directory on the effective `PATH` wins; use an absolute executable path to select another.

Upgrades stay in the same scope. To switch scopes, install the other MSI and uninstall the old one explicitly; no automatic cross-scope migration occurs. Both scopes can coexist, with separate Installed Apps entries. Existing `ETL Madness Flow` installations are independent and are not removed.

For an upgrade, install the newer MSI for the **same scope**. To uninstall, use Windows Installed Apps or `msiexec /x` with the MSI for the installed version and scope; machine uninstall requires elevation. If both scopes are installed, select the intended entry explicitly.

The WinGet identifier is `ETLMadness.FlowCLILite`. Once the package is published to your WinGet source, select an MSI rather than the portable ZIP with `winget install --id ETLMadness.FlowCLILite --exact --installer-type wix --scope user` (or `--scope machine`). See [WinGet packaging](winget/README.md) for local manifest usage. The portable ZIP retains its existing WinGet-managed location.

On Windows, inspect the generated MSI scopes and identities without installing them:

```powershell
.\packaging\scripts\WindowsMsi.Tests.ps1 `
  -MachineMsi ".\packaging\dist\flow-cli-<version>-windows-amd64.msi" `
  -UserMsi ".\packaging\dist\flow-cli-<version>-windows-amd64-user.msi"
```

Add `-BaselineMachineMsi <path>` to compare component and upgrade identities against an older machine MSI.
