# Installed Skills

Install complete directories from `skills/` including references and scripts.
Replace old one-line discovery entries. Native clients and PanePals read the
same files. To update or uninstall a package, replace or remove its directory
using the original installer. The CLI embeds Help, so basic mail works without
a Skill installation. Run `panepals skill` to inspect the selected catalog.

The builtin team looks in ~/.agents/skills, ~/.claude/skills and
~/.codex/skills. Later roots win. Only install trusted packages. Builtin
defaults apply to installed packages. Explicitly configured and sender-requested
names must resolve. Install the full team set before using its specialist
workflows.

Each POP combines common_skills, the receiving role's role_skills and ordered
sender selections. First occurrence wins. A successful load suppresses the
same unchanged procedure on subsequent claims for 15 minutes by default.
Skipping does not extend that time. Set skill_reload_interval to 0s to load
on each claim. A changed package body or pane binding invalidates recent
loads. Replacing a model inside the same shell can be invisible to PanePals.
Only SKILL.md loads automatically. Consult references as needed.

Skill selections confer no permission. The archive remains the durable mail
record. Its path is presented after the loading steps, not access controlled.
Upgrade all readers before using --skill because older archive decoders
reject the added context field.

## 1. Package tiers

The [tier manifest](../skills/tiers.json) lists current membership.
Core packages cover messaging and records. Optional packages supply
specific review, implementation and operating procedures. Install complete
packages and let the selected team configuration determine which procedures
are requested.
