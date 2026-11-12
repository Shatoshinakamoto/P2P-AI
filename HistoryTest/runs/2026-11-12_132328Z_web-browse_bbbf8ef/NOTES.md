# Notes for 2026-11-12_132328Z_web-browse_bbbf8ef

## 2026-11-12 13:25 UTC

This run is the one after the browser overlays got the default P2P_EGRESS_BLOCK_HOSTS list: Chromium's own calls to accounts.google.com, update.googleapis.com and connectivitycheck.gstatic.com now show in the proxy log as refused:host_blocked. Three 'http - refused:method_not_allowed' lines from Chromium remain; their cause is not known, and the proxy refused them. https pages could not be tested in the cloud because Chromium does not trust the cloud's intercepting CA (it answers unreachable, which shows TLS verification is on); a PC run without interception is still needed for an https page and a real off-site click.
