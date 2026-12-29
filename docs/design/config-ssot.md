# Configuration source of truth

[Configuration Help](../../help/config.md) owns how commands select and load
configuration. A custom topology is a complete source, so a role or route does
not silently inherit an embedded value. Each caller selects one complete source.
Native execution revalidates that source during approval, and applicable
recipient checks read their own verified source.

Topology describes eligible roles and routes. Native endpoint evidence
establishes which peer can be reached. A matching label or a prose claim alone
grants no authority. See the
[file-first architecture](file-first-architecture.md) and
[runtime differences](agent-runtime-feature-differences.md).

[Previous design and configuration inventory](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/config-ssot.md)
records the historical explicit-selector contract.
