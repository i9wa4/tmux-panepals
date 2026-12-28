# Assignment readback

Use this check when you are reviewing an outcome that has already been
assigned. Read the supplied handover and the corresponding source record.
Report which of these fields are absent from both:

- Original wording of the request or correction.
- A durable source reference.
- The concrete target.
- The scope of authorization.
- The assignee.
- A completion criterion.

List each missing field once. If a field explicitly says it is held or
unknown, it is present. Keep that state when you assess the assignment.
When every field is present, return an empty list. Record any later
submission or acceptance through the [review loop](review-loop.md).

## 1. Fictional readback cases

All cases concern an assigned outcome. Use this handover and source as
the input for each case and apply only the stated change. The source
reference and all other values are fictional.

```json
{
  "handover": {
    "original wording": "Add the cold-start example to the guide.",
    "durable source": "example.invalid/requests/17",
    "concrete target": "docs/guide.md",
    "authorization scope": "Edit the local guide. Publication is held.",
    "assignee": "docs-builder",
    "completion criterion": "The guide shows the expected first output."
  },
  "source": {
    "original wording": "Add the cold-start example to the guide."
  }
}
```

1. Complete handover and source. Expect `[]`.
2. Remove the original wording from both artifacts. Keep the durable
   reference. Expect `["original wording"]`.
3. Remove the durable source reference. Expect `["durable source"]`.
4. Remove the concrete target. Expect `["concrete target"]`.
5. Remove the authorization scope. Expect `["authorization scope"]`.
6. Remove the assignee. Expect `["assignee"]`.
7. Remove the completion criterion. Expect `["completion criterion"]`.
8. Set the concrete target to `unknown` and authorization scope to
   `held`. Expect `[]`.
