# dk14 window check on the PC, 2026-11-17 (about 02:22Z to 02:27Z, Pheonix on a break)

App: D:\p2p-ai-ci\dk14\target\release\p2p-desktop.exe (commit d7f1d7f9). Setup folder: the dk7 test copy of
deploy/volunteer (Gateway role) with compose.yml patched to load gateway-settings.env exactly like the repository's
compose.yml. Its gateway image was rebuilt from d7f1d7f9's Go source in the dk14 build (gw-build-exit 0).
Typed key by key; no clipboard used.

Earlier the same session with dk13 (c226d6f2), before the fix:
- Start: exit code 0, gateway healthy. PASS
- Agent runs page: "Agent runs are off" (agent runs are off on this gateway). PASS (off state)
- Gateway settings, Save IP_RATE_RPS=30: refused with "GATEWAY_ADMIN_KEY is required and must be at least 16
  characters"; nothing written. FINDING: the validate route judged the proposal alone. Fixed in d7f1d7f9 (overlay).

dk14 (d7f1d7f9), after the fix:
1. Open the folder, Start: gateway container recreated with the new image, healthy, exit code 0. PASS
2. Save IP_RATE_RPS=30: "These settings pass the gateway's rules" and "Saved to this setup. Press Start on Home to
   apply it."; Saved in this setup lists GATEWAY_IP_RATE_RPS 30. PASS
3. Save P2P_ONLY=false: refused, "compose.yml already sets one of these settings, so it cannot be saved here (see
   Setup)"; the saved list unchanged. PASS
4. Start again, then docker inspect of the running gateway (only these two names written, dk14-env.txt):
   GATEWAY_IP_RATE_RPS=30 and GATEWAY_P2P_ONLY=true, health healthy. PASS
5. Remove on the saved row: the removal passed the check and was saved; "Nothing saved yet". PASS
   (The gateway keeps 30 until the next Start; not restarted again.)

Saved file before Remove (comments plus one line): GATEWAY_IP_RATE_RPS=30.
Result: 5 of 5 with dk14; one finding with dk13, fixed.
