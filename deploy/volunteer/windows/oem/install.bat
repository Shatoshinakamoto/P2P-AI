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
rem   3. Windows Firewall on for every profile, inbound blocked by default, and the Remote Desktop, Network
rem      Discovery and File and Printer Sharing rule groups off. Groups are named by their resource strings, so
rem      this works in every display language.
rem   4. A marker file with the date, for troubleshooting.
rem   5. Shutdown after 30 seconds.
rem A later slice adds the Windows runner here, with one inbound rule for its port only.
rem Every step prints its exit code. dockur's caller writes this script's output to C:\OEM\install.log, because the
rem entry wrapper sets LOG=Y (an audit trail inside the VM, NIST AU-2).
setlocal EnableExtensions

echo [p2p] 1. Remote Desktop off
reg.exe add "HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server" /v fDenyTSConnections /t REG_DWORD /d 1 /f
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 2. Insecure guest SMB logons off
reg.exe add "HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters" /v AllowInsecureGuestAuth /t REG_DWORD /d 0 /f
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 3. Firewall on, inbound blocked, remote access groups off
netsh.exe advfirewall set allprofiles state on
echo [p2p] exit code %ERRORLEVEL%
netsh.exe advfirewall set allprofiles firewallpolicy blockinbound,allowoutbound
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

echo [p2p] 4. Marker
echo P2P-AI Windows VM prepared %DATE% %TIME%> "C:\OEM\p2p-prepared.txt"
echo [p2p] exit code %ERRORLEVEL%

echo [p2p] 5. Shutdown in 30 seconds; this ends the prepare step
shutdown.exe /s /t 30 /c "P2P-AI: the Windows VM is prepared"
echo [p2p] exit code %ERRORLEVEL%

endlocal
exit /b 0
