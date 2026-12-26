# A2A vocabulary

This comparison uses the [A2A v1.1.0-rc vocabulary](https://github.com/a2aproject/A2A/tree/v1.1.0-rc).
PanePals does not implement an A2A server or its streaming protocol.

| A2A                                  | Closest local concept                                    |
| ------------------------------------ | -------------------------------------------------------- |
| `timeline`                           | Ordered mail and task changes                            |
| `generation`                         | A task revision identified by a Git commit               |
| `ifGenerationMatch`                  | Check the submitted revision before accepting it         |
| `reference_task_ids`                 | References to related tasks without implied dependencies |
| Terminal and nonterminal `TaskState` | Completed and outstanding work                           |

A Git commit has no numeric generation. Local review, return and acceptance
follow the [Backlog review loop](../../skills/backlog-md/references/review-loop.md).
