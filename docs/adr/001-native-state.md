# Native state owner

Bot, CLI and web sessions all need the same answer for an amount, actor and payout.

Maintain one Go state machine and a TypeScript observation client. Web-only state is limited to display, input selection and the authentication credential.

Duplicating transitions in TypeScript would allow a server and browser to disagree on accepted wagers. The chosen design requires a running native server and lets CLI and HTTP tests probe the same rules.

[Implementation and context](../ARCHITECTURE.md)
