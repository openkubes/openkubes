# Repository instructions

- Reuse the canonical repository. Create persistent linked worktrees under the approved engineering workspace root using native Git worktree commands. Use temporary directories for disposable scratch data.
- Before retiring a completed worktree, verify that valuable source is recoverable, required evidence is retained in the approved evidence store, and active dependencies are clear.
- Coordinate shared Git-store changes with other agents and operators. Preserve unique source, credentials and operational state unless their deletion is explicitly authorized.
- For tests that mutate state, set a timeout, clean up the test-owned process tree and verify restoration against a recorded baseline.
- Keep personal machine paths, credentials and private infrastructure details out of publishable files.
- Obtain explicit human approval for merges, production changes and destructive operations.

## ok-shared development environment

ok-shared is shared DEV. Coordinate canonical Console changes with other agents. Within authorized DEV scope, agents can build, deploy, test and fix forward on the canonical Console. Temporary downtime and regressions are acceptable. Avoid separate preview environments, unnecessary approval gates and repeated qualification without a concrete reason. Use focused tests. DEV schema changes and fixture resets are allowed within the authorized scope. Keep credentials protected and keep changes inside DEV. Production and customer environments retain strict security, qualification and approval requirements.

## ok-shared development environment

ok-shared is shared DEV. Coordinate canonical Console changes with other agents. Within authorized DEV scope, agents can build, deploy, test and fix forward on the canonical Console. Temporary downtime and regressions are acceptable. Avoid separate preview environments, unnecessary approval gates and repeated qualification without a concrete reason. Use focused tests. DEV schema changes and fixture resets are allowed within the authorized scope. Keep credentials protected and keep changes inside DEV. Production and customer environments retain strict security, qualification and approval requirements.
