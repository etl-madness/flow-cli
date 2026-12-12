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
   - Always built with zero external dependencies (supports both user and machine WinGet scopes automatically).
   - Extracts into `%LOCALAPPDATA%\Microsoft\WinGet\Packages\ETLMadness.FlowCLILite_...` (or `%ProgramFiles%\WinGet\Packages\...` with `--scope machine`) and exposes `flow-cli`, `crypto_tool`, and `db_importer` via WinGet `Links`.

2. **Windows Installer `.msi` (`Scope: machine`, `InstallerType: wix`)**
   - Built automatically whenever WiX Toolset (`dotnet tool install --global wix`, Chocolatey `wixtoolset`, or Linux `msitools` `wixl`) is installed.
   - Installs as `ETL Madness Flow CLI Lite` into `C:\Program Files\ETL Madness\Flow CLI Lite\` (`bin\`, `docs\`, `share\xsd\`, `share\man\`) with a separate product and upgrade identity. It appends its `bin` directory to the machine `PATH`; earlier entries take precedence for commands with the same name.
   - Existing installations of `ETL Madness Flow` remain installed and must be removed separately if no longer needed.

---

## Validating & Testing Locally on Windows

```powershell
# 1. Build Windows .zip, .msi (if WiX installed), and WinGet manifests
.\packaging\scripts\Build-Windows.ps1 -Format all -Arch amd64

# 2. Validate WinGet manifest schema & rules
winget validate --manifest .\packaging\dist\winget\e\ETLMadness\FlowCLILite\1.2.2\

# 3. Enable local manifest installs (one-time admin setting) & test install
winget settings --enable LocalManifestFiles
winget install --manifest .\packaging\dist\winget\e\ETLMadness\FlowCLILite\1.2.2\
```

---

## Prerequisites to Build `.msi`

If WiX is not yet installed on Windows, install WiX v5/v6 via the .NET SDK in one command:

```powershell
dotnet tool install --global wix
```

Or via Chocolatey:

```powershell
choco install wixtoolset -y
```

On Linux build runners, install `msitools` (`apt install msitools` or `dnf install msitools`) to cross-build the `.msi` via `wixl`.
