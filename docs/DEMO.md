# Demo

Level 2 of the [documentation index](README.md). Generating the synthetic demo, its languages, serving it on a server and working in it with an AI agent. What the demo contains, user by user, is [DEMO_SCRIPT.md](DEMO_SCRIPT.md).

## Generating the demo

A brand-new database can be filled with the synthetic public demo (GLD-079, fictional data only):
`scripts/demo_seed.sh -e .env_demo_small_fr` (settings copied from `.env_demo.sample`), then serve
it with `scripts/demo_seed.sh -s -e .env_demo_small_fr` — see
[docs/DEMO_SCRIPT.md](DEMO_SCRIPT.md) §7.

## Languages

The interface is available in French (`fr-CH`, default), German (`de-CH`) and English (`en`),
chosen from the language menu of the top bar; every message exists in the three languages
(`src/utils/__tests__/locales.test.ts` fails otherwise). The synthetic demo is generated in one of
the same languages: `scripts/demo_seed.sh … fr|en|de`, or `GOELAND_DEMO_LANG` in the demo settings
(`.env_demo.sample`, `deployments/systemd/seed.env.sample`). The cases and their links are the same in
every language; names and texts follow it (a German demo is « Gemeinde Goéland-sur-Lac »), and the
interface opens in the demo's language ([docs/DEMO_SCRIPT.md](DEMO_SCRIPT.md) §1).

## Running the demo on a Linux server (systemd)

`deployments/systemd/` serves the synthetic demo on one server from the release binary only: the
server as a systemd service (runtime role, demo mode) and a one-shot reset service, by hand or every
night, that recreates the demo database and runs `demo-seed` as the schema owner. Install and daily
use: [deployments/systemd/README.md](../deployments/systemd/README.md).

## Notifications in the demo

The demo users are notified like real ones (GLD-102): a task given to them, to a unit they dispatch (Chloé for Voirie and Éclairage public) or to
their small unit, a citizen's answer, and for the citizens a share or their filing; the bell of the app bar lists
them. The e-mails are optional and never leave the server: in demo mode it accepts only a relay on
the loopback interface, such as Mailpit ([deployments/systemd/README.md](../deployments/systemd/README.md)
« Notification e-mails »). A change older than an hour is never notified: the generated history,
dated in the past, does not flood anyone. Two demo users have subscriptions (GLD-111): Hugo
follows the new building permits and Emma the Chalet des Pins ([DEMO_SCRIPT.md](DEMO_SCRIPT.md) §3);
any visitor may follow a case (« Suivre ») or a type in « Mes abonnements », for the demo user only.

## Letter templates in the demo

Hugo is the template manager: his template answers the persons who report a tree, and its letter is
ready to be produced on the cedar's case ([DEMO_SCRIPT.md](DEMO_SCRIPT.md) §4.9). The letters come as
Word documents; the PDF appears only when `GOELAND_GOTENBERG_URL` is set. On a public demo any
visitor may be Hugo, so Gotenberg would open files sent by strangers: leave it unset there, or give
that Gotenberg no network and bounded memory ([PRODUCTION_READINESS.md](PRODUCTION_READINESS.md) §12).

## Working in the demo with an AI agent (MCP)

A demo served with `GOELAND_MCP_ENABLED=true` lets an AI agent work in it as one demo user, through
the Model Context Protocol, at `https://<demo-host>/mcp/<user>`: `<user>` is a key of the sign-in
list (`alice`, `bruno`, `chloe`, `david`, `emma`, `felix`, `hugo`, ...; their stories are in
[docs/DEMO_SCRIPT.md](DEMO_SCRIPT.md) §3-4). No authentication: the data is fictional.

- **claude.ai** (or Claude Desktop): Settings › Connectors › *Add custom connector*, with that URL.
- **Claude Code:** `claude mcp add --transport http goeland-bruno https://<demo-host>/mcp/bruno`.

The agent reads what that user may read (search, cases with their timeline, tasks, circulations and
links, documents, actors, things, "my tasks") and changes nothing by itself: it writes draft timeline
entries, marked « Rédigé par l'assistant », and proposes tasks, links and circulation answers. Sign in
as the same user in the application to validate the drafts and accept (possibly edited) or reject the
proposals: on the case page, or in the « Propositions de l'assistant » tab of the dashboard. Every
answer of the agent carries the link of the record in the application. For example, as `bruno`:
*"Summarize the case Villa Les Tilleuls and propose the tasks it still needs."* A demo regenerated
every night (`GOELAND_DEMO_RESET_AT`) erases what was written, and the agent is told so.
