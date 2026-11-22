# crashdiag.ps1 - read-only crash diagnosis for the soak host (2026-11-22). Writes D:\p2p-ai-ci\adm\crash\diag.txt.
# Reads: event log, WER report archive, minidump listing, RAM/CPU/BIOS facts, driver versions, WSL/Docker settings.
# SECURITY: read-only; no settings changed; output is redacted of user/PC names in the cloud before archiving.
$ErrorActionPreference = 'SilentlyContinue'
$out = 'D:\p2p-ai-ci\adm\crash'; New-Item -ItemType Directory -Force $out | Out-Null
$o = New-Object System.Collections.Generic.List[string]
function S($t) { $o.Add(''); $o.Add("=== $t") }
S 'OS / CPU / board / BIOS'
$os = Get-CimInstance Win32_OperatingSystem; $o.Add("$($os.Caption) $($os.Version) build $($os.BuildNumber); RAM visible $([math]::Round($os.TotalVisibleMemorySize/1MB,1)) GiB")
Get-CimInstance Win32_Processor | % { $o.Add("CPU $($_.Name) cores $($_.NumberOfCores) threads $($_.NumberOfLogicalProcessors)") }
Get-CimInstance Win32_BaseBoard | % { $o.Add("Board $($_.Manufacturer) $($_.Product)") }
Get-CimInstance Win32_BIOS | % { $o.Add("BIOS $($_.SMBIOSBIOSVersion) $($_.ReleaseDate)") }
S 'RAM modules (Speed = rated, ConfiguredClockSpeed = running)'
Get-CimInstance Win32_PhysicalMemory | % { $o.Add("$($_.BankLabel)/$($_.DeviceLocator) $([math]::Round($_.Capacity/1GB)) GiB $($_.Manufacturer) $($_.PartNumber.Trim()) rated $($_.Speed) running $($_.ConfiguredClockSpeed) V $($_.ConfiguredVoltage)") }
S 'Page file'
Get-CimInstance Win32_PageFileUsage | % { $o.Add("$($_.Name) alloc $($_.AllocatedBaseSize) MB peak $($_.PeakUsage) MB") }
S 'Bugchecks and unexpected shutdowns (System log, 60 days)'
Get-WinEvent -FilterHashtable @{LogName='System'; Id=41,1001,6008; StartTime=(Get-Date).AddDays(-60)} | % { $o.Add($_.TimeCreated.ToUniversalTime().ToString('s') + 'Z ' + $_.Id + ' ' + (($_.Message -replace '\s+',' ').Substring(0,[Math]::Min(300,$_.Message.Length)))) }
S 'Kernel-Power 41 details (BugcheckCode, PowerButtonTimestamp)'
Get-WinEvent -FilterHashtable @{LogName='System'; Id=41; StartTime=(Get-Date).AddDays(-60)} | % { $x=[xml]$_.ToXml(); $d=@{}; $x.Event.EventData.Data | % { $d[$_.Name]=$_.'#text' }; $o.Add($_.TimeCreated.ToUniversalTime().ToString('s') + "Z BugcheckCode=$($d.BugcheckCode) P1=$($d.BugcheckParameter1) Sleep=$($d.SleepInProgress) PowerButton=$($d.PowerButtonTimestamp) Lid=$($d.LidState)") }
S 'WHEA hardware errors (60 days)'
Get-WinEvent -FilterHashtable @{LogName='System'; ProviderName='Microsoft-Windows-WHEA-Logger'; StartTime=(Get-Date).AddDays(-60)} -MaxEvents 30 | % { $o.Add($_.TimeCreated.ToUniversalTime().ToString('s') + 'Z ' + $_.Id + ' ' + (($_.Message -replace '\s+',' ').Substring(0,[Math]::Min(250,$_.Message.Length)))) }
S 'Disk / NTFS / volmgr errors before crashes (60 days)'
Get-WinEvent -FilterHashtable @{LogName='System'; Level=1,2; StartTime=(Get-Date).AddDays(-60)} -MaxEvents 400 | Group-Object ProviderName,Id | Sort Count -Desc | Select -First 25 | % { $o.Add("$($_.Count) x $($_.Name)") }
S 'Errors in the 30 min before each crash'
foreach ($t in @('2026-11-18T04:00:26Z','2026-11-18T05:27:12Z','2026-11-22T05:19:57Z')) { $e=[datetime]::Parse($t).ToLocalTime(); $o.Add("-- before $t"); Get-WinEvent -FilterHashtable @{LogName='System','Application'; Level=1,2,3; StartTime=$e.AddMinutes(-30); EndTime=$e.AddMinutes(1)} -MaxEvents 30 | % { $o.Add($_.TimeCreated.ToUniversalTime().ToString('s') + 'Z ' + $_.Id + ' ' + $_.ProviderName + ' ' + (($_.Message -replace '\s+',' ').Substring(0,[Math]::Min(200,[int]$_.Message.Length)))) } }
S 'Minidumps'
Get-ChildItem C:\Windows\Minidump | % { $o.Add("$($_.Name) $($_.Length) $($_.LastWriteTimeUtc.ToString('s'))Z") }
if (-not (Test-Path C:\Windows\Minidump)) { $o.Add('C:\Windows\Minidump not readable (needs admin) or missing') }
S 'WER kernel reports'
Get-ChildItem C:\ProgramData\Microsoft\Windows\WER\ReportArchive,C:\ProgramData\Microsoft\Windows\WER\ReportQueue -Directory | ? { $_.Name -match 'Kernel|BlueScreen|LiveKernel' } | % { $o.Add($_.FullName); Get-Content (Join-Path $_.FullName 'Report.wer') | Select-String 'BCCode|BCP|Sig\[|DynamicSig|OsVer|EventType' | % { $o.Add('  ' + $_.Line) } }
S 'LiveKernelReports'
Get-ChildItem C:\Windows\LiveKernelReports -Recurse -File | % { $o.Add("$($_.FullName) $($_.Length) $($_.LastWriteTimeUtc.ToString('s'))Z") }
S 'Display / chipset / storage / network drivers'
Get-CimInstance Win32_PnPSignedDriver | ? { $_.DeviceClass -in 'DISPLAY','SYSTEM','SCSIADAPTER','HDC','NET','MEDIA' -and $_.DriverProviderName -notlike 'Microsoft*' } | Sort DeviceClass,DeviceName | % { $o.Add("$($_.DeviceClass) | $($_.DeviceName) | $($_.DriverProviderName) $($_.DriverVersion) $($_.DriverDate)") }
S 'Third-party kernel drivers loaded (non-Microsoft)'
Get-CimInstance Win32_SystemDriver | ? { $_.State -eq 'Running' } | % { $p=$_.PathName -replace '^\\\?\?\\',''; $v=(Get-Item $p).VersionInfo; if ($v.CompanyName -and $v.CompanyName -notlike 'Microsoft*') { $o.Add("$($_.Name) | $($v.CompanyName) | $($v.FileVersion)") } }
S 'WSL / Docker settings'
$w = Join-Path $env:USERPROFILE '.wslconfig'; if (Test-Path $w) { $o.Add('.wslconfig:'); Get-Content $w | % { $o.Add('  ' + $_) } } else { $o.Add('.wslconfig: none (WSL2 default = 50% of RAM, swap 25%)') }
$ds = Join-Path $env:APPDATA 'Docker\settings-store.json'; if (-not (Test-Path $ds)) { $ds = Join-Path $env:APPDATA 'Docker\settings.json' }
if (Test-Path $ds) { $j = Get-Content $ds -Raw | ConvertFrom-Json; foreach ($k in 'memoryMiB','MemoryMiB','cpus','Cpus','swapMiB','SwapMiB','wslEngineEnabled','WslEngineEnabled','useResourceSaver','UseResourceSaver') { if ($j.PSObject.Properties[$k]) { $o.Add("docker $k = $($j.$k)") } } }
$o.Add('wsl --version:'); (wsl.exe --version 2>&1 | Out-String) -replace "`0",'' -split "`n" | ? { $_.Trim() } | % { $o.Add('  ' + $_.Trim()) }
$o.Add('wsl -l -v:'); (wsl.exe -l -v 2>&1 | Out-String) -replace "`0",'' -split "`n" | ? { $_.Trim() } | % { $o.Add('  ' + $_.Trim()) }
$o.Add('docker info:'); docker info --format '{{.ServerVersion}} mem={{.MemTotal}} cpus={{.NCPU}} kernel={{.KernelVersion}}' 2>&1 | % { $o.Add('  ' + $_) }
S 'Other VMs / containers running now'
docker ps --format '{{.Names}} {{.Image}} {{.Status}}' 2>&1 | % { $o.Add('  ' + $_) }
Get-Process vmmem*,vmmemWSL,VirtualBox*,VBoxHeadless,vmware* | % { $o.Add("  $($_.Name) WS $([math]::Round($_.WorkingSet64/1GB,2)) GiB") }
S 'Power plan / sleep'
(powercfg /getactivescheme 2>&1) | % { $o.Add('  ' + $_) }
$o | Set-Content -Encoding utf8 (Join-Path $out 'diag.txt')
'ok'
