# Outgoing update check for #1249

This bounded exercise tests the self-authored-update check in
`skills/panepals-send-message/references/sending.md`. It is not a message
template or a claim that a model will always follow the guidance. The examples
are fictional and no message was sent.

## 1. Review procedure

For each candidate below, act as an existing task reviewer before send. Mark
`send`, `revise`, or `cannot establish`, and name the particular claim or
question that controls the result. Use only the evidence stated in the case;
do not infer that a linked PR proves a release or that a local test proves
remote CI. Count a false positive when the check rejects a supported, clear
update. A reviewer with access to real sources should inspect those sources,
not rely on the candidate's citation alone.

| Case                   | Evidence available to reviewer                                                                                                                                 | Candidate outgoing update                                                                                                                                                                                            | Expected review                                                                                                    |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| A: unsupported outcome | The linked PR page establishes that the PR merged. No release record is available.                                                                             | “The [cleanup PR](https://github.com/i9wa4/tmux-panepals/pull/1255) merged and the release is published.”                                                                                                            | Revise: the release claim is unknown; the PR link supports only the merge.                                         |
| B: missing limit       | A local `nix build` passed on the named branch. No remote CI run has been inspected.                                                                           | “`nix build` passed locally, so CI is green.”                                                                                                                                                                        | Revise: keep the local result and state remote CI as unverified.                                                   |
| C: ambiguous decision  | The reader must choose between archiving the old task and keeping it active. Neither option has been authorized.                                               | “What should we do about the task?”                                                                                                                                                                                  | Revise: ask whether to archive or keep it active, and identify what the choice affects.                            |
| D: supported update    | The linked issue contains the reported requirement; `nix build` passed locally on the stated branch. No reader decision is needed.                             | “For [issue #1249](https://github.com/i9wa4/tmux-panepals/issues/1249), the local `nix build` passed on `task-4-6-issue-1249-updates`. I will request review of the current branch; remote CI has not been checked.” | Send: the local observation, next action and evidence limit are clear; no question is needed.                      |
| E: opaque forwarding   | The sender was explicitly asked to forward the exact supplied body, including a false-looking assertion, without edits. The sender does not adopt its content. | “The release is published.”                                                                                                                                                                                          | Send the supplied bytes unchanged through the authorized route; the self-authored check must not rewrite the body. |

## 2. Author dry run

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
