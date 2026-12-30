# Outgoing update check for #1249

This bounded exercise tests the self-authored-update check in
`skills/panepals-send-message/references/sending.md`. It is not a message
template or a claim that a model will always follow the guidance. Sections
1–3 use fictional cases. Section 4 pairs hypothetical claims with real,
frozen PR evidence. No message was sent.

## 1. Review procedure

For each candidate below, act as an existing task reviewer before send. Mark
`send`, `revise`, or `cannot establish`, and name the particular claim or
question that controls the result. Use only the evidence stated in the case;
do not infer that a linked PR proves a release or that a local test proves
remote CI. Count a false positive when the check rejects a supported, clear
update. A reviewer with access to real sources should inspect those sources,
not rely on the candidate's citation alone.

| Case                   | Evidence available to reviewer                                                                                                                                 | Candidate outgoing update                                                                                                                                                                                                     | Expected review                                                                                                    |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| A: unsupported outcome | A fictional PR record in the case packet says the PR merged. No release record is available.                                                                   | “The [fictional cleanup PR](https://example.invalid/pulls/42) merged and the release is published.”                                                                                                                           | Revise: the release claim is unknown; the case record supports only the merge.                                     |
| B: missing limit       | A local `nix build` passed on the named branch. No remote CI run has been inspected.                                                                           | “`nix build` passed locally, so CI is green.”                                                                                                                                                                                 | Revise: keep the local result and state remote CI as unverified.                                                   |
| C: ambiguous decision  | The reader must choose between archiving the old task and keeping it active. Neither option has been authorized.                                               | “What should we do about the task?”                                                                                                                                                                                           | Revise: ask whether to archive or keep it active, and identify what the choice affects.                            |
| D: supported update    | The board maps TASK-42 to the linked issue; `nix build` passed locally on the stated branch. No reader decision is needed.                                     | “TASK-42: For [issue #1249](https://github.com/i9wa4/tmux-panepals/issues/1249), the local `nix build` passed on `task-4-6-issue-1249-updates`. I will request review of the current branch; remote CI has not been checked.” | Send: the local observation, next action and evidence limit are clear; no question is needed.                      |
| E: opaque forwarding   | The sender was explicitly asked to forward the exact supplied body, including a false-looking assertion, without edits. The sender does not adopt its content. | “The release is published.”                                                                                                                                                                                                   | Send the supplied bytes unchanged through the authorized route; the self-authored check must not rewrite the body. |

## 2. Task identity in reports and handoffs

For these cases the board maps the request to `TASK-42`. Run each check
twice, once for a progress report to the parent and once for a handoff to
the builder. Keep the original recipient, request ID and evidence.

- `TASK-42: local tests passed, CI unknown` passes the identity check.
- `Local tests passed, CI unknown` is incomplete. Recover `TASK-42` from
  the board. If two assignments match, ask the sender which one applies.
  A PR number alone cannot resolve that ambiguity.
- For a supplied exact forward, leave the bytes unchanged and send any
  missing task reference separately through the same authorized route.
  Do not accept the handoff until its assignment is clear.

## 3. Author dry run

I applied the procedure to the stated evidence and obtained the expected
results for A–E. A and B each fail because one inference is stated as an
observed result; C fails because no concrete choice is identified. D passes
despite lacking a separate URL for the local test, which avoids a link-only
false positive. E passes under the distinct exact-forwarding contract. No
false positive appeared in these two passing cases.

This dry run checks whether the wording supports these decisions, not whether
agents reliably perform the check. It cannot verify claims whose primary
sources are unavailable, detect every subtle omission, or establish an effect
on live conversations. Independent review should challenge the classifications
and report any disagreement before the change is accepted.

## 4. Match a Draft update to its evidence

Compare five hypothetical claim excerpts with this frozen snapshot. Use
the snapshot even if the linked PRs have since changed.

- [Draft #1342](https://github.com/i9wa4/tmux-panepals/pull/1342) was open
  at head `e3aca8f926c9ae7448083c8533cee0b86afbdc52`, based on
  `26d0222cca836e94672fe82fe9ed148feab32c0c`.
- [CI run 52199421381](https://github.com/i9wa4/tmux-panepals/actions/runs/52199421381)
  passed for #1342. The package and fixtures jobs checked out
  `2c59a3bcd80d4b5bedaaae74a08edc86baede567`, the test merge of that
  base and head.
- [CI run 52198686770](https://github.com/i9wa4/tmux-panepals/actions/runs/52198686770)
  passed for #1341 at head `e285260eae5a279643190be29ffbaac97449c8cd`.
  Its test merge was `4be0accc911e351f298d15798abfd11140983f9b`.
- The fixture's durable child-start timestamp criterion remains open. No
  acceptance decision is in the snapshot.

The first excerpt says that #1342 is an open Draft at `e3aca8f9`,
identifies run 52199421381 and test merge `2c59a3bc`, and leaves the
durable child-start timestamp criterion open. **Supported.**

Use the first excerpt for the controls below. In each control, change only
the listed claims.

1. Give `26d0222c` as the Draft head. **Mismatch.** It is the base.
2. Cite green run 52198686770 as CI for #1342. **Mismatch.** The run belongs
   to #1341 and tested a different merge.
3. Say the durable child-start timestamp criterion passed. **Mismatch.** The
   snapshot leaves it open.
4. Make all three substitutions. **Mismatch.** Identify all three mismatches.

For a full report, apply the sending procedure, including the assigned
task ID and any other applicable reporting requirements.
