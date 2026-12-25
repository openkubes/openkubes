# ADR-Platform-049: Console Add-ons — Static, First-Party Extension Contract

**Date:** 2026-12-24

**Status:** Accepted (amended 2026-12-25: [default resource inventory](ADR-Platform-049-amendment-default-inventory.md))

**Extends:** ADR-Platform-036

**Related:** ADR-Platform-021, ADR-Platform-037, ADR-Platform-038, ADR-Platform-046

## Context

ADR-Platform-036 anticipates capability-specific visual extensions of the Console. The first
candidate is a Resource Explorer that lists Kubernetes resources released by the Console BFF. Later
candidates include virtual machine inventory, a resource map and a cluster monitor.

An offline proof of concept evaluated how to build such extensions. It compared reusing the
extension model and table components of an external Kubernetes dashboard (Kite) with
Console-native alternatives. The PoC used the pinned Console shell, its BFF authorization
decisions and synthetic data only. It ran without live clusters and added no endpoints.

Phase 2 of the PoC compared two renderers behind the same static contract:

- **Hybrid (Kite-derived table and TanStack):** two added packages and about 67 kB of minified
  JavaScript (19 kB gzip) over the Console control.
- **Console-native table:** no added packages and about 16 kB minified (5 kB gzip).

Both passed the same cases: authorization denials, stale and partial observations, races, all
three themes, a 390 px layout and accessibility checks. The cost of adding a resource kind was the
same for both. The reuse came from the OpenKubes-owned descriptor contract, not from the external
table.

## Decision

1. **Static first-party Add-ons (Strategy E).**
   - Add-ons are compiled into the Console and listed in one static registry in the `ok-console`
     repository.
   - There is no dynamic plugin runtime, Module Federation, remote or third-party code loading,
     separate SDK repository, manifest format, marketplace or per-installation enablement.
2. **Console-native rendering (Strategy D).**
   - Add-ons render with Console components, design tokens and existing table markup.
   - Kite runtime code, its SDK and TanStack are not adopted.
3. **Terminology.** The product, code and documentation say **Add-ons**, not Plugins.
4. **OpenKubes owns the contract, not the components.** An Add-on declares:
   - an id, which is also its route `#/addons/<id>`;
   - a name and a description;
   - the BFF read permission that guards its data;
   - a page component, which the Console host gives the session-end callback.

   Resource descriptors and detail tabs extend this contract only when an Add-on needs them.
5. **Navigation.**
   - One permanent **Add-ons** entry in the primary sidebar opens a read-only catalog of the
     registered Add-ons.
   - The entry sits after the primary product pages and above administration entries and the
     account area.
6. **Authority stays server-side.**
   - The BFF authorizes every request (ADR-Platform-037, ADR-Platform-046).
   - The declared permission and navigation visibility are never an authorization boundary.
   - Add-ons read only data that existing BFF projections release to the session.
   - A 401 ends the Console session.
   - Add-ons embed no protected resource data in frontend bundles.
   - The default resource inventory (`openkubes.resource-inventory/v1`: nodes, namespaces, pods, deployments,
     replicasets, statefulsets, daemonsets, services, jobs, cronjobs, persistentvolumeclaims, events, with closed
     field lists that never carry Secret/ConfigMap objects, annotations, env, args, volumes or event messages) is
     released for every registered cluster, Outbound and Pull alike, without per-kind approval. Kubernetes RBAC (R1)
     decides what a restricted session sees ([amendment](ADR-Platform-049-amendment-default-inventory.md)).
   - Kinds or fields beyond that profile, and any Access Gateway write or exec permission, still need an explicit
     data-release decision.

## Alternatives considered

- **Dynamic plugin runtime (external SDK or Module Federation).** Rejected. It adds a code-loading
  and supply-chain surface, version coupling to a third-party runtime, and an authorization surface
  that the Console does not need for first-party features.
- **Hybrid renderer (Kite-derived table and TanStack).** Rejected. It showed no functional
  difference and no per-kind saving. It cost two packages, about 51 kB more minified JavaScript and
  about five times the renderer code.
- **Embedding an external dashboard.** Rejected. It would need its own API client, credentials and
  cluster access path outside the Console BFF and Access Gateway.

## Consequences

### Positive

- One small, typed contract that OpenKubes controls. Add-ons need no loader, lifecycle or
  configuration surface.
- Add-ons reuse Console sessions, BFF authorization, themes and accessibility behaviour unchanged.
- Each Add-on is reviewed and released with the Console. A new Add-on is reviewable code plus one
  registry entry.

### Costs and risks

- Adding or updating an Add-on requires a Console release. Third-party Add-ons are not supported.
- Add-ons are limited to data the BFF already releases. Wider Kubernetes coverage, such as custom
  resources or non-Deployment Pods, needs separate BFF and Gateway decisions.

## Re-evaluation triggers

- A concrete requirement for third-party or independently released Add-ons.
- A need to enable or disable Add-ons per installation or per tenant.
- An Add-on that cannot be built from data the BFF can release under existing authorization.
