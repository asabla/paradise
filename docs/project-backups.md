# Recover a project database and its checkpoint objects

Run `scripts/project-backup` on a trusted Linux operator host with PostgreSQL clients matching the database major version, Bash, GNU tar and coreutils, restic 0.20.0 and rclone 1.76.0. Use a read-capable backup login for the entire project database and a read-only S3 identity for the project's artifact bucket. Configure a named libpq service with `sslmode=verify-full` and an rclone S3 remote with verified HTTPS. Keep both configurations and credentials outside the repository. Provision a private encrypted scratch filesystem with room for the database dump and all referenced object bytes. Keep source objects available throughout the backup.

```sh
export PGSERVICEFILE=/run/secrets/postgres-services PGSERVICE=weather-backup
export RCLONE_CONFIG=/run/secrets/rclone.conf BACKUP_S3_REMOTE=weather-source
export RESTIC_REPOSITORY=s3:https://backup.example.net/weather-backups
export RESTIC_PASSWORD_FILE=/run/secrets/weather-backup-key
export BACKUP_SCRATCH=/mnt/encrypted/weather-staging
scripts/project-backup save weather >receipt.jsonl
jq -er 'select(.message_type=="summary")|.snapshot_id' receipt.jsonl
```

Initialize a separate restic repository per project. Escrow its key independently and restrict backup credentials from removing prior copies at the storage layer. Write the full snapshot ID, project, start and completion times to an operator-controlled recovery ledger only after the command exits successfully. The exported PostgreSQL snapshot fixes the database dump, project and bucket binding, database grants and object inventory to one point in time. Each referenced object must match the recorded size and SHA-256 digest before restic publishes the encrypted archive. An unreferenced upload has no checkpoint to restore.

## Drill and cutover

1. Select the full snapshot ID from the trusted ledger. Run `restic check --read-data`. Provision a replacement database in a fenced PostgreSQL instance and an empty bucket of the recorded name on the replacement S3 endpoint. Provision the same PostgreSQL role names, memberships, owners and database grants and the project's S3 grants. Keep application traffic fenced. Audit, routing and native framework tables within the selected database are included by pg_dump. Independently back up components that use a different database.
2. Select the replacement database service and S3 remote. Use a restore login authorized to recreate the archived objects and their original grants. Run `scripts/project-backup restore weather "$SNAPSHOT_ID"`. It compares target database grants, verifies the archive, uploads the objects, reads them back and restores PostgreSQL in a single transaction. On failure keep the destination fenced. Use another fresh replacement or have its owner review cleanup of that failed destination.
3. Read a known checkpoint as the project writer and compare its revision, request ID, payload and artifact bytes. Test database and bucket denial using a different project's credentials. Verify native framework rows with the compatible adapter version. Only switch the application's database and object endpoints together after these checks. Keep the prior endpoints fenced and available during the rollback window.
4. Record elapsed recovery time, the age of the recovered checkpoint, source and destination versions, and the access checks in the drill record. Run `scripts/test-artifact-store --backup` to exercise this procedure with PostgreSQL and independent S3 endpoints. The fixture also tests corrupt source bytes, incorrect destination grants, the wrong project and a repeated restore into a populated target.

## Scheduling and other state

The site owner sets the backup interval, retention window, recovery point objective and recovery time objective before enabling a production schedule. Record those four values and the responsible operator in the deployment configuration. Schedule `save` in the operator's scheduler, alert on missing or stale successful receipts, and periodically recover a retained snapshot. Use a separate retention identity and preview the site's `restic forget --dry-run` policy before approving expiry. A backup command never expires prior copies.

The logical project archive covers PostgreSQL and the immutable objects referenced by project checkpoints. Recover Kubernetes API state, including original object UIDs, using the cluster provider's supported datastore backup and matching encryption keys. Restore signed OCI digests, signing trust, project policies and identity configuration from their trusted sources before enabling reconciliation. Snapshot persistent sandbox volumes separately at an application checkpoint with writes quiesced. Restore the corresponding volume snapshot and verify ownership and known workspace bytes before resuming the session. A filesystem or sandbox process with no persisted checkpoint cannot be resumed from a project database dump. Each site must drill these additional recovery paths against its chosen datastore, storage class and backup policy.
