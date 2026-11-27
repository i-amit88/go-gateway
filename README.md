# go-gateway
go based gateway for agents and opencode

## Session persistence

Session metadata is stored in the JSON file configured by `SESSION_STORAGE_PATH`.
The default path is:

```text
data/sessions.json
```

The gateway loads saved sessions during startup. Creating or deleting a session
saves a new complete snapshot of the session map.

Persisted data includes:

- Session ID
- Session status
- Working directory
- Creation time
- Update time

The gateway does not persist running operating-system processes or command
output. After a restart, saved session metadata can be recovered, but any
previously running command must be started again.

If the storage file is missing, the gateway starts with no sessions. If the
file contains invalid JSON, startup fails with a corruption error so the
gateway does not silently discard session data.

Writes use a temporary file followed by a rename, so an interrupted write does
not replace the previous valid snapshot with a partially written file.
