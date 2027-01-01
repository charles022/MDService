# Storage and recovery on 7910

Run the examples from the reviewed MDService checkout. Commands beginning with `operations/as-service` switch to the locked service UID. Its home is `/var/lib/mdservice`. Do not use the company vault or its keys.

## Private commissioning

`make commission` installs `mdservice-commission.service` and `mdservice-commission.path` in the lingering service account. They run independently of the application target so its backup restart does not stop commissioning. Successful stages are recorded under `~/commission/RELEASE` in the service home. The pinned job stops on an active release mismatch, recovery, publication, enrollment, cleanup or attestation. It cannot update a deployment.

Use `make status` for the last stage and `make resume` to retry unfinished work. The operator can signal only this job through `/var/lib/mdservice-commission/request` and read a timestamped status. No sudoers rule is installed. To suspend unfinished commissioning before manual recovery, run `operations/as-service systemctl --user disable --now mdservice-commission.path mdservice-commission.service` after confirming no backup is running. To rearm the same installed job, enable those two units with `--now` instead. Keep the completion markers and the private data intact.

## What is protected

The current application tree lives under `/data/MDService/live/current`. Its single Btrfs subvolume holds PostgreSQL, Nextcloud's configuration and originals, membership and invitation state, Jellyfin configuration and indexing data, household credentials, hard links, the authorization journal, device registry and release identifier. Both live and local rollback trees are unencrypted. Redis, transcode caches, generated units, independent backup credentials, Cloudflare, TLS and SMTP setup files live outside the snapshot. A configured Nextcloud instance can contain SMTP credentials, so protect restored trees as carefully as the running service.

The storage guard counts live files and cache once per minute. Nextcloud reserves in-flight writes against the pooled quotas and disk headroom. The sum of assigned pools cannot exceed 1 TiB. The guard leaves room for an initial backup plus 128 GiB for changes. Rollback trees and staged restores consume that headroom. This is application admission control, with no filesystem-wide Btrfs quota change. A full filesystem can still interrupt database or cache operations.

## Backups

At 02:15 UTC the service stops the application target, verifies clean shutdown including PostgreSQL control data, makes a cold Btrfs reflink copy and restarts the target. The copy is saved to encrypted Restic storage. Restic runs inside the service user namespace to preserve mapped ownership. A complete data check precedes pruning. Retention is the union of the latest two, seven daily, four weekly and three monthly snapshots. The encrypted repository defaults to `/data/MDService/repository` on the same SSD. Physical loss of that device can destroy live and backup data together.

```sh
operations/as-service operations/stack backup
operations/as-service operations/stack snapshots
operations/as-service operations/stack check
operations/as-service operations/stack status
operations/as-service systemctl --user list-timers 'mdservice-*'
operations/as-service systemctl --user list-units --failed 'mdservice-*'
```

The monitor runs every 15 minutes. Status fails when the backup is older than 36 hours, a certificate has less than 14 days left, a service or required timer is down, storage admission is closed or a household has an unpublished revision. The monitor uses systemd failure status, with no external alert destination. A failed backup before restart attempts to bring the target back. If `snapshots/frozen` remains after an interruption, first confirm the target is healthy and no backup is running. Preserve the interrupted tree at a separate private name before retrying. Never initialize a replacement repository over the original.

## Restore and rollback

A verified restore into a new directory does not change the running service. Use a full snapshot ID from the listing or `latest`. Choose a fresh lowercase name for each restore.

```sh
operations/as-service operations/stack restore latest drill
operations/as-service operations/stack activate recovered-drill
```

Activation is a planned outage. It replaces the active tree, selects the recorded application release, clears restored device grants and leaves the gateway on loopback with enrollment closed. The previous tree remains under the printed `rollback-…` directory name. Failure during activation attempts to restore the previous deployment privately. Use the exact retained directory name for an explicit rollback.

```sh
operations/as-service operations/stack rollback ROLLBACK-DIRECTORY-NAME
operations/as-service operations/stack backup
operations/as-service operations/stack status
```

On interrupted cutover, inspect the two private paths in `/var/lib/mdservice/state/recovery.pending`. The first is the candidate and the second is the previous deployment. Keep ingress closed. Verify the available trees and select a complete retained tree with `stack rollback`. A pending marker blocks normal startup and activation can only select a complete tree. Do not clear it to force a partial deployment online.

Reconcile changes since the snapshot, including suspensions, revoked shares and stale login tokens, before authorizing access. Recovery invalidates the test identity cleanup receipt. Repeat acceptance and cleanup against the recovered tree. Repeat private and external acceptance and use the launch runbook. Retain prior release trees and unencrypted rollback copies only for the approved recovery window. Remove obsolete copies only after confirming a working restore and obtaining explicit operator authorization.

## Replacement SSD

Mount a separate persistent filesystem. Prepare a directory owned by `mdservice`, mode 0700. The migration verifies the original repository, copies it to a previously unused destination and performs a full readback before switching the service's private location file. The original remains available. If mounting fails, restore the expected mount before trying another backup.

```sh
operations/as-service operations/stack migrate /mnt/backup/MDService
operations/as-service operations/stack check
operations/as-service operations/stack restore latest migration-check
```

A migration drill using a second temporary filesystem exercises the copy and verification code. It cannot establish the failure independence of physical devices.

## Rebuild

1. Restore the reviewed checkout at the snapshot's Git revision and the maintained `~/code/fedora_init` source. Restore the NVIDIA driver environment through its normal workstation procedure if needed. Ordinary commissioning neither installs nor upgrades drivers.
2. Run `~/code/fedora_init/post-install-interactive/mdservice dependencies` where packages are missing, then `~/code/fedora_init/post-install-interactive/mdservice recover`. This stages the release under the service account. Keep inbound forwarding disabled.
3. Mount or copy the retained encrypted repository at `/data/MDService/repository` or recreate the service's private `state/backup-location` with its verified absolute path. Restore owner-only access for the service UID. Use `operations/as-service operations/stack recover-key` to enter the password-manager copy through a hidden local prompt. It is validated before being stored.
4. Run `operations/as-service operations/cloud setup` and `operations/as-service operations/cloud issue` to restore dedicated credentials and DNS-01 certificates. Run `operations/as-service operations/stack build` for the release, then `stack check`, `stack restore` and `stack activate` as above. Reapply private SMTP and Files configuration through `operations/as-service operations/stack setup` before repeating acceptance.
5. Confirm reboot persistence, disk reserve, backup recovery, GPU confinement and synthetic isolation. Use [the launch gates](LAUNCH.md) before exposing ingress or enrolling anyone.

## Updates

Check out and verify a reviewed release in the existing branch, then run `sudo operations/install-host`. It stages the new Git revision without switching the running service. Use `operations/as-service operations/stack update FULL-GIT-REVISION` during maintenance. The command builds the pinned artifacts, makes a verified backup and activates a private copy. Follow the rollback procedure if release validation fails. Keep private and public verification reports tied to the exact deployed revision.
