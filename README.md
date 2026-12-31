# MDService

MoranData Files runs Nextcloud 35 with the Media app. Each household has a private Jellyfin 12.4 server. Nextcloud owns identity, files, explicit sharing and the storage pool. Jellyfin reads authorized hard links and keeps per-member libraries, artwork and viewing history. PostgreSQL, Redis, application plugins, Go, browser, backup and certificate tooling are pinned in the repository.

**Launch is gated.** See [the plan](PLAN.md) and [verification record](VERIFICATION.md) before commissioning. A successful build or disposable run does not open ingress or invitations.

## Verify locally

Run on Fedora with rootless Podman, user systemd and enforcing SELinux. The tests use generated identities and media. The deployment test needs a reflink-capable filesystem. Keep real customer records and credentials out of lab runs.

| Command | Scope |
|---|---|
| `make doctor` and `operations/commission --check` | Read-only host and installer prerequisites |
| `make build` and `make test` | Pinned Go binaries and race tests |
| `make verify-selinux` | Link policy in an isolated Fedora policy store and check kernel resource denials |
| `make verify-provision` | Private synthetic acceptance with production TOTP and enrollment closed |
| `make verify-accounts` | Local SMTP capture, enrollment, TOTP, recovery, household access, quota and suspension |
| `make integration` | Two real Jellyfin servers, private networks, sharing, reconciliation, OIDC, Playwright, pairing and revocation |
| `make verify-playback` | 4K HEVC, audio selection, remux, seek and CPU decode/transcode with Jellyfin FFmpeg |
| `make verify-cloud` | Offline DNS planning, conflict refusal, pinned Lego DNS-01 issuance, renewal and outage recovery against a private Pebble CA |
| `make verify-backup` and `make verify-deployment` | Restic, Quadlets, pressure, application recovery, migration and rollback |
| `make verify` | Aggregate disposable suite |
| `make verify-gpu` | CDI and NVIDIA 4K transcode probe, separate from the CPU suite |

Set `MDS_CAPTURE=1` for masked Playwright captures in the ignored `.artifacts/` directory. Set `MDS_LAB_PORT` for a free loopback port. The lab removes the disposable stack on exit. Use a separate port for each concurrent run.

## Commission 7910

Run `make commission` from the clean, reviewed release on the host. Use a private local terminal with recording disabled. The installer creates the locked service account, stages the release under `/var/lib/mdservice`, installs the confined SELinux module and prepares `/data/MDService`. It uses the maintained NVIDIA CDI integration and leaves the company deployment and drivers alone. Dependencies and recovery are also available through `~/code/fedora_init/post-install-interactive/mdservice`.

Supply a dedicated [Cloudflare token](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/) limited to Zone Read and DNS Edit on morandata.com. Setup saves the token after checking zone and DNS reads, before prompting for SMTP. An SMTP failure leaves this token in place. The later Let's Encrypt DNS-01 step exercises DNS writes for files.morandata.com and *.media.morandata.com without publishing address records.

Review the displayed mail settings. Press Enter to accept them or type `edit`. The installer stages the optional `username` and `recipient` from `~/code/fedora_init/post-install-interactive/mdservice-mail.json` with each new release. The sender defaults to the username. For Gmail, use `smtp.gmail.com`, implicit TLS on port 465 and a [Google app password](https://myaccount.google.com/apppasswords) created under the sending account. Other providers must also support implicit TLS. Keep the password out of the defaults file.

Save the generated Restic key in an independent password manager and paste it back into the private terminal. Confirm mail delivery there using the code in **MoranData Files delivery check**. Never put secrets in the repository, command arguments, diagnostics or chat.

Reserve the displayed address for 7910 on the router and forward public TCP 443 to TCP 8443 at that address. The private gateway binds to loopback. Router settings require later off-LAN confirmation. Rerun commissioning after an interruption. To correct saved credentials, use `operations/as-service operations/cloud replace-token` or `operations/as-service operations/cloud replace-mail` from a private terminal and rerun commissioning. Each replacement is tested before saving. Do not run commissioning against a public deployment as a routine restart.

The service UID owns secrets under `~/secrets`, its immutable release selection at `~/app`, and its runtime units. Recovery-key escrow is independent of the same-SSD encrypted repository. Live data and local rollback trees are unencrypted. Physical loss of this SSD can still destroy all local copies.

## Operate

Run commands from the checkout. The wrapper switches to the service UID in its active release. Replace uppercase arguments locally.

```sh
operations/as-service operations/stack status
operations/as-service operations/stack start
operations/as-service operations/stack stop
operations/as-service operations/stack household ID BYTES MEMBERS STREAMS
operations/as-service operations/accounts owner ID EMAIL
operations/as-service operations/stack backup
operations/as-service operations/stack check
operations/as-service operations/stack snapshots
operations/as-service systemctl --user list-timers 'mdservice-*'
```

Choose a stable lowercase DNS label for ID. Provision a household before inviting the first owner. [Account operations](operations/accounts.md) covers two-factor enrollment, device management, suspension, removal and pooled storage. [Media operations](operations/media.md) covers library selections, authorization, events and stalled scans. [Recovery](operations/RECOVERY.md) covers rollback, storage migration, updates and rebuilding.

Monitor the user units for failed jobs. Inspect only redacted diagnostics. A stopped gateway or stale journal denies protected playback. Missing backup headroom closes write admission. The backup timer quiesces the services for a cold reflink copy and restarts them before the encrypted save and integrity check.

## Launch from verified production evidence

Use [the launch runbook](operations/LAUNCH.md). The private and external gates are release-specific. Keep enrollment closed until both production reports have been reviewed. Return to loopback with `operations/launch private`.
