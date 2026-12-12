# WinGet Packaging (`ETLMadness.FlowCLILite`)

Running [`../scripts/Build-Windows.ps1`](../scripts/Build-Windows.ps1) (on Windows) or [`../scripts/build-windows.sh`](../scripts/build-windows.sh) (on Linux/macOS/FreeBSD) automatically builds Windows artifacts and generates a complete multi-file **WinGet 1.6.0** manifest directory under:

```text
packaging/dist/winget/e/ETLMadness/FlowCLILite/<version>/
├── ETLMadness.FlowCLILite.yaml
├── ETLMadness.FlowCLILite.installer.yaml
└── ETLMadness.FlowCLILite.locale.en-US.yaml
```

*(Notice the path `manifests/e/ETLMadness/FlowCLILite/<version>/` matches the exact directory hierarchy required by [`microsoft/winget-pkgs`](https://github.com/microsoft/winget-pkgs).)*

---

## Supported Installers in the Manifest

1. **Portable `.zip` (`InstallerType: zip` + `NestedInstallerType: portable`)**
   - Built with `-Format all` or `-Format zip` on Windows; it does not require WiX. WinGet supports user and machine scopes.
   - Extracts into `%LOCALAPPDATA%\Microsoft\WinGet\Packages\ETLMadness.FlowCLILite_...` (or `%ProgramFiles%\WinGet\Packages\...` with `--scope machine`) and exposes `flow-cli`, `crypto_tool`, and `db_importer` via WinGet `Links`.

2. **Windows Installer `.msi` (`InstallerType: wix`)**
   - Both MSIs are built with `-Format all` or `-Format msi` when WiX Toolset (`dotnet tool install --global wix` or WiX v3 `candle`/`light` on Windows) is installed. Use `-RequireMsi` with `-Format all` to fail if WiX is unavailable.
   - The machine MSI installs to `C:\Program Files\ETL Madness\Flow CLI Lite\` and appends `bin` to the machine `PATH`; it requires administrator privileges.
   - The `-user.msi` installs to `%LOCALAPPDATA%\Programs\ETL Madness\Flow CLI Lite\` and appends `bin` to the current user's `PATH`, without administrator privileges.
   - Each scope has a separate product and upgrade identity. Upgrades stay within the same scope; switching scope requires a separate install and uninstall. Both can coexist, and the first matching command on the effective `PATH` wins.
   - Existing installations of `ETL Madness Flow` remain installed and must be removed separately if no longer needed.

---

## Validating & Testing Locally on Windows

The following example uses `1.1.1` as a build version; use your release version instead. To use local manifests with WinGet, an administrator may need to run `winget settings --enable LocalManifestFiles` first.

```powershell
# 1. Require both MSI scopes, plus the ZIP and WinGet manifests.
.\packaging\scripts\Build-Windows.ps1 -Format all -Arch amd64 -Version 1.1.1 -RequireMsi
$manifest = ".\packaging\dist\winget\e\ETLMadness\FlowCLILite\1.1.1"

# 2. Validate the manifest and inspect the MSI selected for each scope.
winget validate --manifest $manifest
winget show --manifest $manifest --installer-type wix --scope user
winget show --manifest $manifest --installer-type wix --scope machine
```

The generated manifest contains download URLs and SHA-256 hashes, not paths to the local files. By default, URLs point to the GitHub release for the version. Upload the exact generated artifacts there, or build with `-ReleaseBaseUrl` pointing to another location where those artifacts will be hosted. Manifest validation and `winget show` do not install the package or establish that the URLs are reachable.

After hosting the artifacts, install using the local manifest:

```powershell
winget install --manifest $manifest --installer-type wix --scope user
# Or use --scope machine for the machine MSI.
```

The MSI itself can also be installed directly without publishing artifacts or enabling local manifests; see [Windows installation](../README.md#windows).

---

## Prerequisites to Build `.msi`

If WiX is not yet installed on Windows, install the WiX CLI via the .NET SDK:

```powershell
dotnet tool install --global wix
```

Or via Chocolatey:

```powershell
choco install wixtoolset -y
```

The `wixl` backend is not supported: it cannot compile the MSI environment and registry entries needed by these installers. On non-Windows hosts, MSI builds require a compatible environment for the WiX `wix` CLI; ZIP builds do not require WiX.

### Optional code signing

On Windows, pass `-SignCertThumbprint <thumbprint>` to `Build-Windows.ps1` to sign the three executables and, when built, both MSIs. The certificate and its private key must be accessible, and `signtool.exe` must be on `PATH`. Override the timestamp service with `-TimestampServer <url>` if needed. The manifest hashes are calculated after signing; publish the exact signed artifacts.
