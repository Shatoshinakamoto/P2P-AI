# TEST HARNESS ONLY (thread "Design idle-time network self-training", batch st5).
# Makes real Windows input for a bounded time: a relative mouse move of zero pixels every 3 seconds through
# SendInput (user32 mouse_event), so GetLastInputInfo sees fresh input without moving the pointer or clicking.
# SECURITY: no clicks, no keys, no pointer movement; stops by itself after -Seconds (at most 600).
param([int]$Seconds = 300)
$ErrorActionPreference = 'Stop'
if ($Seconds -lt 1 -or $Seconds -gt 600) { throw 'Seconds must be 1-600' }
Add-Type -Namespace St5 -Name Input -MemberDefinition '[DllImport("user32.dll")] public static extern void mouse_event(uint f, int dx, int dy, uint d, System.UIntPtr e);'
$end = (Get-Date).AddSeconds($Seconds)
while ((Get-Date) -lt $end) {
  [St5.Input]::mouse_event(0x0001, 0, 0, 0, [System.UIntPtr]::Zero)  # MOUSEEVENTF_MOVE, 0 px
  Start-Sleep -Seconds 3
}
