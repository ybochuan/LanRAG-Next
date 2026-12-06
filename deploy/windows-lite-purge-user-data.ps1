<#
.SYNOPSIS
    Deletes the LanRAG Lite per-user data directory, but only when the uninstaller was
    explicitly asked to do so.

.DESCRIPTION
    deploy/windows-lite.nsi calls this script from the uninstaller, and only after the user
    ticked the optional "also delete local knowledge bases and app settings" checkbox and
    confirmed the second dialog. A default uninstall, a silent uninstall and an upgrade
    install never call it.

    Rules enforced here:
      * Only %LOCALAPPDATA%\LanRAG Lite of the current user is touched, and only when that
        path sits inside the current user profile.
      * Nothing is deleted when the directory is missing, is a reparse point (junction or
        symlink), contains a reparse point, or when a custom data location is configured;
        those cases stop with their own exit code and delete nothing.
      * Nothing is deleted while LanRAG Lite or one of its helper processes is still
        running, or while desktop.lock is held. Processes are never terminated.
      * Backup files inside the data directory (*.bak*, *backup*) are kept and listed.
      * With -KeepModelConfig, .env.lite, model-supervisor-state.json and the preferences
        directory are kept as well; their contents are never read or copied.
      * After deleting, the directory is verified; any residue is reported and the run is
        not reported as successful.

.PARAMETER InstallDir
    Installation directory reported by the uninstaller.

.PARAMETER KeepModelConfig
    When set, the model configuration of this installation is kept: .env.lite,
    model-supervisor-state.json and the preferences directory are not deleted.

.PARAMETER ReportPath
    Path of an ASCII status report. The uninstaller deletes any previous report before
    calling, so a stale report can never be mistaken for a fresh success.

.NOTES
    Exit codes: 0 cleaned; 2 cleaned but backups or model configuration kept; 10 data directory not found;
    20 custom data location (handle manually); 21 path anomaly, junction or symlink;
    22 program still running or file locked; 30 partial failure; 40 environment failure;
    1 unexpected error.
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string] $InstallDir = '',
    [string] $ReportPath = '',
    [switch] $KeepModelConfig
)

$ErrorActionPreference = 'Stop'

$EXIT_CLEAN = 0
$EXIT_CLEAN_PRESERVED = 2
$EXIT_UNEXPECTED = 1
$EXIT_NOT_FOUND = 10
$EXIT_CUSTOM_LOCATION = 20
$EXIT_PATH_ANOMALY = 21
$EXIT_RUNNING = 22
$EXIT_PARTIAL = 30
$EXIT_ENVIRONMENT = 40

$script:Status = 'failed'
$script:ProfilePath = ''
$script:DeletedFiles = 0
$script:DeletedDirs = 0
$script:Notes = New-Object 'System.Collections.Generic.List[string]'
$script:Preserved = New-Object 'System.Collections.Generic.List[string]'
$script:KeptBackups = New-Object 'System.Collections.Generic.List[string]'
$script:KeptModelConfig = New-Object 'System.Collections.Generic.List[string]'
$script:KeptDirs = New-Object 'System.Collections.Generic.List[string]'
$script:Failed = New-Object 'System.Collections.Generic.List[string]'
$script:Remaining = New-Object 'System.Collections.Generic.List[string]'
$script:Planned = New-Object 'System.Collections.Generic.List[string]'
$isWhatIf = [bool] $WhatIfPreference

function Add-Note {
    param([string] $Text)
    if ($Text) { $script:Notes.Add($Text) | Out-Null }
}

function Limit-List {
    param([object] $Items, [int] $Max)
    $result = New-Object 'System.Collections.Generic.List[string]'
    $count = 0
    foreach ($item in $Items) {
        if ($count -ge $Max) { break }
        $result.Add([string] $item) | Out-Null
        $count++
    }
    return $result
}

function Get-CleanPath {
    param([string] $Path, [string] $Base = '')
    if ([string]::IsNullOrWhiteSpace($Path)) { return $null }
    $value = $Path.Trim().Trim('"').Trim("'")
    if ([string]::IsNullOrWhiteSpace($value)) { return $null }
    if ($Base -and -not [IO.Path]::IsPathRooted($value)) { $value = Join-Path $Base $value }
    try { $full = [IO.Path]::GetFullPath($value) } catch { return $null }
    if ($full.Length -gt 3) { $full = $full.TrimEnd('\', '/') }
    return $full
}

function Test-IsUnder {
    param([string] $Path, [string] $Root)
    if ([string]::IsNullOrWhiteSpace($Path) -or [string]::IsNullOrWhiteSpace($Root)) { return $false }
    if ($Path.Equals($Root, [StringComparison]::OrdinalIgnoreCase)) { return $true }
    $prefix = $Root.TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar
    return $Path.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)
}

function Test-IsBackupName {
    param([string] $Name)
    if ([string]::IsNullOrWhiteSpace($Name)) { return $false }
    return ($Name -like '*.bak*') -or ($Name -like '*backup*')
}

function Test-IsModelConfigName {
    param([string] $Name)
    if ([string]::IsNullOrWhiteSpace($Name)) { return $false }
    return @('.env.lite', 'model-supervisor-state.json', 'preferences') -contains $Name
}

function Get-AttributesSafe {
    param([string] $Path)
    return [IO.File]::GetAttributes($Path)
}

function Write-Report {
    param([int] $Code)
    if ([string]::IsNullOrWhiteSpace($ReportPath)) { return $true }
    $lines = New-Object 'System.Collections.Generic.List[string]'
    $lines.Add("STATUS=$($script:Status)") | Out-Null
    $lines.Add("EXIT=$Code") | Out-Null
    $lines.Add("PROFILE=$($script:ProfilePath)") | Out-Null
    $lines.Add("WHATIF=$($isWhatIf)") | Out-Null
    $lines.Add("DELETED_FILES=$($script:DeletedFiles)") | Out-Null
    $lines.Add("DELETED_DIRS=$($script:DeletedDirs)") | Out-Null
    $lines.Add("PRESERVED=$($script:Preserved.Count)") | Out-Null
    $lines.Add("FAILED=$($script:Failed.Count)") | Out-Null
    $lines.Add("REMAINING=$($script:Remaining.Count)") | Out-Null
    $lines.Add("PLANNED=$($script:Planned.Count)") | Out-Null
    foreach ($item in (Limit-List $script:Preserved 20)) { $lines.Add("PRESERVED_ITEM=$item") | Out-Null }
    foreach ($item in (Limit-List $script:Failed 20)) { $lines.Add("FAILED_ITEM=$item") | Out-Null }
    foreach ($item in (Limit-List $script:Remaining 20)) { $lines.Add("REMAINING_ITEM=$item") | Out-Null }
    foreach ($item in (Limit-List $script:Planned 50)) { $lines.Add("PLANNED_ITEM=$item") | Out-Null }
    foreach ($item in (Limit-List $script:Notes 20)) { $lines.Add("NOTE=$item") | Out-Null }
    $text = ($lines -join [Environment]::NewLine) + [Environment]::NewLine
    try {
        $directory = [IO.Path]::GetDirectoryName($ReportPath)
        if ($directory -and -not [IO.Directory]::Exists($directory)) { [IO.Directory]::CreateDirectory($directory) | Out-Null }
        [IO.File]::WriteAllText($ReportPath, $text, (New-Object 'System.Text.UTF8Encoding'($false)))
        return $true
    } catch {
        return $false
    }
}

function Stop-With {
    param([int] $Code, [string] $Status, [string] $Note = '')
    if ($Note) { Add-Note $Note }
    $script:Status = $Status
    $written = Write-Report -Code $Code
    if (-not $written -and ($Code -eq $EXIT_CLEAN -or $Code -eq $EXIT_CLEAN_PRESERVED)) {
        $script:Status = 'failed'
        exit $EXIT_ENVIRONMENT
    }
    exit $Code
}

try {
    $localAppData = Get-CleanPath -Path $env:LOCALAPPDATA
    $userProfile = Get-CleanPath -Path $env:USERPROFILE
    if (-not $localAppData) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'LOCALAPPDATA is empty or cannot be parsed' }
    if ($localAppData.StartsWith('\\')) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'LOCALAPPDATA is a UNC path' }
    if (-not [IO.Directory]::Exists($localAppData)) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'LOCALAPPDATA does not exist' }
    $localAttributes = Get-AttributesSafe -Path $localAppData
    if (($localAttributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'LOCALAPPDATA is a reparse point' }
    if (-not $userProfile) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'USERPROFILE is empty or cannot be parsed' }
    if (-not (Test-IsUnder -Path $localAppData -Root $userProfile)) {
        Stop-With $EXIT_CUSTOM_LOCATION 'refused' "LOCALAPPDATA is outside the current user profile: $localAppData"
    }

    $profile = Get-CleanPath -Path (Join-Path $localAppData 'LanRAG Lite')
    $script:ProfilePath = $profile
    if (-not [IO.Directory]::Exists($profile)) { Stop-With $EXIT_NOT_FOUND 'skipped' 'the data directory does not exist' }
    $profileAttributes = Get-AttributesSafe -Path $profile
    if (($profileAttributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'the data directory is a reparse point' }
    if (($profileAttributes -band [IO.FileAttributes]::Directory) -eq 0) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'the data directory is not a directory' }

    $installPath = Get-CleanPath -Path $InstallDir
    if ($installPath) {
        if (Test-IsUnder -Path $installPath -Root $profile) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'the install directory is inside the data directory' }
        if (Test-IsUnder -Path $profile -Root $installPath) { Stop-With $EXIT_PATH_ANOMALY 'refused' 'the data directory is inside the install directory' }
    }

    $customKeys = @('LOCAL_STORAGE_BASE_DIR', 'DB_PATH', 'LOG_PATH', 'XDG_CONFIG_HOME')
    $custom = New-Object 'System.Collections.Generic.List[string]'
    foreach ($scope in @('Process', 'User', 'Machine')) {
        foreach ($key in $customKeys) {
            $raw = [Environment]::GetEnvironmentVariable($key, $scope)
            if ([string]::IsNullOrWhiteSpace($raw)) { continue }
            $resolved = Get-CleanPath -Path $raw -Base $profile
            if (-not $resolved) { $custom.Add("$scope $key cannot be parsed") | Out-Null; continue }
            if (-not (Test-IsUnder -Path $resolved -Root $profile)) { $custom.Add("$scope $key -> $resolved") | Out-Null }
        }
    }
    $envFile = Join-Path $profile '.env.lite'
    if ([IO.File]::Exists($envFile)) {
        $envLines = @()
        try { $envLines = [IO.File]::ReadAllLines($envFile) } catch { Add-Note 'the .env.lite file could not be read' }
        foreach ($line in $envLines) {
            if ($line -notmatch '^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$') { continue }
            $key = $Matches[1]
            $value = $Matches[2]
            if ($customKeys -notcontains $key) { continue }
            if ([string]::IsNullOrWhiteSpace($value)) { continue }
            $resolved = Get-CleanPath -Path $value -Base $profile
            if (-not $resolved) { $custom.Add(".env.lite $key cannot be parsed") | Out-Null; continue }
            if (-not (Test-IsUnder -Path $resolved -Root $profile)) { $custom.Add(".env.lite $key -> $resolved") | Out-Null }
        }
    }
    if ($custom.Count -gt 0) {
        foreach ($item in $custom) { Add-Note "custom data location: $item" }
        Stop-With $EXIT_CUSTOM_LOCATION 'refused' 'a custom data location is configured; nothing was deleted'
    }

    $lockPath = Join-Path $profile 'desktop.lock'
    if ([IO.File]::Exists($lockPath)) {
        $handle = $null
        $locked = $false
        try {
            $handle = [IO.File]::Open($lockPath, [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::None)
        } catch {
            $locked = $true
        }
        if ($handle) { $handle.Dispose(); $handle = $null }
        if ($locked) { Stop-With $EXIT_RUNNING 'refused' 'desktop.lock is held; LanRAG Lite is still running' }
    }

    $knownNames = @('LanRAG Lite', 'LanRAG Desktop', 'extension-host', 'model-supervisor')
    $uninstallerPath = $null
    if ($installPath) { $uninstallerPath = Get-CleanPath -Path (Join-Path $installPath 'Uninstall.exe') }
    $blocking = New-Object 'System.Collections.Generic.List[string]'
    $noted = New-Object 'System.Collections.Generic.List[string]'
    $allProcesses = @()
    try { $allProcesses = @(Get-Process -ErrorAction SilentlyContinue) } catch { $allProcesses = @() }
    foreach ($process in $allProcesses) {
        if ($process.Id -eq $PID) { continue }
        $name = $process.ProcessName
        $path = $null
        try { $path = $process.Path } catch { $path = $null }
        if ([string]::IsNullOrWhiteSpace($path)) {
            if ($knownNames -contains $name) { $blocking.Add("$name (path unreadable)") | Out-Null }
            continue
        }
        $resolved = Get-CleanPath -Path $path
        if (-not $resolved) {
            if ($knownNames -contains $name) { $blocking.Add("$name (path cannot be parsed)") | Out-Null }
            continue
        }
        if ($uninstallerPath -and $resolved.Equals($uninstallerPath, [StringComparison]::OrdinalIgnoreCase)) { continue }
        if ((Test-IsUnder -Path $resolved -Root $profile) -or ($installPath -and (Test-IsUnder -Path $resolved -Root $installPath))) {
            $blocking.Add("$name -> $resolved") | Out-Null
            continue
        }
        if ($knownNames -contains $name) { $noted.Add("$name -> $resolved") | Out-Null }
    }
    if ($blocking.Count -gt 0) {
        foreach ($item in $blocking) { Add-Note "still running: $item" }
        Stop-With $EXIT_RUNNING 'refused' 'LanRAG Lite or a helper process of this installation is still running; nothing was deleted'
    }
    foreach ($item in $noted) { Add-Note "not this installation, not blocking: $item" }

    $planFiles = New-Object 'System.Collections.Generic.List[string]'
    $planDirs = New-Object 'System.Collections.Generic.List[string]'
    $stack = New-Object 'System.Collections.Generic.Stack[string]'
    $stack.Push($profile)
    $reparse = $null
    while ($stack.Count -gt 0) {
        $current = $stack.Pop()
        $isTopLevel = $current.Equals($profile, [StringComparison]::OrdinalIgnoreCase)
        $entries = @()
        try { $entries = @([IO.Directory]::EnumerateFileSystemEntries($current)) } catch { Stop-With $EXIT_PATH_ANOMALY 'refused' "cannot enumerate $current" }
        foreach ($entry in $entries) {
            if (-not (Test-IsUnder -Path $entry -Root $profile)) { Stop-With $EXIT_PATH_ANOMALY 'refused' "entry outside the data directory: $entry" }
            $name = [IO.Path]::GetFileName($entry)
            $attributes = $null
            try { $attributes = Get-AttributesSafe -Path $entry } catch { Stop-With $EXIT_PATH_ANOMALY 'refused' "cannot read attributes of $entry" }
            if (($attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { $reparse = $entry; break }
            if (Test-IsBackupName -Name $name) { $script:KeptBackups.Add($entry) | Out-Null; $script:Preserved.Add($entry) | Out-Null; continue }
            if ($KeepModelConfig -and $isTopLevel -and (Test-IsModelConfigName -Name $name)) {
                $script:KeptModelConfig.Add($entry) | Out-Null
                $script:Preserved.Add($entry) | Out-Null
                continue
            }
            if (($attributes -band [IO.FileAttributes]::Directory) -ne 0) {
                $planDirs.Add($entry) | Out-Null
                $stack.Push($entry)
            } else {
                $planFiles.Add($entry) | Out-Null
            }
        }
        if ($reparse) { break }
    }
    if ($reparse) {
        Add-Note "reparse point: $reparse"
        Stop-With $EXIT_PATH_ANOMALY 'refused' 'a junction or symlink was found; nothing was deleted'
    }

    if ($isWhatIf) {
        foreach ($item in $planFiles) { $script:Planned.Add($item) | Out-Null }
        foreach ($item in $planDirs) { $script:Planned.Add($item) | Out-Null }
        foreach ($item in $script:KeptBackups) { Add-Note "kept backup: $item" }
        foreach ($item in $script:KeptModelConfig) { Add-Note "kept model configuration: $item" }
        $code = $EXIT_CLEAN
        if ($script:Preserved.Count -gt 0) { $code = $EXIT_CLEAN_PRESERVED }
        Stop-With $code 'whatif' 'nothing was deleted because -WhatIf was used'
    }

    foreach ($file in $planFiles) {
        if (-not $PSCmdlet.ShouldProcess($file, 'Delete file')) { $script:Planned.Add($file) | Out-Null; continue }
        try {
            $attributes = Get-AttributesSafe -Path $file
            if (($attributes -band [IO.FileAttributes]::ReadOnly) -ne 0) {
                [IO.File]::SetAttributes($file, ($attributes -band (-bnot [IO.FileAttributes]::ReadOnly)))
            }
            [IO.File]::Delete($file)
            $script:DeletedFiles++
        } catch {
            $script:Failed.Add($file) | Out-Null
        }
    }

    $ordered = @($planDirs | Sort-Object -Property @{ Expression = { ($_ -split '[\\/]').Count } } -Descending)
    foreach ($dir in $ordered) {
        if (-not $PSCmdlet.ShouldProcess($dir, 'Delete directory')) { $script:Planned.Add($dir) | Out-Null; continue }
        try {
            [IO.Directory]::Delete($dir, $false)
            $script:DeletedDirs++
        } catch {
            $kept = @()
            try { $kept = @([IO.Directory]::EnumerateFileSystemEntries($dir)) } catch { $kept = @('?') }
            $unexpected = @($kept | Where-Object { -not (Test-IsBackupName -Name ([IO.Path]::GetFileName($_))) })
            if ($unexpected.Count -gt 0) {
                $script:Failed.Add($dir) | Out-Null
            } else {
                $script:KeptDirs.Add($dir) | Out-Null
                $script:Preserved.Add($dir) | Out-Null
            }
        }
    }

    $left = @()
    try { $left = @([IO.Directory]::EnumerateFileSystemEntries($profile)) } catch { $left = @('?') }
    foreach ($entry in $left) {
        $name = [IO.Path]::GetFileName($entry)
        if (Test-IsBackupName -Name $name) { continue }
        if ($KeepModelConfig -and (Test-IsModelConfigName -Name $name)) { continue }
        if ($script:KeptDirs -contains $entry) { continue }
        $script:Remaining.Add($entry) | Out-Null
    }
    if ($script:Failed.Count -gt 0 -or $script:Remaining.Count -gt 0) {
        foreach ($item in $script:Failed) { Add-Note "could not delete: $item" }
        foreach ($item in $script:Remaining) { Add-Note "still present: $item" }
        Stop-With $EXIT_PARTIAL 'failed' 'some entries could not be deleted; the data directory is not fully cleaned'
    }

    if ($script:Preserved.Count -eq 0) {
        if ($PSCmdlet.ShouldProcess($profile, 'Delete data directory')) {
            try {
                [IO.Directory]::Delete($profile, $false)
                $script:DeletedDirs++
            } catch {
                Add-Note 'the empty data directory was left in place'
            }
        }
    } else {
        if ($script:KeptBackups.Count -gt 0) { Add-Note "backups were kept: $($script:KeptBackups.Count) item(s)" }
        if ($script:KeptModelConfig.Count -gt 0) { Add-Note "model configuration was kept: $($script:KeptModelConfig.Count) item(s)" }
    }

    if ($userProfile) {
        $devData = Join-Path $userProfile '.weknora'
        if ([IO.Directory]::Exists($devData)) { Add-Note "development data directory not touched: $devData" }
    }

    $code = $EXIT_CLEAN
    if ($script:Preserved.Count -gt 0) { $code = $EXIT_CLEAN_PRESERVED }
    Stop-With $code 'completed' 'only the default data directory of the current user was processed'
}
catch {
    $message = $_.Exception.Message
    Stop-With $EXIT_UNEXPECTED 'failed' "unexpected error: $message"
}
