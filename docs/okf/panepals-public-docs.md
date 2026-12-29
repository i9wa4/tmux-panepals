---
type: Reference
title: PanePals public documentation
description: Source map for PanePals operation, design decisions, and validation evidence.
generated:
  by: "codex/gpt-6"
  at: "2026-12-29T06:57:30Z"
sources:
  - id: guides
    title: Repository guides
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/README.md#4-guides-and-references
  - id: help-embed
    title: Help source embedding
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/embed.go
  - id: cli
    title: Command-line reference
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/cli-spec.md
  - id: config
    title: Configuration reference
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/config.md
  - id: messaging
    title: Messaging reference
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/messaging.md
  - id: direction
    title: Project direction
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/project-direction.md
  - id: result-guidance
    title: Result guidance rationale
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/1007-result-guidance.md
  - id: local-time
    title: Local time display policy
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/1111-local-time-display-policy.md
  - id: route-procedure
    title: Role review route procedure
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/1106-role-review-route.md
  - id: acceptance-937
    title: Issue 937 acceptance record
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/937-acceptance.md
  - id: capture-cost-937
    title: Issue 937 capture-cost data
    resource: https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/937-capture-cost.json
  - id: ci-1363
    title: PR 1363 post-merge CI
    resource: https://github.com/i9wa4/tmux-panepals/actions/runs/52451233242
  - id: codeql-1363
    title: PR 1363 post-merge CodeQL
    resource: https://github.com/i9wa4/tmux-panepals/actions/runs/52451232658
---

This reference maps the public documents used to operate and maintain PanePals.
Its sources point to specific revisions and recorded validation runs.

## 1. Operation

Start with the repository guides.[^guides] The CLI embeds the Help files, which
define the command, configuration, and messaging contracts for that
build.[^help-embed][^cli][^config][^messaging] Use the Help shipped with the
version you operate.

## 2. Design

Project direction records the product constraints.[^direction] The result
guidance and local time records explain their respective
decisions.[^result-guidance][^local-time]

## 3. Validation

The role review route describes a procedure and its expected
outcomes.[^route-procedure] The issue 937 acceptance record and capture-cost
data describe the behavior observed during that audit. Use them within their
original scope. Later status behavior supersedes the old cadence and latency
findings.[^acceptance-937][^capture-cost-937]

The CI and CodeQL runs record the protected result for PR 1363 at the pinned
revision.[^ci-1363][^codeql-1363] Check the runs for a newer revision before
using these results as evidence for it.

## 4. Maintenance

Update this map when Help ownership changes, a linked design decision is
superseded, or the bundle needs to cite evidence for a different revision.
Keep the source documents in their owning directories.

[^guides]: [Repository guides](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/README.md#4-guides-and-references)
[^help-embed]: [Help source embedding](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/embed.go)
[^cli]: [Command-line reference](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/cli-spec.md)
[^config]: [Configuration reference](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/config.md)
[^messaging]: [Messaging reference](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/help/messaging.md)
[^direction]: [Project direction](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/project-direction.md)
[^result-guidance]: [Result guidance rationale](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/1007-result-guidance.md)
[^local-time]: [Local time display policy](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/design/1111-local-time-display-policy.md)
[^route-procedure]: [Role review route procedure](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/1106-role-review-route.md)
[^acceptance-937]: [Issue 937 acceptance record](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/937-acceptance.md)
[^capture-cost-937]: [Issue 937 capture-cost data](https://github.com/i9wa4/tmux-panepals/blob/8e6bd2b12bb048365d1d9f2b4f3b9776076bc0ff/docs/validation/937-capture-cost.json)
[^ci-1363]: [PR 1363 post-merge CI](https://github.com/i9wa4/tmux-panepals/actions/runs/52451233242)
[^codeql-1363]: [PR 1363 post-merge CodeQL](https://github.com/i9wa4/tmux-panepals/actions/runs/52451232658)
