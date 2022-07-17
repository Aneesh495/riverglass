# Atomic room persistence

A process can exit mid-write while another request holds an older table version.

Validate the version, apply the action to a candidate room and publish after the snapshot has been synced and renamed.

Overwriting the live file directly can leave an incomplete snapshot. Renaming costs a temporary copy and lets restart reject corrupted or unsupported history with a specific error.

[Implementation and context](../../internal/workbench/rooms.go)
