# Role routing

Check the caller's PanePals role before coordinating a review. Prefer the
read-only `panepals get-status` response's `self.node`. A `panepals pop`
response also names `self.node` if pop was already run; do not pop just to
inspect the role, because pop claims unread mail. A claimed mail names its
recipient too.

- `review-lead`, `review-peer` and a caller with no PanePals role coordinate
  native subagents, as the Skill describes.
- In a PanePals pane, if the role cannot be determined, do not launch native
  reviewers; report that as the blocker.
- Any other bound role does not launch native reviewers, however the review was
  requested: directly, through another Skill or by a command typed into the
  pane. It follows its role contract's review route. A `coordinator` sends the
  review brief to the local `review-lead`; otherwise it requests review through
  the verified parent interface; if neither can be reached, it reports the
  concrete blocker. Other bound roles, such as `builder`, return the review
  request to their coordinator instead of reviewing.
