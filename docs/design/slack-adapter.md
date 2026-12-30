# Slack adapter design

[Setup](../setup/slack.md) covers permissions and startup. This document explains
which work survives a restart and what costs memory. The public entry point
is `panepals adapter slack`. Agent commands and routing stay unchanged.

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
    W -->|History and posts| S
```

The configured external node has no pane. The interface establishes the
route through its verified session and workspace. Only that interface
can initiate external mail. A reply uses the claimed message ID. Its
source filename carries the channel and thread correlation. Only the
adapter interprets that filename. External text cannot authorize execution.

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
            W->>F: Read queue and checkpoint
            W->>S: Fetch due history or post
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
- About once a minute, allow a history pass. The checkpoint controls the
  actual API request and honors rate-limit delays.
- After ten minutes without a mail pass, force reconciliation. This recovers
  missed wake-ups and incomplete publication.
- On a failed pass, retry on the next tick. Startup failure exits. A broken
  socket reconnects after five seconds while the scheduler remains active.

The parent passes its locked file as descriptor 3. The child verifies the
file identity and lock before delivery. It rechecks the session and the
Slack destination. The child receives the bot token. The app token
stays out of its environment. Only a continuation signal returns
through stdout. Payloads stay on disk. Interrupting the parent cancels the
worker and closes the socket. A surviving child still holds the lock
until it exits.

## 3. Receive and recover

```mermaid
flowchart TD
    A[Event] --> B{Eligible?}
    B -->|No| K[Acknowledge]
    B -->|Yes| T[Write and sync temporary file]
    T --> P[Link stable name and sync directory]
    P --> K
    P --> Q[(Queue)]
    H[History page] --> F[(Backfill)]
    F -->|Last page received| Q
    Q --> I[Publish mailbox input]
    I --> R[Save recent receipt if applicable]
    R --> U[Remove queue entry]
    I --> M[Commit native mail]
    M --> N[Reserve notification]
```

The diagram shows dependencies. The mailbox can finish intake after the
queue entry is removed. The durable inbox bridges that gap. An envelope
acknowledgement confirms local handling only. It says nothing about agent
execution. If publication fails, the listener closes the connection without
acknowledging the event.

The queue filename is stable across retries. A repeat can encounter the
same file in the queue, inbox or read archive. Clearing the recent receipt
cache only costs an extra lookup. The durable mailbox identity prevents
a second delivery. Keep archives and the binding together.

The bot subscribes to `message.groups`. Only the configured workspace
and private channel feed this queue. No mention is required. History
recovers eligible top-level posts. Thread replies missed during a
disconnect cannot be recovered by that scan. Personal conversations
and mentions in other channels stay outside the adapter.

## 4. Send and reconcile

```mermaid
stateDiagram-v2
    [*] --> Committed: Agent sends mail
    Committed --> Ready: Project outbox file
    Ready --> Held: Sync claim under lock
    Held --> Ready: Confirmed rate limit
    Held --> Uncertain: Missing or invalid response
    Held --> Archived: Matching success response
    Archived --> Sent: Sync directories and release claim
    Archived --> Sent: Recover interrupted cleanup
    Uncertain --> Uncertain: Preserve evidence
    Sent --> [*]
```

The mailbox lock protects the claim and archive transitions. The worker
releases that lock before network I/O. It checks the route, original bytes
and claim ownership again before moving the file. The session lock remains
held throughout.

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
- History requests ask for 32 posts and decode at most 4 MiB per response.
  Backfill files wait on disk. The recent timestamp cache clears at 256
  entries. Durable duplicate checks still apply after eviction.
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

For a resident-memory check, run the TLS mock in a separate process.
Measure listener RSS before traffic, immediately after a burst and after
the release step. Sample the child separately during a backlog. Compare
successive bursts with identical traffic and check that idle memory
returns to a stable range. Record platform, binary and message sizes.
A queue-only Go heap measurement
cannot predict the resident size of the full application.
