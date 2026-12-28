<#
.SYNOPSIS
Installs KillPort on Windows from GitHub Releases with SHA-256 verification.

.DESCRIPTION
Downloads the matching KillPort release archive and checksums.txt from
https://github.com/Ricrdoss/KillPort/releases, verifies the SHA-256 digest,
installs killport.exe into a per-user directory, and adds that directory to
the current user's PATH.

.EXAMPLE
irm https://raw.githubusercontent.com/Ricrdoss/KillPort/main/install.ps1 | iex

.EXAMPLE
.\install.ps1 -Version v1.1.0 -InstallDir "$env:LOCALAPPDATA\Programs\KillPort"
#>
[CmdletBinding()]
param(
    [string]$Version = $env:KILLPORT_VERSION,
    [string]$InstallDir = $env:KILLPORT_INSTALL_DIR,
    [switch]$NoPath
)

& {
    param(
        [string]$RequestedVersion,
        [string]$RequestedInstallDir,
        [bool]$SkipPathUpdate
    )

    Set-StrictMode -Version Latest
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    $repo = 'Ricrdoss/KillPort'
    $userAgent = 'killport-installer'
    $tagPattern = '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072 -bor 12288
    } catch {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072
    }

    if (-not $SkipPathUpdate -and $env:KILLPORT_NO_PATH -in @('1', 'true', 'TRUE', 'yes', 'YES')) {
        $SkipPathUpdate = $true
    }

    if ([string]::IsNullOrWhiteSpace($RequestedInstallDir)) {
        if ([string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
            throw 'LOCALAPPDATA is not set. Specify -InstallDir or KILLPORT_INSTALL_DIR.'
        }
        $RequestedInstallDir = Join-Path $env:LOCALAPPDATA 'Programs\KillPort'
    }

    $arch = $env:PROCESSOR_ARCHITECTURE
    if ($env:PROCESSOR_ARCHITEW6432) {
        $arch = $env:PROCESSOR_ARCHITEW6432
    }
    switch ($arch.ToUpperInvariant()) {
        'AMD64' { }
        'ARM64' {
            Write-Warning 'Windows ARM64 detected; installing the windows_amd64 binary (runs via Windows x64 emulation).'
        }
        default {
            throw "Unsupported Windows architecture '$arch'. KillPort publishes 64-bit Windows builds (amd64)."
        }
    }

    function Normalize-DirPath {
        param([string]$PathValue)
        $trimmed = $PathValue.Trim()
        if ($trimmed.Length -ge 2 -and $trimmed.StartsWith('"') -and $trimmed.EndsWith('"')) {
            $trimmed = $trimmed.Substring(1, $trimmed.Length - 2).Trim()
        }
        if ($trimmed.Length -gt 3) {
            $trimmed = $trimmed.TrimEnd('\')
        }
        return $trimmed.ToLowerInvariant()
    }

    function Resolve-ReleaseTag {
        param([string]$InputVersion)

        if (-not [string]::IsNullOrWhiteSpace($InputVersion)) {
            $candidate = $InputVersion.Trim()
            if (-not $candidate.StartsWith('v')) {
                $candidate = "v$candidate"
            }
            if ($candidate -notmatch $tagPattern) {
                throw "Invalid version '$InputVersion'. Expected vMAJOR.MINOR.PATCH (for example v1.1.0)."
            }
            return $candidate
        }

        # Resolve the latest release redirect first to avoid GitHub API rate limits.
        try {
            $request = [System.Net.HttpWebRequest]::Create("https://github.com/$repo/releases/latest")
            $request.Method = 'HEAD'
            $request.UserAgent = $userAgent
            $request.AllowAutoRedirect = $false
            $request.Timeout = 15000
            try {
                $response = $request.GetResponse()
            } catch [System.Net.WebException] {
                $response = $_.Exception.Response
                if ($null -eq $response) {
                    throw
                }
            }
            try {
                $location = $response.Headers['Location']
                if (-not [string]::IsNullOrWhiteSpace($location) -and $location -match '/releases/tag/([^/?#]+)$') {
                    $resolved = $Matches[1]
                    if ($resolved -match $tagPattern) {
                        return $resolved
                    }
                }
            } finally {
                $response.Close()
            }
        } catch {
            # Fall back to the GitHub Releases API below.
        }

        $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest" -Headers @{ 'User-Agent' = $userAgent }
        if ($null -eq $release -or [string]::IsNullOrWhiteSpace($release.tag_name) -or $release.tag_name -notmatch $tagPattern) {
            throw 'Could not determine the latest KillPort release tag from GitHub.'
        }
        return $release.tag_name
    }

    function Add-UserPathEntry {
        param([string]$Directory)

        $cleanDir = $Directory.Trim().TrimEnd('\')
        $normTarget = Normalize-DirPath $cleanDir

        $envKey = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
        if ($null -eq $envKey) {
            throw 'Unable to open HKCU\Environment to update PATH.'
        }

        $added = $false
        try {
            $currentPath = [string]$envKey.GetValue(
                'Path',
                '',
                [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames
            )

            $existing = @()
            if (-not [string]::IsNullOrWhiteSpace($currentPath)) {
                $existing = $currentPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
            }

            $alreadyPresent = $false
            foreach ($entry in $existing) {
                if ((Normalize-DirPath $entry) -eq $normTarget) {
                    $alreadyPresent = $true
                    break
                }
            }

            if (-not $alreadyPresent) {
                $newPath = if ($existing.Count -eq 0) { $cleanDir } else { ($existing + $cleanDir) -join ';' }
                $envKey.SetValue('Path', $newPath, [Microsoft.Win32.RegistryValueKind]::ExpandString)
                $added = $true
            }
        } finally {
            $envKey.Close()
        }

        $sessionEntries = @()
        if (-not [string]::IsNullOrWhiteSpace($env:Path)) {
            $sessionEntries = $env:Path -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        }
        $inSession = $false
        foreach ($entry in $sessionEntries) {
            if ((Normalize-DirPath $entry) -eq $normTarget) {
                $inSession = $true
                break
            }
        }
        if (-not $inSession) {
            $env:Path = if ([string]::IsNullOrWhiteSpace($env:Path)) { $cleanDir } else { "$cleanDir;$env:Path" }
        }

        if ($added) {
            try {
                if (-not ('KillPortInstallerNative.EnvironmentBroadcast' -as [type])) {
                    Add-Type -Namespace 'KillPortInstallerNative' -Name 'EnvironmentBroadcast' -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
public static extern IntPtr SendMessageTimeout(
    IntPtr hWnd,
    uint Msg,
    UIntPtr wParam,
    string lParam,
    uint fuFlags,
    uint uTimeout,
    out UIntPtr lpdwResult);
'@
                }
                $result = [UIntPtr]::Zero
                [void][KillPortInstallerNative.EnvironmentBroadcast]::SendMessageTimeout(
                    [IntPtr]0xffff,
                    0x001A,
                    [UIntPtr]::Zero,
                    'Environment',
                    0x0002,
                    5000,
                    [ref]$result
                )
            } catch {
                # Broadcasting is best-effort; new terminals still read HKCU\Environment.
            }
        }

        return $added
    }

    $tag = Resolve-ReleaseTag -InputVersion $RequestedVersion
    $versionNumber = $tag.Substring(1)
    $archiveName = "killport_${versionNumber}_windows_amd64.zip"
    $baseUrl = "https://github.com/$repo/releases/download/$tag"
    $archiveUrl = "$baseUrl/$archiveName"
    $checksumsUrl = "$baseUrl/checksums.txt"

    $tempDir = Join-Path ([IO.Path]::GetTempPath()) ("killport-install-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tempDir -Force | Out-Null

    try {
        $archivePath = Join-Path $tempDir $archiveName
        $checksumsPath = Join-Path $tempDir 'checksums.txt'
        $extractDir = Join-Path $tempDir 'extract'

        Write-Host "Downloading KillPort $tag ($archiveName)..."
        Invoke-WebRequest -Uri $archiveUrl -OutFile $archivePath -Headers @{ 'User-Agent' = $userAgent } -UseBasicParsing
        Invoke-WebRequest -Uri $checksumsUrl -OutFile $checksumsPath -Headers @{ 'User-Agent' = $userAgent } -UseBasicParsing

        $expectedHash = $null
        foreach ($line in Get-Content -Path $checksumsPath) {
            if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(.+?)\s*$') {
                if ($Matches[2] -eq $archiveName) {
                    $expectedHash = $Matches[1].ToLowerInvariant()
                    break
                }
            }
        }
        if ([string]::IsNullOrWhiteSpace($expectedHash)) {
            throw "Could not find a SHA-256 entry for '$archiveName' in checksums.txt."
        }

        $actualHash = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            throw "SHA-256 verification failed for $archiveName (expected $expectedHash, got $actualHash)."
        }
        Write-Host "Verified SHA-256 checksum."

        Expand-Archive -Path $archivePath -DestinationPath $extractDir -Force

        $sourceExe = Join-Path $extractDir 'killport.exe'
        if (-not (Test-Path -LiteralPath $sourceExe -PathType Leaf)) {
            throw "Archive '$archiveName' did not contain killport.exe."
        }

        New-Item -ItemType Directory -Path $RequestedInstallDir -Force | Out-Null
        $destExe = Join-Path $RequestedInstallDir 'killport.exe'

        try {
            Copy-Item -LiteralPath $sourceExe -Destination $destExe -Force
        } catch {
            throw "Could not write '$destExe'. Close any running KillPort process and try again. ($($_.Exception.Message))"
        }

        foreach ($docFile in @('LICENSE', 'README.md')) {
            $sourceDoc = Join-Path $extractDir $docFile
            if (Test-Path -LiteralPath $sourceDoc -PathType Leaf) {
                Copy-Item -LiteralPath $sourceDoc -Destination (Join-Path $RequestedInstallDir $docFile) -Force
            }
        }

        $pathUpdated = $false
        if (-not $SkipPathUpdate) {
            $pathUpdated = Add-UserPathEntry -Directory $RequestedInstallDir
        }

        Write-Host ''
        Write-Host "Installed KillPort $tag to $destExe"
        & $destExe version

        if ($SkipPathUpdate) {
            Write-Host ''
            Write-Host "Skipped PATH update. Run '$destExe' directly or add '$RequestedInstallDir' to your PATH."
        } elseif ($pathUpdated) {
            Write-Host ''
            Write-Host "Added '$RequestedInstallDir' to your user PATH."
            Write-Host "You can run 'killport' now, or open a new terminal to use it anywhere."
        } else {
            Write-Host ''
            Write-Host "Run 'killport' to open the interactive view, or 'killport --help' for CLI options."
        }
    } finally {
        if (Test-Path -LiteralPath $tempDir) {
            Remove-Item -LiteralPath $tempDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
} $Version $InstallDir ([bool]$NoPath)
