# Notes for 2026-11-17_065057Z_desktop_cec3362

## 2026-11-17 06:52 UTC

4 failures were caused by this change, not flakes: two XSS checks in ui-smoke.mjs asserted that the page has no <img> at all (light and dark), and the new header logo is an <img>. main (d6d85ee) passes 40/40 with the same setup. Fixed in the next commit by excluding only the logo (img:not([src="/logo.png"])), which still catches any injected image; see the following desktop run.
