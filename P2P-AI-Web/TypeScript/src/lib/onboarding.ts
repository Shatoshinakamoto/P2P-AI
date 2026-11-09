// Guided onboarding (R-031): which first steps a signed-in user has done, for the Getting started page
// (src/app/app/welcome/page.tsx, GET /api/onboarding, docs/features/onboarding.md).
//
// Inputs: the authenticated user's id only. Output: one boolean per step, computed from the user's own rows.
// Trust boundary: none crossed; nothing from the request is used in a query.
// Security controls:
//   - Every query is scoped to the caller's user id and bound as a parameter (CWE-639, CWE-89).
//   - Only booleans leave this module: no ids, names, prompts, key prefixes or counts (data minimization,
//     NIST SP 800-53 AC-3 / SC-28 context, OWASP API3:2023 excessive data exposure).
//   - Read-only; no step can be marked done by the client.
import { get } from "@/lib/db";
import { mfaStatus } from "@/lib/mfa";

/** Step ids, in the order the page shows them. The page owns titles, help text and links. */
export type OnboardingStepId = "chat" | "project" | "apiKey" | "mfa" | "machine";

export type OnboardingStep = {
  id: OnboardingStepId;
  /** The user has done this step. */
  done: boolean;
  /** False when the server cannot offer the step (MFA without a data key); such a step is not counted. */
  available: boolean;
  /** Optional steps (contributing a machine) are shown but not counted in the progress. */
  optional: boolean;
};

export type OnboardingState = { steps: OnboardingStep[]; done: number; total: number };

const exists = (sql: string, ...args: string[]) => !!get(sql, ...args);

/**
 * Compute the onboarding state for one user.
 *
 * @param userId the authenticated caller (precondition: authed() has run; never a value from the request body).
 * @returns the steps with their done/available/optional flags, plus how many of the counted steps are done.
 *
 * Steps:
 *  - chat:    any conversation in the web chat, or any usage event (a call to the compatible APIs).
 *  - project: a project with non-empty instructions (R-030: the instructions are what makes a project useful).
 *  - apiKey:  a web API key that is not revoked.
 *  - mfa:     two-factor sign-in turned on; unavailable without WEB_DATA_KEY.
 *  - machine: a real (not simulated) machine enrolled by this user; optional.
 */
export function onboardingState(userId: string): OnboardingState {
  // SECURITY: all queries are owner-scoped and parameterized (CWE-639, CWE-89).
  const chat = exists("SELECT 1 x FROM conversations WHERE user_id=? LIMIT 1", userId)
    || exists("SELECT 1 x FROM usage_events WHERE user_id=? LIMIT 1", userId);
  const project = exists("SELECT 1 x FROM projects WHERE owner_id=? AND length(trim(instructions)) > 0 LIMIT 1", userId);
  const apiKey = exists("SELECT 1 x FROM api_keys WHERE user_id=? AND revoked=0 LIMIT 1", userId);
  const machine = exists("SELECT 1 x FROM peers WHERE owner_id=? AND simulated=0 LIMIT 1", userId);
  const mfa = mfaStatus(userId);

  const steps: OnboardingStep[] = [
    { id: "chat", done: chat, available: true, optional: false },
    { id: "project", done: project, available: true, optional: false },
    { id: "apiKey", done: apiKey, available: true, optional: false },
    { id: "mfa", done: mfa.enabled, available: mfa.available || mfa.enabled, optional: false },
    { id: "machine", done: machine, available: true, optional: true },
  ];
  const counted = steps.filter((s) => s.available && !s.optional);
  return { steps, done: counted.filter((s) => s.done).length, total: counted.length };
}
