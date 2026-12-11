# Record repair authority in the lab console

Open the local console with `make local-open` after starting the owned lab.
On the HOTL tab, select the Deployment and review its independent observation.
Choose the expiry and use limit. Use a limit of one for a single repair or a
bounded higher count for repeated repairs. Enable rollback only to authorize
restoration of the current healthy Pod template if a later rollout fails.

Select **Review & grant mandate**, check the target and limits, then confirm to record
the mandate. Closing the review before confirmation leaves authority unchanged.
The detector evaluates eligible workloads under active mandates. The
`lab-hotl` agent reports through its read-only inspection tool, and **Start
periodic checks** schedules reports. **Revoke & stop** revokes active repair
authority and suspends scheduling.

The old `lab-permissions` agent is retired. Existing private dialogue traces
can still be checked with
`make verify-permission-evidence SESSION=<session-uuid> CHOICE=One-time`.

Use `make single-use-drill` after a freshly verified single-use repair with at
least 100 seconds remaining to prove that a second injected fault stays
unrepaired for more than a full interval. The drill leaves that disposable
fault in place.
