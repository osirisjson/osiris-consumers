# Installing OSIRIS JSON Consumers

Reads the snapshot of the OSIRIS JSON Producers and generates
infrastructure reports and editable topology diagrams generating also
structured context for your AI applications. Once you have the OSIRIS
JSON snapshot file, you can work offline without reconnecting to the
original platform. Pre-built packages are provided for Linux, macOS and
Windows, so **Go is not required** for a normal installation.

`osirisjson-consumer` is a single binary and needs nothing else at run
time: the [OSIRIS JSON SDK](https://github.com/osirisjson/osiris-sdk)
that validates every document is compiled into it.

**Useful links:** [Latest releases](https://github.com/osirisjson/osiris-consumers/releases), [Getting started](https://osirisjson.org/docs/consumers/getting-started/)

## Table of contents

- [Installing OSIRIS JSON Consumers](#installing-osiris-json-consumers)
  - [Table of contents](#table-of-contents)
  - [1. Choose an installation method](#1-choose-an-installation-method)
  - [2. Install using a package manager](#2-install-using-a-package-manager)
    - [Linux .deb](#linux-deb)
    - [Linux .rpm](#linux-rpm)
    - [Apple macOS Homebrew](#apple-macos-homebrew)
    - [Microsoft Windows WinGet (PowerShell)](#microsoft-windows-winget-powershell)
    - [Microsoft Windows Scoop (PowerShell)](#microsoft-windows-scoop-powershell)
  - [3. Install manually from a release archive](#3-install-manually-from-a-release-archive)
    - [3.1 Select the correct archive](#31-select-the-correct-archive)
    - [3.2 Verify the downloaded archive](#32-verify-the-downloaded-archive)
    - [3.3 Linux extract and install](#33-linux-extract-and-install)
    - [3.4 Apple macOS extract and install](#34-apple-macos-extract-and-install)
    - [3.5 Microsoft Windows extract and add to PATH](#35-microsoft-windows-extract-and-add-to-path)
  - [4. Install using Go](#4-install-using-go)
  - [5. Build from source](#5-build-from-source)
  - [6. Verify the installation and get started](#6-verify-the-installation-and-get-started)
  - [7. Update an existing installation](#7-update-an-existing-installation)
  - [8. Troubleshooting and security prompts](#8-troubleshooting-and-security-prompts)
    - [Command not found](#command-not-found)
    - [Permission denied or wrong architecture](#permission-denied-or-wrong-architecture)
    - [Apple macOS security prompts](#apple-macos-security-prompts)
    - [Microsoft Windows SmartScreen prompts](#microsoft-windows-smartscreen-prompts)
    - [Package not found](#package-not-found)
  - [9. Documentation and support](#9-documentation-and-support)

In the commands below, replace `<version>` with the release number
without the leading `v`, for example `0.1.1`.

## 1. Choose an installation method

| Platform | Recommended method | Alternative |
| --- | --- | --- |
| **Debian-based Linux** (Debian, Ubuntu, Linux Mint, Kali Linux, Parrot OS, Raspberry Pi OS, Zorin OS) | Release `.deb` | Release `.tar.gz` |
| **RPM-based Linux** (RHEL, Fedora, CentOS, Rocky Linux, AlmaLinux, openSUSE, SLES, Oracle Linux, Amazon Linux) | Release `.rpm` | Release `.tar.gz` |
| **Other Linux distributions** | Release `.tar.gz` | Install with Go |
| **macOS** (Apple Silicon / Intel) | Homebrew | Release `.tar.gz` |
| **Windows** (x86-64) | WinGet or Scoop | Release `.zip` |

Linux packages and archives are published for x86-64 (`amd64`) and ARM64
(`arm64`).

## 2. Install using a package manager

### Linux .deb

Download the matching `.deb` file from [GitHub Releases](https://github.com/osirisjson/osiris-consumers/releases)
and run the following from its download directory. On ARM64, use
`linux_arm64` in the file name.

```bash
# Install or upgrade
sudo apt install ./osiris-consumers_<version>_linux_amd64.deb

# Verify
osirisjson-consumer version
```

### Linux .rpm

Download the matching `.rpm` file from [GitHub Releases](https://github.com/osirisjson/osiris-consumers/releases),
then use the command for your distribution. On ARM64, use `linux_arm64`
in the file name.

```bash
# Install or upgrade: RHEL, Fedora and other DNF-based distributions
sudo dnf install ./osiris-consumers_<version>_linux_amd64.rpm

# Install or upgrade: openSUSE and SUSE Linux Enterprise
sudo zypper install ./osiris-consumers_<version>_linux_amd64.rpm

# Alternative: RPM directly
sudo rpm -Uvh ./osiris-consumers_<version>_linux_amd64.rpm

# Verify
osirisjson-consumer version
```

### Apple macOS Homebrew

**Prerequisite:** [Homebrew](https://brew.sh/). After installing it,
follow the instructions it displays to configure your `PATH`.

```bash
# Install OSIRIS JSON Consumers
brew install osirisjson/tap/osirisjson-consumer

# Verify
osirisjson-consumer version
```

### Microsoft Windows WinGet (PowerShell)

**Prerequisite:** WinGet is included with Microsoft **App Installer** on
supported Windows versions. If `winget` is not recognized, install or
update App Installer from the Microsoft Store. See the official
[WinGet documentation](https://learn.microsoft.com/en-us/windows/package-manager/winget/).

```powershell
# Install OSIRIS JSON Consumers
winget install --id osirisjson.osirisjson-consumer --exact

# Verify
osirisjson-consumer version
```

A new release appears in WinGet only after Microsoft has reviewed it.
Until then, use Scoop or the release archive.

### Microsoft Windows Scoop (PowerShell)

**Prerequisite:** [Scoop](https://scoop.sh/), normally installed in a
regular, non-administrator PowerShell session.

```powershell
# Add the bucket shared by the OSIRIS JSON tools
scoop bucket add osirisjson https://github.com/osirisjson/scoop-bucket

# Install OSIRIS JSON Consumers
scoop install osirisjson/osirisjson-consumer

# Verify
osirisjson-consumer version
```

## 3. Install manually from a release archive

### 3.1 Select the correct archive

On the [Releases page](https://github.com/osirisjson/osiris-consumers/releases),
choose the archive that matches your operating system and CPU
architecture:

| Operating system | Architecture | File |
| --- | --- | --- |
| Linux | x86-64 | `osiris-consumers_<version>_linux_amd64.tar.gz` |
| Linux | ARM64 | `osiris-consumers_<version>_linux_arm64.tar.gz` |
| macOS | Intel (x86-64) | `osiris-consumers_<version>_darwin_amd64.tar.gz` |
| macOS | Apple Silicon (ARM64) | `osiris-consumers_<version>_darwin_arm64.tar.gz` |
| Windows | x86-64 | `osiris-consumers_<version>_windows_amd64.zip` |

Check your architecture with `uname -m` on Linux and macOS (`x86_64`
means `amd64`; `aarch64` and `arm64` mean `arm64`). On Windows, open
**Settings -> System -> About -> System type**.

### 3.2 Verify the downloaded archive

Download `osiris-consumers_<version>_checksums.txt` from the same release
into the same directory. Do not install a file whose checksum does not
match. Checksums detect a changed or damaged download; they do not
prove who published it.

**Linux** (prints `OK` for the archive):

```bash
sha256sum --check --ignore-missing osiris-consumers_<version>_checksums.txt
```

**macOS** (compare the result with the matching line in the checksums
file):

```bash
shasum -a 256 osiris-consumers_<version>_darwin_arm64.tar.gz
```

**Windows** (PowerShell; compare the result the same way, ignoring upper
and lower case):

```powershell
(Get-FileHash .\osiris-consumers_<version>_windows_amd64.zip -Algorithm SHA256).Hash
```

### 3.3 Linux extract and install

On ARM64, use `linux_arm64` in the file name.

```bash
tar -xzf osiris-consumers_<version>_linux_amd64.tar.gz osirisjson-consumer
sudo install -m 0755 osirisjson-consumer /usr/local/bin/osirisjson-consumer
osirisjson-consumer version
```

### 3.4 Apple macOS extract and install

On an Intel Mac, use `darwin_amd64` in the file name.

```bash
tar -xzf osiris-consumers_<version>_darwin_arm64.tar.gz osirisjson-consumer
sudo mkdir -p /usr/local/bin
sudo install -m 0755 osirisjson-consumer /usr/local/bin/osirisjson-consumer
osirisjson-consumer version
```

If macOS blocks the command, see
[Apple macOS security prompts](#apple-macos-security-prompts).

### 3.5 Microsoft Windows extract and add to PATH

1. Download and verify the Windows `.zip` archive.
2. Extract it and copy `osirisjson-consumer.exe` to
   `%LOCALAPPDATA%\Programs\osirisjson\`. Create the directory if needed.
3. In **PowerShell**, add that directory to your **user** PATH. This
   needs no administrator rights:

```powershell
$Bin = Join-Path $env:LOCALAPPDATA 'Programs\osirisjson'
$UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$UserEntries = @($UserPath -split ';' | Where-Object { $_ })
if ($UserEntries -notcontains $Bin) {
    [Environment]::SetEnvironmentVariable('Path', (($UserEntries + $Bin) -join ';'), 'User')
}
$env:Path += ";$Bin"  # For this PowerShell session
osirisjson-consumer version
```

Open a new terminal for the permanent PATH change to take effect.

## 4. Install using Go

With [Go 1.25 or later](https://go.dev/dl/):

```bash
go install go.osirisjson.org/consumers/cmd/osirisjson-consumer@latest
```

To pin a specific release, replace `@latest` with its tag, for example
`@v0.1.1`. The binary is placed in `$(go env GOBIN)`, or
`$(go env GOPATH)/bin` when `GOBIN` is unset; make sure that directory
is on your `PATH`.

A binary installed this way reports the installed version from
`osirisjson-consumer version`, but `commit unknown`, because only
release builds record the commit.

## 5. Build from source

This also needs [Go 1.25 or later](https://go.dev/dl/).

```bash
git clone https://github.com/osirisjson/osiris-consumers.git
cd osiris-consumers
```

To install the command on your `PATH` from the clone (no root
required), use `go install`. As above, the binary is placed in
`$(go env GOBIN)`, or `$(go env GOPATH)/bin` when `GOBIN` is unset:

```bash
go install ./cmd/osirisjson-consumer
```

To build a binary without installing it, use `go build`. This writes
`osirisjson-consumer` into the current directory only; run it as
`./osirisjson-consumer`, or copy it onto your `PATH` yourself, for
example system-wide for all users:

```bash
go build -o osirisjson-consumer ./cmd/osirisjson-consumer
sudo install -m 0755 osirisjson-consumer /usr/local/bin/
```

Both commands accept `-ldflags` to stamp the version and commit the same
way release builds do:

```bash
go install -ldflags "-X main.version=0.1.1 -X main.commit=$(git rev-parse --short HEAD)" \
  ./cmd/osirisjson-consumer
```

## 6. Verify the installation and get started

```bash
osirisjson-consumer version
osirisjson-consumer help
```

The first command prints the installed version, the second every option.

Write every artifact into the current directory, validating the document
only once:

```bash
osirisjson-consumer document.json
# document.md, document.pdf, document.drawio,
# and document.xlsx when the recognized vendor needs one
```

Use another existing directory, or replace existing files:

```bash
osirisjson-consumer document.json --out-dir out/ --force
```

Write one artifact only, chosen by the file extension (or by
`--output-format markdown|pdf|drawio`):

```bash
osirisjson-consumer document.json -o report.md
osirisjson-consumer document.json -o report.pdf
osirisjson-consumer document.json -o topology.drawio
```

The document may be `-` to read standard input; `-o -` writes the one
artifact to standard output. Existing output files are
refused unless `--force` is given. Exit codes: `0` success, `1` the
document fails OSIRIS JSON validation, `2` usage, malformed input,
output conflict, or I/O failure.

> [!NOTE]
> The version of the command is not the version of the OSIRIS JSON
> document format, which is defined by the
> [OSIRIS JSON v1.0 specification](https://github.com/osirisjson/osiris/blob/main/specification/v1.0/OSIRIS-JSON-v1.0.md).

## 7. Update an existing installation

Use the method you installed with:

| Installation method | Update |
| --- | --- |
| Homebrew | `brew update && brew upgrade osirisjson-consumer` |
| WinGet | `winget upgrade --id osirisjson.osirisjson-consumer --exact` |
| Scoop | `scoop update` and then `scoop update osirisjson-consumer` |
| `.deb` / `.rpm` | Download the newer package and run the install command again |
| Release archive | Download and verify the newer archive, then replace the binary |
| Go | Run `go install` again with `@latest` or the chosen version |

Afterwards, run `osirisjson-consumer version` again.

## 8. Troubleshooting and security prompts

### Command not found

Check that the binary is in a directory on your `PATH`, and open a new
terminal after changing it. For Go installs, check `go env GOBIN` and
`go env GOPATH`. To see which file runs, use
`command -v osirisjson-consumer` on Linux and macOS, or
`Get-Command osirisjson-consumer` in PowerShell.

### Permission denied or wrong architecture

Check that the binary is executable and that the archive matches your
operating system and CPU architecture. On a managed machine, use an
approved user-writable directory instead of changing system permissions.

### Apple macOS security prompts

The binary is not yet notarized by Apple, so macOS may block one that was
installed from a release archive. Verify the checksum first. If you trust
the release, allow this one application with **Open Anyway** in
**System Settings -> Privacy & Security**. Do not disable Gatekeeper for
the whole system.

### Microsoft Windows SmartScreen prompts

The binary is not yet signed, so Windows may show "Windows protected your
PC". Verify the checksum first. If you trust the release and your
security policy permits it, choose **More info -> Run anyway**, or open
the file's **Properties** and select **Unblock**. Do not disable
SmartScreen for the whole system.

### Package not found

Check the package name and that the Homebrew tap or Scoop bucket was
added. A package manager can be behind the GitHub release; until it
catches up, use the verified release archive.

## 9. Documentation and support

- [Getting started](https://osirisjson.org/docs/consumers/getting-started/)
- [Releases and checksums](https://github.com/osirisjson/osiris-consumers/releases)
- [Issues and support](https://github.com/osirisjson/osiris-consumers/issues)
- [Security policy](https://github.com/osirisjson/osiris-consumers/blob/main/SECURITY.md)
