# MDService

MDService integrates Nextcloud Files with a private Jellyfin media library. The current checkout is an integration-stage build for 7910. Its disposable Podman lab publishes HTTPS on loopback and uses generated test accounts and media on an internal network.

## Run the checks

Run the following on Fedora with rootless Podman, an enforcing SELinux policy, and access to the pinned public images and application releases.

| Command | Checks |
| --- | --- |
| `make test` | Go race tests for the durable reconciliation barrier, permission-filtered hard links and active proxy cancellation |
| `make integration` | Nextcloud and Jellyfin provisioning, Files sharing policy, browser OIDC and playback, Quick Connect, browser logout and stream revocation |
| `make verify-backup` | Encrypted Restic backup, full repository check and verified restore with hard links preserved |
| `make verify-gpu` | 4K HEVC MKV encode and H.264 transcode with the pinned Jellyfin FFmpeg in a fresh CDI test container |
| `make doctor` | Rootless runtime, SELinux, storage, port and GPU status |
| `make build` | Build the Go manager and HTTPS gateway in `bin/` |

`MDS_LAB_PORT` selects another loopback port. `MDS_CAPTURE=1` exports masked Chromium screenshots to `.artifacts/`. The lab removes its containers, named volumes, credentials and generated files on exit.

The GPU check generates a disposable CDI specification from the installed `fedora_init` toolkit. `MDS_GPU_CTK` selects another installed copy. The default check uses the normal container SELinux label. `MDS_GPU_LABEL=type:spc_t make verify-gpu` is a synthetic diagnostic under the maintained GPU workload label. Customer containers require a validated, confined SELinux policy before launch.

## Reconciliation and recovery

The infrastructure manager exposes a Unix socket inside a private runtime directory. `mdmanager` creates a household journal, displays its status and projects a trusted media manifest under a specific revision. The Nextcloud share-deletion listener uses a separate, restricted socket to invalidate the revision before the share is removed. Media stays closed during outstanding operations, while the projection or index is stale, after control service restart and when control authorization is unavailable. Publishing a revision belongs to a trusted reconciler after it has checked the complete media view and Jellyfin index against Nextcloud permissions.

`operations/backup REPOSITORY PASSWORD_FILE save QUIESCED_SOURCE` saves a consistent, staged source. Create the repository and run `init` once. Keep the 0600 credential outside both the source and the repository. Use `check` to read and verify all encrypted data. `restore SNAPSHOT NEW_DESTINATION` verifies the restored data in a new directory. Production recovery still requires application-consistent PostgreSQL and filesystem snapshots, a full restore exercise and an independent copy of the encryption credential.

## Launch requirements

Customer enrollment and public traffic remain closed. The production work includes invitation and device administration, complete Nextcloud event ingestion, automated projection and Jellyfin indexing, per-household provisioning and limits, device recovery across gateway restarts, isolated Quadlets, DNS and certificate automation, production backup scheduling and the full recovery drill. Public launch also requires scoped Cloudflare and SMTP credentials on 7910, router forwarding and external HTTPS checks. The integration gateway is intended for local use and holds its session bindings in memory.
