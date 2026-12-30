# ADR-Platform-049 amendment · Default resource inventory

**Date:** 2026-12-25
**Superseded in part by:** [ADR-Platform-052 Unified Console Access Management](ADR-Platform-052-unified-console-access-management.md) (2026-12-30); see its "Supersedes in part" list.
**Status:** Accepted by founder decision ("Resource Explorer — Unified Inventory, Simplified Data Release and
Authorization", 2026-12-25). Amends ADR-Platform-049 §6. Supersedes the per-kind approvals of the Resource Explorer
Phases 2–5 proposal and the Outbound single-Deployment scope.

## Decision
1. **One default profile for every registered cluster.** The Producer publishes `openkubes.resource-inventory/v1`
   (12 standard kinds, closed field lists, bounded) on both connectivity methods, Outbound and Private mTLS Pull.
   No per-cluster allowlist, per-namespace Deployment list or per-kind approval is required.
2. **Never released:** Secret and ConfigMap objects, annotations, environment variables, command/args, volumes,
   probes, tokens, managed fields, event messages, Pod IPs. Both sides rebuild items from the same closed field
   list; the Console additionally runs its credential-pattern check and rejects oversize inventories.
3. **Authorization is unchanged and singular (R1).** Sessions holding `inventory.all` see the inventory of the
   clusters in their tenant scope. Restricted sessions see namespaced items only where the namespace is assigned and
   Kubernetes allows `list` on that resource there; only assigned namespaces; no nodes.
4. **Producer RBAC:** read-only get/list on exactly the 12 kinds, cluster-wide. No Secrets, ConfigMaps or writes.
5. **Preserved:** peer identity and tenant mapping, cluster-UID pinning, secure transport, freshness, fail-closed,
   size bounds, the ADR-046 namespace denylist for assignments.

## Consequences
- The Outbound receiver's single-Deployment check and the hard-coded Outbound scope are removed.
- `openkubes.workload-inventory/v1` stays accepted while released Producers are in the field.
- Further kinds or fields need an explicit data-release decision (ADR-049 §6).
