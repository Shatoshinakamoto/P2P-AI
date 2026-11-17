@echo off
rem deploy/volunteer/windows/oem/install.bat -- first-logon script of the P2P-AI Windows VM
rem (docs/features/volunteer-windows-vm.md, docs/files/windows-vm-oem.md).
rem
rem Purpose: dockur/windows copies the image's /oem folder into the VM as C:\OEM and runs this file once, at the
rem end of the automatic install (the "prepare" step of setup.sh --windows). It closes what the VM does not need
rem and then shuts the VM down, which ends the prepare step: setup.sh sees the container stop cleanly and
rem starts the VM again in run mode, on a network with no way out.
rem
rem Trust boundary: runs as the VM's administrator, inside the guest. It reads nothing from outside the VM and
rem writes only Windows settings and C:\OEM\p2p-prepared.txt.
rem
rem Security controls (NIST SP 800-53 CM-7 least functionality, SC-7 boundary protection, AC-17 remote access):
rem   1. Remote Desktop off. dockur forwards port 3389 into the VM by default; nothing in this stack uses it.
rem   2. Insecure guest logons for SMB off again. dockur turns them on for its file share, which this stack
rem      disables (SAMBA=N in the entry wrapper).
rem   3. Windows Firewall on for every profile, inbound AND outbound blocked by default, and the Remote Desktop,
rem      Network Discovery and File and Printer Sharing rule groups off. Groups are named by their resource
rem      strings, so this works in every display language.
rem   4a. The Windows toolkits chosen in setup (oem\p2p\install-toolkits.ps1): Git, Python, Node.js, PowerShell 7,
rem      each checked against its pinned SHA-256 again, installed silently; a failure is logged and the prepare
rem      step goes on.
rem   4. The Windows sandbox runner (oem\p2p\setup-runner.ps1): its own standard account with no stored password,
rem      C:\p2p with access lists, no outbound allow rule but the DHCP client's, one inbound rule for the runner's
rem      port 7400 from the VM's own subnet only, and the two scheduled tasks that configure and start it at boot
rem      (docs/files/windows-vm-oem.md). A failure is logged and the prepare step still ends; the runner is then
rem      missing; C:\OEM\install.log shows why (a health check through the bridge to the node follows).
rem   5. A marker file with the date, for troubleshooting.
rem   6. Shutdown after 30 seconds.
rem Every step prints its exit code. dockur's caller writes this script's output to C:\OEM\install.log, because the
rem entry wrapper sets LOG=Y (an audit trail inside the VM, NIST AU-2).
setlocal EnableExtensions

echo [p2p] 1. Remote Desktop off
reg.exe add "HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server" /v fDenyTSConnections /t REG_DWORD /d 1 /f
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 2. Insecure guest SMB logons off
reg.exe add "HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters" /v AllowInsecureGuestAuth /t REG_DWORD /d 0 /f
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 3. Firewall on, inbound and outbound blocked, remote access groups off
netsh.exe advfirewall set allprofiles state on
echo [p2p] exit code %ERRORLEVEL%
netsh.exe advfirewall set allprofiles firewallpolicy blockinbound,blockoutbound
echo [p2p] exit code %ERRORLEVEL%
rem Remote Desktop
netsh.exe advfirewall firewall set rule group="@FirewallAPI.dll,-28752" new enable=No
echo [p2p] exit code %ERRORLEVEL%
rem Network Discovery
netsh.exe advfirewall firewall set rule group="@FirewallAPI.dll,-32752" new enable=No
echo [p2p] exit code %ERRORLEVEL%
rem File and Printer Sharing
netsh.exe advfirewall firewall set rule group="@FirewallAPI.dll,-28502" new enable=No
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 4a. Windows toolkits chosen in setup (none unless chosen)
rem SECURITY: each installer is checked against its pinned SHA-256 again before it runs (docs/files/windows-toolkits-lock.md).
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "C:\OEM\p2p\install-toolkits.ps1"
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 4. Windows sandbox runner
rem SECURITY: Windows PowerShell from its absolute path, no profile, the script from C:\OEM (copied from the image).
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "C:\OEM\p2p\setup-runner.ps1"
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 5. Marker
echo P2P-AI Windows VM prepared %DATE% %TIME%> "C:\OEM\p2p-prepared.txt"
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 6. Shutdown in 30 seconds; this ends the prepare step
shutdown.exe /s /t 30 /c "P2P-AI: the Windows VM is prepared"
echo [p2p] exit code %ERRORLEVEL%

endlocal
exit /b 0
