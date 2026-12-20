# Release & Deployment Inventory

[Inventory](inventory.json) is the versioned source of truth for OK CLI, the OKLab installer, Console, Observed State Producer, Helm charts, and OK VM. It starts with the audited release and Shared DEV history ahead of Console RC.47. The OpenKubes Confluence overview links the reviewed inventory revision and summarizes current status. Update the inventory first, then refresh the overview from it.

## Record each milestone

| Milestone | What to record | Who records it |
| --- | --- | --- |
| Merged | Exact source commit and its relationship to the default branch. For builds from a PR head, record both commits if their trees were verified equal. | Component maintainer |
| Published | Exact artifact and platform digests, version or tag, release URL and workflow evidence. Record the signature and registry lookup separately. | Release maintainer |
| Qualified | Result and test scope for the exact artifact or source tree. State which gates passed and which are still open. | Qualification owner |
| Deployed | Sanitized environment, workload, immutable image reference and revision. Keep both the former and replacement revisions when a rollout is superseded or rolled back. | Environment operator |
| Personally accepted | An explicit owner result, exact deployment or release references, acceptance scope and opaque evidence ID. Approval to start testing is `testing-approved`. | Acceptance owner |

For RC.47, add a release row once its source is fixed. Add the immutable artifact after publication and a deployment record after live readback. Add acceptance after the owner reports a result. The currently active Console and Producer records are the baseline for comparison.

## Update the inventory

1. Use the existing component version as the release ID. Keep the full commit and SHA-256 values. Compare incremental PRs with the preceding ancestor in the same tag stream. Explain untargeted or unverified history in the appropriate field.
2. Keep publication, qualification, deployment, and acceptance independent. For a new rollout, add the new revision and update only the former revision's status. A retained template alone does not establish a successful historical rollout. For a configuration-only change on an existing revision, add a `configurationChanges` record to the affected deployment and keep the release and image references.
3. Put dated personal receipts, private logs, machine paths, internal endpoints, credentials and other restricted details in Engineering Evidence. Refer to receipts by opaque IDs such as `ee-shared-dev-vm-inventory-20`. The public inventory records sanitized environment aliases and the minimum acceptance summary.
4. Keep historical artifacts and rows when a check is unresolved. `not-found` means a lookup found no matching manifest or signature at the recorded snapshot. `unverified` means the claim could not be established. `checksum-only` records integrity without an asserted signature. Update the finding if fresh evidence resolves it, with a reviewable commit.
5. Update `inventoryAsOf` when refreshing the snapshot, validate locally, and open a documentation PR. The Confluence overview links the merged file or a specific reviewed commit. It carries no editable release status or separate approval records.

## Verify Console observation warnings after rollout

Sign in through the configured Local and federated flows. For each, confirm the authentication method from the BFF session endpoint and inspect the authenticated Overview response's `meta.freshness` and `meta.warnings` alongside cluster readiness. Producer metadata alone does not include warnings added by the BFF after authorization and cluster projection. Recheck the affected Evidence route for its expected privacy notice. Use a disposable replay or the existing contract tests to confirm that genuine partial observations still emit `PARTIAL_DATA`. Keep sanitized response summaries in Engineering Evidence.

## Validate locally

Install the validator dependency in a scratch virtual environment. Run the command from this directory. The validator reads the inventory and schema locally and checks cross-references, unique IDs, deployment slots and image digests.

```sh
python3 -m venv "${TMPDIR:-/tmp}/openkubes-release-inventory-venv"
"${TMPDIR:-/tmp}/openkubes-release-inventory-venv/bin/python" -m pip install 'jsonschema[format]==4.25.1'
"${TMPDIR:-/tmp}/openkubes-release-inventory-venv/bin/python" validate.py
```
