# Workspace directory migration

The workspace directory label includes lexical HOME initials and may use a
visible alias. Each `workspace.json` retains its canonical HOME-relative root.
Lock and launch receipt keys and native role and route evidence retain their
meanings.

Before any separately authorized migration, stop all writers for the affected
store and account for pending requests, approval waiters, and interrupted
transactions. Do not move a running workspace. Where pending cross-session
routing still depends on an old session name, settle that traffic before any
session rename or arrange a verified handoff. Renaming a directory cannot
rebind a native session. Keep unresolved requests and their exact identifiers.

1. Take a verified backup of the old state and any matching resurrect snapshot
   and role trailer. Inventory real private directories and each
   `workspace.json`, and verify canonical roots, ownership and permissions.
   Some old readable names are relative symlinks to the older real directory.
   Verify those links against the same identity and inventory the real tree
   once. Stop on stale links, missing records or conflicting roots.
2. Compute destinations under the selected user's lexical HOME and check
   their uniqueness on the target filesystem, including case equivalence.
   Stop if any unrelated or unverified destination exists.
3. Work on a private offline copy. Place each verified real tree at its
   computed name in the copy. Set its `workspace.json` version to 2 and its
   name to match the new directory. Preserve its canonical root. Keep the
   existing lock and launch receipt paths and the retained records verbatim.
   Exclude superseded naming symlinks from the candidate store. Preserve the
   original tree and links as rollback evidence.
4. Compare relative filenames, hashes, and permissions across each old and new
   workspace, except for the planned identity version and name fields. Confirm
   exact archived, unread, claimed and failed message IDs, draft and recovery
   intents, approval decision references, receipts, runtime bindings, and
   external provenance and routes. In an isolated instance, verify that the new
   paths open the intended store, an exact pending claim remains pending, a
   consumed claim stays consumed, and an ID or route mismatch fails closed.
5. For a paired tmux name change, generate a matching resurrect snapshot and
   role trailer from the verified new layout. Verify the session name, window
   and pane indices, and physical working directory before restoring roles.
   Preserve the unmodified old pair for rollback. Keep historical task and
   message records as written, and transfer active task assignments or routes
   through their normal handoff procedures.
6. Before a real cutover, obtain separate authorization for the exact
   accounts, directories, affected routes, waiters and rollback. Keep the
   original store and snapshot pair quiescent and restorable until explicitly
   cleared. Stop and restore that pair if identity, counts, or routing diverge.

The repository tests use temporary fixtures for the directory cutover and
isolated tmux servers for resurrect and role matching.
