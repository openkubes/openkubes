# Changelog

## Unreleased

- Supply canonical HOTL final JSON objects and consistent error guidance while
  retaining MCP error flags, exact source grounding and independent authority.

- Add a host-only paired operator console alongside the separate-origin native
  kagent UI: exact HITL approval/rejection/revocation, independent before/after
  checks and bounded HOTL grant/start/stop/fault/check controls.
- Keep executor keys on the host; enforce fixed Host/Origin, session expiry,
  HttpOnly Strict cookies, CSRF, strict typed commands and a private JSON-to-Make
  protocol. Cap UI repair grants at 600 seconds, two uses and a 60-second interval.
- Add authorization regression and semantic mutation checks for this host surface.
