# Web app: public "Support the network" page

## Overview
`/support` is a public page (no sign-in) for people who might contribute compute. It explains what a machine needs,
how to join, what runs on a contributor's machine and how it is protected, other ways to help, and what the project is
made of. The landing page links to it. (Requirement R-036.)

## How it works
`src/app/support/page.tsx` is a server-rendered page:
* **What your machine needs**: one card per cluster from the cluster catalog (`clusters` table: name, minimum graphics
  memory and RAM, description). The landing page uses the same rows, so the numbers follow what an admin configures.
* **How to join** depends on the server mode:
  * Gateway mode (`GATEWAY_URL` set): install Docker, get four things from the operator (gateway node address, gateway
    id, public key file, enrollment token), fill in `deploy/peer-node/.env`, run `model-init` and `up`, wait for
    approval ([configuration/peer-node-compose.md](../configuration/peer-node-compose.md)).
  * Built-in mode: sign in, **Join the network**, run the one-time command, wait for approval.
* **What runs on your machine**: outbound HTTPS only, signed jobs, only the listed models, no tool or code execution,
  locked-down containers, CPU cap, and a privacy note (contributors' machines see the prompts they answer).
* **What the project is made of**: web app, gateways, nodes, Node Manager, distributed runtime.
* Optional operator contact: `SUPPORT_CONTACT` ([configuration/web-env.md](../configuration/web-env.md)) becomes a
  link where the page tells people to ask the operator.

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Reconnaissance by anonymous visitors | No counts, peer names, addresses, users or usage on the page (live totals stay behind sign-in) | CWE-200, OWASP API3:2023 |
| Script URL through the contact setting | `SUPPORT_CONTACT` must parse as `https:` or `mailto:` and be at most 300 characters; anything else shows no link | CWE-79, ASVS V5.1.4 |
| Tabnabbing through the contact link | `rel="noopener noreferrer"` | CWE-1022 |
| XSS | React escapes all text; no inline scripts; nonce CSP | CWE-79 |
| Over-promising safety | The page names the privacy limit (prompts are visible to the machine that answers them) | CISA Secure by Design (transparency) |

The protection claims on the page come from `deploy/peer-node/compose.yml` and the node docs. Update the page when
those controls change.

## How to use it
Optional: set `SUPPORT_CONTACT=https://example.org/contact` (or `mailto:ops@example.org`) on the web service. With
Compose: `WEB_SUPPORT_CONTACT` in `.env`.

## Dependencies
None added.

## Limitations and known risks
* The text about the node's protections is written by hand; it is not generated from the compose file.
* Gateway mode assumes the peer-node compose file; the Node Manager and installers have their own docs.

## Troubleshooting
| Symptom | Fix |
|---|---|
| No contact link | `SUPPORT_CONTACT` is unset, too long, or not `https:`/`mailto:` (an `http:` link is ignored on purpose). |
| Built-in steps shown on a gateway deployment | `GATEWAY_URL` is not set on the web service. |
