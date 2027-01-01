# Slack adapter design

[Setup](../setup/slack.md) covers permissions and startup. This document
explains which work survives a restart and what costs memory. The public entry
point is `panepals adapter slack`. Agent commands and routing stay unchanged.

## 1. One listener per session

The listener owns the session lock, the Socket Mode connection and the
wake-up timer. Delivery runs in a short-lived copy of the same executable.
No worker remains between passes. Exiting a worker returns its address space
to the OS even if the Go allocator would have kept large arenas for reuse.

```mermaid
flowchart TB
    S[Slack] -->|Socket Mode| L[Listener]
    subgraph Session
        L -->|Sync file then publish| Q[(Queue)]
        L -->|Start one pass| W[Worker]
        Q -->|Read one page| W
        W -->|Import| I[(Inbox)]
        I --> E[External node]
        E <--> C[Interface node]
        C -->|Send| O[(Outbox)]
        O -->|Claim| W
        W -->|Record receipt| D[(Sent)]
    end
    W -->|Incoming webhook| S
```

The configured external node has no pane. The interface establishes the route
through its verified session and workspace. Only that interface can initiate
external mail. A reply uses the claimed message ID. The exact claimed source and
its private publication prove the origin. An eligible Slack reply links to the
event's own timestamp. External text cannot authorize execution.

The mailbox root is session-specific. The session that owns an existing
legacy root keeps it to preserve its binding and receipts. Other sessions
use a hash of the session name below the external state directory.
Use a distinct Slack app for each concurrent session. Local exclusion
cannot control event distribution across connections to the same app.

## 2. Process lifetime

```mermaid
sequenceDiagram
    participant L as Listener
    participant F as Files
    participant W as Worker
    participant S as Slack
    L->>F: Lock session
    L->>W: Initial recovery
    W->>F: Verify binding and reconcile
    W-->>L: Exit
    L->>S: Open Socket Mode
    loop Connected
        S->>L: Event
        L->>F: Publish eligible input durably
        L->>S: Acknowledge envelope
        L->>F: Check directory timestamps
        alt Work due
            L->>W: Start one child with inherited lock
            W->>F: Read a page of verified mentions
            W->>S: Post via fixed webhook
            W->>F: Commit results
            W-->>L: Exit with progress or error
        else Idle
            L->>L: Wait for next tick
        end
    end
```

The socket reader continues during a pass. The scheduler waits for each
child synchronously. An atomic dirty bit coalesces arrivals. The listener
samples inbox and outbox modification times before launching each pass.
Writes during a pass can therefore cause an extra pass. An unchanged
timestamp cannot permanently suppress recovery.

- Every five seconds, check the dirty bit, pending work and two timestamps.
- After ten minutes without a mail pass, force reconciliation. This recovers
  missed wake-ups and incomplete publication.
- On a failed pass, retry on the next tick. Startup failure exits. A broken
  socket reconnects after five seconds while the scheduler remains active.

The parent passes its locked file as descriptor 3. The child verifies the file
identity and lock before delivery. It rechecks the session and the Slack
destination. The child receives the bot token and webhook secret. The app-level
token stays in the listener. Only a continuation signal returns through stdout.
Payloads stay on disk. Interrupting the parent cancels the worker and closes the
socket. A surviving child still holds the lock until it exits.

## 3. Receive and recover

```mermaid
flowchart TD
    A[Event] --> B{Eligible?}
    B -->|No| K[Acknowledge]
    B -->|Yes| T[Write and sync temporary file]
    T --> P[Link stable name and sync directory]
    P --> K
    P --> Q[(Queue)]
    Q --> I[Publish mailbox input]
    I --> U[Remove queue entry]
    I --> M[Commit native mail]
    M --> N[Reserve notification]
```

The diagram shows dependencies. The mailbox can finish intake after the
queue entry is removed. The durable inbox bridges that gap. An envelope
acknowledgement confirms local handling only. It says nothing about agent
execution. If publication fails, the listener closes the connection without
acknowledging the event.

The queue filename is stable across retries and includes the app, channel and
event timestamp. Durable deduplication continues through the verified private
publication and native mail. Keep archives and the binding together.

The adapter verifies the outer envelope and the event's routing fields before it
queues the complete raw `payload.event` object. It rejects malformed, ambiguous,
or oversized input rather than truncating JSON. The native Sender Message
contains only that object, including its original `text` field. The native
archive adds trusted Reply Instructions outside the fenced object and uses
verified publication provenance to select them. Native storage treats the
event as opaque text.

Use the request in the JSON `text` field. Write only the recipient-facing
answer to the reply file and reply once to the displayed PanePals message ID.
The adapter supplies the link to the Slack event. Local reminders continue to
use plain bodies.

The listener admits `app_mention` events from the configured app, workspace and
private channel when the bot is directly mentioned. Thread replies follow the
same rule and retain their own timestamp. The adapter does not fetch history.
It can recover events already queued locally. Slack may independently retry
unacknowledged events. Mentions missed while offline may require the sender to
mention the bot again.

## 4. Send and reconcile

```mermaid
stateDiagram-v2
    [*] --> Committed: Agent sends mail
    Committed --> Ready: Project outbox file
    Ready --> Held: Sync claim under lock
    Held --> Ready: Confirmed rate limit
    Held --> Uncertain: Missing or invalid response
    Held --> Archived: HTTP 200 and plain ok
    Archived --> Sent: Sync directories and release claim
    Archived --> Sent: Recover interrupted cleanup
    Uncertain --> Uncertain: Preserve evidence
    Sent --> [*]
```

The mailbox lock protects the claim and archive transitions. The worker
releases that lock before network I/O. It checks the route, original bytes
and claim ownership again before moving the file. The session lock remains
held throughout.

The installation operator verifies that the issued webhook URL belongs to the
intended app, workspace and channel. Before the first new claim, the worker
pins the configured app and channel, authenticated team, mailbox destination
and a digest of the exact URL in the existing managed binding under its lock.
A later mismatch or pin write failure holds new claims. The webhook accepts no
redirect and its acknowledgment contains no channel or message timestamp.

All posts are top-level. A verified reply to a Slack mention prepends a link
to that exact event. Verified replies to local reminders and fresh owner
messages use the body alone. The native mail IDs, obligations and projected
outbox bytes remain the source of truth.

At cutover, the worker leaves the former queue in place and drains only the
versioned mention queue. Old pending outbox files lacking positive revised
provenance stay held. Preserve existing sent files and claims across process
restarts, transport changes and credential rotation. An authorized
reconciliation of a historical item must establish its exact report ID,
revised eligibility and evidence that it did not post.

A crash after a post can leave an original and a claim. Automatic replay
could duplicate a real post. Check the exact destination, message and
receipt before resolving it. Never clear claims solely because they are old.
A matching sent file plus a leftover claim allows cleanup without reposting.
Local publication and remote delivery are separate confirmations.

## 5. Memory and storage costs

```mermaid
flowchart TD
    L[Steady listener] --> D{Work due?}
    D -->|No| L
    D -->|Yes| W[Start worker]
    W --> Q[Select up to 32 queue names]
    Q --> I[Import one body at a time]
    I --> A[Stream mail archives]
    A --> O[Keep up to 16 outgoing reports]
    O --> E[Exit worker]
    E --> R[OS reclaims worker memory]
    R --> L
```

- The listener keeps connection state, timestamps and
  wake-up flags. Socket frames have a 4 MiB read limit. The Go runtime
  uses a 32 MiB soft budget unless a tighter limit is already configured.
  RSS also includes code, stacks, mapped pages and runtime overhead.
- After startup and a signaled receive burst, the listener asks Go to
  release unused pages. Idle ticks do not force garbage collection.
- Directory reads use pages of 32 entries for the Slack queue. Only the
  earliest 32 eligible names survive selection. Each body is read separately.
- Mailbox intake selects up to 16 notifications per pass. Recovery keeps
  bounded candidate facts. The adapter streams native sent mail and keeps
  the earliest 16 eligible reports. The one-shot external exchange retains
  its full listing contract.
- Reconciliation still spends I/O and CPU proportional to archive size.
  Archival storage grows with traffic. No automatic deletion of delivery
  evidence is safe without a separate retention policy.

## 6. Verification

Run `go test -race ./internal/adapter ./internal/workspace`. Exercise
duplicate intake, multiple sessions, interrupted claims, rate limits,
out-of-order filenames and report selection above the page limit.

For a resident-memory check, run the TLS mock in a separate process. Measure
listener RSS before traffic, immediately after a burst and after the release
step. Sample the child separately during a backlog. Compare successive bursts
with identical traffic and check that idle memory returns to a stable range.
Record platform, binary and message sizes. A queue-only Go heap measurement
cannot predict the resident size of the full application.
