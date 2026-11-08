# Web app: Getting started page (guided onboarding)

## Overview
New accounts land on **Getting started** (`/app/welcome`) instead of an empty chat. It lists the first steps with a
link to each, and ticks them off as the user does them. Admins also see a short operator checklist for a new
deployment. The page stays in the navigation for later. (Requirement R-031.)

## How it works
| Step | Done when | Link |
|---|---|---|
| Ask the network something | The user has a web chat or any compatible-API call (`conversations` or `usage_events`) | Chat |
| Make a project with instructions | A project of theirs has non-blank instructions | Projects |
| Create an API key | A web API key of theirs is not revoked | API keys |
| Turn on two-factor sign-in | MFA is on. Not counted, and explained, when the server has no data key (`WEB_DATA_KEY`) | Security |
| Contribute a machine (optional) | A real (not simulated) machine enrolled by them. Shown but not counted | Support the network, Join the network |

* `GET /api/onboarding` (`src/lib/onboarding.ts`) returns `{steps: [{id, done, available, optional}], done, total}`.
* `src/app/app/welcome/page.tsx` holds the text and links; the server sends booleans only.
* After **Register**, the sign-in page goes to `/app/welcome`; a normal sign-in still goes to the chat.
* Admin checklist (fixed text): MFA for every admin then `MFA_REQUIRE_ADMIN=true`, user caps, approving machines,
  the gateway page, and the production checklist in `DEPLOYMENT.md`.

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Reading someone else's progress | The user id comes from the authenticated context only; every query is owner-scoped | CWE-639, OWASP API1:2023 |
| Leaking data through the API | Booleans only: no ids, names, instructions, key prefixes or counts | CWE-200, OWASP API3:2023 |
| Unauthenticated access | `authed()` like every user route (401 without a session or key) | ASVS V4.1.1 |
| XSS | React renders all text; links are fixed in-app paths; nonce CSP | CWE-79 |

## How to use it
Nothing to set up. Users open **Getting started** in the sidebar. Operators can point new users to `/app/welcome`.

## Dependencies
None added (`lucide-react` icons were already used).

## Limitations and known risks
* The steps are fixed in code; an operator cannot add their own.
* There is no "hide this page" setting; it is one sidebar entry.

## Troubleshooting
| Symptom | Fix |
|---|---|
| Two-factor step says it is not available | Set `WEB_DATA_KEY` (or `WEB_DATA_KEY_FILE`) and restart the web app. |
| A step stays open after doing it | Reload the page; the list is read when it opens. A revoked API key or blank instructions do not count. |
