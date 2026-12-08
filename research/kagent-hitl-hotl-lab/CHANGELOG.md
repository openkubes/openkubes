# Changelog

## Unreleased

- Parallel HOTL mandates (2026-12-08): one mandate per Deployment, up to 10 at
  once; the console lists all active mandates with per-mandate revoke
  (`make mandate-revoke-one MANDATE_ID=...` on the CLI). Scheduled checks rotate
  across mandated Deployments, one model conversation per minute. Uncertain
  outcomes block only their Deployment. Demo workloads: `make demo-workloads`
  (3 HOTL-ready, 3 HITL baselines; also resets) and `make demo-break-hitl`.

- Productization (OK-236, 2026-12-08): back up the PoC on
  `backup/ok-236-poc-snapshot-2026-12-08`; fix the safety-test sandbox (missing
  `operations.sh`) and re-arm the no-op `primitive` executor mutation; add the
  [ADR audit](ADR-AUDIT.md) and the [productization workflow](PRODUCTIZATION-WORKFLOW.md).
- Correction: the console's repair-grant caps are 1 hour and 10 uses with a fixed
  60-second interval. The older entry further down that states 600 seconds and
  two uses describes an earlier version.

- Select HOTL deployments in `kagent-lab`, review the observed workload and
  issue mandates for up to one hour and ten uses. Repair one unhealthy Pod
  while preserving its healthy peers, with independent verification. Show
  ineligible workloads without blocking the console.

- Use one operator decision to record the exact HITL authorization and respond
  to the matching native kagent confirmation. Start the demo directly from the
  console. Keep six everyday commands in Make help.

- Show the target, before/after values and effect for HITL changes and the
  repair scope, conditions, observation and limits for HOTL mandates. Keep
  the authorization details collapsible. Show blocked HITL execution attempts
  and explain the required console-first approval order.

- Prepare explicit Sonnet 5.5 and snapshot-pinned GPT-5.4 mini API evaluation
  with the unchanged challenge/graders and preserved local references. Add a
  private key-file workflow, shared durable 15-USD token budget, native protocol
  provenance and offline semantic mutation checks. No cloud model result yet.

- Add complete local install/resume, readiness, console, regression, isolated
  admission evidence and guarded cleanup Make entry points, with a short
  installation/self-test guide. Preserve existing configuration and fixtures;
  never issue mandates or start automation during installation.

- Constrain terminal HOTL generation to one-field JSON, preserve raw model wire
  bytes, and add a stricter no-fence profile while retaining all historical grades.

- Supply canonical HOTL final JSON objects and consistent error guidance while
  retaining MCP error flags, exact source grounding and independent authority.

- Add a host-only paired operator console alongside the separate-origin native
  kagent UI: exact HITL approval/rejection/revocation, independent before/after
  checks and bounded HOTL grant/start/stop/fault/check controls.
- Keep executor keys on the host; enforce fixed Host/Origin, session expiry,
  HttpOnly Strict cookies, CSRF, strict typed commands and a private JSON-to-Make
  protocol. Cap UI repair grants at 600 seconds, two uses and a 60-second interval.
- Add authorization regression and semantic mutation checks for this host surface.
