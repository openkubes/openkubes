# Community testing

Help someone else repeat what you saw. You don’t need OKCQ, an exam or Slack. A careful report that you couldn’t reproduce a problem is useful too.

**No cases are open through this program yet.** You can report an ordinary bug now. A public test report never serves as a private qualification submission.

## Choose a test

Once cases are available, start in [OpenKubes issues](https://github.com/openkubes/openkubes/issues) and follow the link to the owning repository. Look for an open case marked **Ready for volunteers** by a maintainer. Check its ID, revision, exact release, expected time, cost and supported environment. If any of these are unclear, ask first. A bug report alone does not authorize a test.

Choose a documentation check if you have no cluster. For a practical check use only an isolated target you own and are authorized to use. Never use a shared or production system. Stop if the target changes, permission is unclear or a step could expose data.

## Report what happened

1. Read the expected result and cleanup instructions before starting.
2. Follow the approved steps in order. Record the first difference, even if later steps worked.
3. Restore the authorized environment and confirm any charges have stopped.
4. If you suspect a security issue, stop and withhold the report. Otherwise, post a sanitized result on the linked issue. Search for duplicates before opening another issue.

| Result | Meaning |
|---|---|
| PASS | You observed all expected results. |
| FAIL | You ran the check and an observation differed. |
| BLOCKED | A missing prerequisite or safety concern prevented assessment. |
| NOT TESTED | You did not attempt the check. Explain why. |

## Copy this test case

Use one case per behavior. Keep the ID when revising a case and increase its revision when requirements change.

- ID and revision, component and release, owner and related issue or guide
- Objective and supported environment, prerequisites, estimated time and cost
- Authorized target, boundaries, stop conditions and cleanup
- Numbered steps and expected observations for each
- Actual observations, result, limitations and sanitized public references
- Cleanup outcome and any remaining action

Remove names, addresses, tokens, credentials, private configuration and identifying screenshots. Never share a kubeconfig or private qualification material. For a suspected security issue, stop. Use only a verified private reporting route from the owning project. If none is confirmed, ask where to report privately without revealing details.

## What happens next?

A second volunteer or maintainer repeats the same revision independently. Maintainers compare results, route unclear instructions to the documentation owner and product defects to the component owner. They link the fix and retest, or explain why they cannot reproduce or will close the issue. A single PASS describes one run.

[Community](index.md) · [Contributor roles](contributors.md)
