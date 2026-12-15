# dotloom - Transactional dotfile management with atomic deployments, version control, and rollbacks

## Sync and apply

Run `dotloom sync` after adding, editing, or removing packages. Sync commits
`dotfiles.toml`, its managed files, and previously managed file deletions.
Unrelated staged and unstaged changes are not committed. Configure your Git
author name and email before syncing.

Sync atomically records the commit in `commit_history.toml` and leaves the
system configuration untouched. Repeating sync with the same commit does
not add a history entry.

Run `dotloom apply` to deploy the latest pin. Apply reads both the manifest
and its files from that commit, even if HEAD or the working tree has changed.
System symlinks resolve through a shared pointer to a read-only snapshot.
The snapshot contains its own copy of the pin history, so its last entry
identifies the active commit even when a newer pin is pending.

Original regular target files are backed up before replacement and restored
when their mapping is removed. Directories and unrelated symlinks are refused.
Snapshots and backups are retained in the repository's Git metadata directory.

Existing managed links switch atomically through the shared pointer. Installing
new links and removing old ones at unrelated system paths cannot be globally
atomic. Apply checks targets before deployment and rolls back ordinary failures.
If apply fails, the pin remains available. Fix the conflict and retry
`dotloom apply` without syncing again.
Read-only snapshots prevent accidental edits, not deliberate permission changes.

## Storage and recovery

Dotloom requires Git on PATH and a Unix filesystem with advisory locks,
symlinks and hard links. Mutating commands take an exclusive lock on the
repository directory. The OS releases it when the process exits.

Under `.git/dotloom`, `objects/` caches read-only files by Git blob ID and
executable mode. Snapshots hard-link these objects, so changing permissions
and editing a snapshot directly can affect other snapshots. Edit the working
tree instead. New original files are retained under `backups/` and linked
into their snapshots. Existing snapshot backups remain usable.

Apply records staged replacements in `transaction.json` before changing
targets. After an interruption, rerun `dotloom apply`. It checks the current
pointer, rolls back an unfinished switch or finishes cleanup for a completed
one, then applies the latest pin. If a target has been replaced independently,
recovery can stop for manual inspection. Keep the journal and staging
directories intact until recovery completes.

Run `go test ./internal/deployment -bench Snapshot100 -benchmem` to measure
snapshot construction with empty and populated caches.
