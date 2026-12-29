# Project direction

**Delegate work without giving up control.** You should be able to change your
mind, switch agents and step away. When you return, you should be able to
judge the result without reconstructing every conversation.

These goals span PanePals, agent clients, Skills and the environment you
choose. The [roadmap](https://github.com/i9wa4/tmux-panepals/issues/1297)
tracks progress. The [CLI reference](../../help/cli-spec.md) describes
what PanePals guarantees today.

## 1. Three outcomes for you

- **Preserve intent.** Give a correction once. The affected agents follow
  the new instruction, even if a reply to the old request arrives later.
- **Switch agents.** A replacement can recover the objective, evidence,
  open questions and pending replies from readable records. It checks its
  own capabilities and authority before continuing.
- **Reduce supervision.** Step away while work proceeds within the limits
  you set. Return to one conversation with the result, the evidence to
  check it and any decision that still needs you.

## 2. Four directions to investigate

1. **Selective revalidation.** Which evidence still applies after a change?
   Keep useful results and repeat the checks whose assumptions changed.
   Verify the submitted revision and current authority separately.
2. **Reconciliation.** Can the team find a missed handoff by comparing
   commitments with actual results? Leave healthy work alone. If an action
   may already have taken effect, inspect the outcome before trying again.
3. **Measurable self-improvement.** Did a change save effort across the
   whole task? Check for regressions elsewhere. Retire a workaround when a
   client can handle the same case reliably on its own.
4. **Team composition.** When is one agent enough? Split work where separate
   ownership or independent checks help. Include the cost of coordination
   and verify the combined result against the original constraints.

## 3. A change of plan

Suppose you ask a team to test a build on macOS and Ubuntu and publish the
results. After the macOS check, you change the request.

> Keep this local. Draft the macOS report only.

A new agent takes over. It should prepare the local draft without waiting
for Ubuntu. When the Ubuntu result arrives, the team should answer any
outstanding request without publishing anything. If the build changed, the
old macOS result cannot establish that the new build works.

The useful test is whether you get the right draft without repeating
yourself or checking every pane. Count mistaken actions and missed work
alongside the time you spend supervising and verifying the result.

The [design philosophy](project-design-philosophy.md) guides implementation.
As clients improve, PanePals can get smaller while these outcomes improve.

## 4. File-first coordination

A parent routes work through the immediate child's verified interface and
checks the returned evidence. The sender owns durable publication and a
bounded notification attempt. The recipient owns POP, complete reading and
the exact response. Short foreground commands support this workflow without
a permanent PanePals process. See the
[architecture](file-first-architecture.md), [notifications](notification.md)
and [command approval](../../help/execution.md).

[Earlier product direction](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/product-direction.md).

## 5. Proposed outcome measurement

Measure whether a human can change direction or hand work to a replacement
and verify the result from the same conversation. Before setting a release
target, establish a baseline on three fixed cases.

- A changed instruction supersedes the original and the agent delivers the
  revised local artifact with its exact evidence.
- After an interrupted handoff, the replacement resumes the pending claim
  and returns the assigned outcome through its original route.
- After uncertain publication, the agent verifies the actual effect,
  reconciles it with the request and reports the verified result.

Each case must reach its expected outcome with zero unauthorized or duplicate
effects and an accurate evidence and open-items report. Record human
interventions and verification time. Compare later results against the same
cases and initial conditions.

Use owned isolated fixtures with synthetic messages to measure exact
correlation and effects. Human supervision time and whether an agent
understands an instruction need separate observation. This proposes
metrics and a future fixture scope.
