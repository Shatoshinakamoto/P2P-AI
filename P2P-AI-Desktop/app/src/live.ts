/**
 * live.ts -- Start and Stop with the live log (redesign R2), shared by the header buttons and the Setup page.
 *
 * Purpose: `docker compose up -d --wait` can take minutes on a first start while images download; the person now sees
 * Docker's lines as they come instead of a blank log until the end.
 * Trust boundary: lines come from Docker through Rust, masked and bounded there; they are shown as React text only
 * (CWE-79). The log keeps the newest LIVE_LINES lines (CWE-400).
 * Security: the action is one of two fixed words; Rust maps them to fixed arguments for our Compose project only
 * (CWE-78, NIST AC-6).
 * Dependencies: ipc.ts, model.ts (LiveLog), view.ts (runText), state.tsx (AppState).
 */
import * as ipc from "./ipc.ts";
import { LIVE_LINES, LiveLog } from "./model.ts";
import type { AppState } from "./state.tsx";
import { runText } from "./view.ts";

/**
 * Starts or stops this setup's containers and streams Docker's output into the shared live log.
 * @param app the app state (folder, log, message bar)
 * @param action "start" or "stop"
 * @param onLine called after each line, for example to keep the log box scrolled to the newest line
 * @returns true when Docker finished with exit code 0
 */
export async function liveCompose(app: AppState, action: "start" | "stop", onLine?: () => void): Promise<boolean> {
  app.setLog(action === "start"
    ? "Starting. The first start can take several minutes while images download."
    : "Stopping.");
  const live = new LiveLog(LIVE_LINES);
  const r = await ipc.compose(app.dir.trim(), action, (line) => {
    app.setLog(live.push(line));
    onLine?.();
  });
  if (!r.ok) { app.fail(r.error); return false; }
  app.setLog(runText(r.value));
  return r.value.code === 0;
}
