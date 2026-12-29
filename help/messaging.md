# Messaging syntax

New request:

Save the exact body in an allowed file. See `panepals help send`.

```sh
panepals send --to builder --body-file /tmp/panepals-message.md
```

Reply to an original reply-required request after POP and a full archive read:

```sh
panepals send --to <actual-POP-request-id> --body-file /tmp/panepals-message.md
```

An exact reply derives its return route and creates no new obligation. An
ordinary reply's ID cannot be a reply target; continue with a fresh request to
a configured role. See help send for combined replies, output and
notification semantics.
