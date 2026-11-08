# Policies for a Public Network

Drafts written on 2026-11-08 for [MASTER-TODO.md](../MASTER-TODO.md) section 12 ("abuse policy, contributor consent and
incident response"). They go with the design in [../public-network.md](../public-network.md).

**These are templates, not legal advice.** An operator who runs a gateway for other people must adapt them to their
own setting, fill in the placeholders in angle brackets (for example `<abuse contact>`), and have them reviewed by
someone qualified in the law that applies to them before publishing. Never put real contact details, keys or hostnames
in this repository.

| Page | For whom | What it covers |
|---|---|---|
| [acceptable-use.md](acceptable-use.md) | everyone who sends requests or runs a node | what is not allowed, how abuse is reported and what happens |
| [contributor-terms.md](contributor-terms.md) | people who run a node for someone else's gateway | what the node does, what they agree to, what is recorded about them, how to stop |
| [incident-response.md](incident-response.md) | gateway operators | how to handle a leaked key, a bad node, abuse or a vulnerability report |

## How to change a policy

1. Change the page in a pull request and give the reason in the description.
2. Bump the version line at the top of the page (`Version: YYYY-MM-DD`).
3. For [contributor-terms.md](contributor-terms.md), contributors who accepted an older version must be asked to accept
   the new one before their nodes are approved again (the approval records the version, see that page).
4. Record the change in [../CHANGELOG.md](../CHANGELOG.md).
