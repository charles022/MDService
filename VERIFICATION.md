# Launch verification

## 2026-12-28 · 7910 · Phase 1

Baseline `1ea0cdd` on main. The following evidence comes from generated fixtures, isolated lab networks and loopback listeners. Checks were run individually as the components landed. No customer records, bearer tokens or private traces are included.

| Command | Result and scope |
|---|---|
| `make doctor` and `operations/commission --check` | Passed. Rootless Podman, enforcing SELinux, the Btrfs data mount, IPv4 route and installer utilities were available. |
| `make build` and `make test` | Passed. Race tests cover revision persistence, expiration, stale and interrupted publication, hard links and subtitles, member and item authorization, device persistence and removal, proxy cancellation, origin collisions and stream limits. |
| `make verify-accounts` | Passed with PostgreSQL, Redis, Nextcloud 35.0.4, a local SMTP recipient and containerized Chromium. Checked closed enrollment, 1 TiB allocation cap, expired and replayed invitations, verified email, TOTP, ten recovery codes and backup-code login, member roles, sign-out, suspension, share removal, retained private bytes, shrink rejection and password-only DAV and OCS denial. Concurrent PUTs admitted one writer and rejected the other, including a full-pool rejection. |
| `make integration` | Passed using private Quadlets, two real Jellyfin 12.4 servers with OIDC 2.2.0.0, Nextcloud OIDC 2.6.5 and three synthetic users. Checked discovery, group isolation, denied public links, private libraries, artwork, user history, item IDs and direct streams. The gateway could read member status and could not modify the journal. |
| `make integration` media checks | Passed. Same-inode links, read-only mounts, independent subtitle grants, video, TV, audio, pictures, camera uploads, explicit folder shares, on-demand indexing, deletion, renamed non-media rejection and automatic reconciliation. Files actions opened the correct item. Generated H.264 playback, range seeking, two audio tracks, an external subtitle and saved resume position verified. |
| `make integration` active access | Passed. Revoking one share cut the relevant backpressured stream within five seconds while a second direct stream on the same account completed. A separate browser trial measured 2.27 seconds. Deleting an original also terminated playback. Quick Connect survived ordinary logout and restart of Jellyfin, gateway and manager. The device was held during reindexing and denied after individual revocation. |
| `make verify-provision` workflow | Private deployment exercised behind closed enrollment with three generated TOTP users. App-password DAV uploads, OIDC, member libraries, direct range reads and six cross-account denials verified. Repeated the probe after stopping and starting the whole application target. Cleanup ran twice and removed test credentials. |
| Containerized Playwright | Reviewed masked Media and Household captures at 1280 and 390 pixels in light and dark modes. Media content and private account areas were masked. Browser interactions and video time progression verified playback independently of the captures. |
| `make verify-playback` | Passed with the pinned Jellyfin FFmpeg. Generated 4K 10-bit HEVC, two audio tracks, MKV to MP4 remux, seeking, second audio selection and CPU H.264 transcode. Hardware throughput remains unverified. |
| `make verify-backup` and `make verify-deployment` | Passed. Cold application stop, PostgreSQL shutdown check, Btrfs reflink, encrypted Restic save, full readback, ownership, bytes, hard links, restore activation, explicit rollback and failed-start rollback. Also checked sparse 1 TiB storage pressure and release, hot addition of another private network and server, restart, migration to a temporary second filesystem and restore from the copy. |
| `make verify-cloud` | Offline DNS planning, unmanaged-record refusal, saved SMTP authentication handling, escrow recheck after key change and simulated launch gates passed. Real pinned Lego 5.10.3 and isolated Pebble 2.10.3 issued the two-name certificate with a local Cloudflare-compatible DNS fixture. Idempotent rerun, simulated DNS outage, preservation of the old key and certificate, recovery, forced renewal and TXT cleanup passed. |
| `make verify-selinux` | Passed. Compiled and linked the module in an isolated signed Fedora policy store. Kernel memory and kernel log denials checked. No host policy was installed. |
| `make verify-gpu` | Blocked at NVML with insufficient permissions under the default container label. The service-specific label requires privileged installation. No fallback label, driver change or host-wide relaxation was used. |

## Findings resolved in the lab

- The OIDC plugin revoked all devices on back-channel logout in this configuration. The gateway now checks browser credentials against the live Nextcloud session. Paired devices use a separate persistent digest registry.
- Jellyfin library filtering alone permitted a household peer to request the owner's direct item URL. The gateway now checks the exact item against a verified per-member index. Cross-account denials were repeated after the fix.
- Empty Jellyfin roots could retain a stale index. An inert marker keeps those mounts recognizable during scans. An interrupted import cannot publish the new member permissions.
- A colliding disposable port and Chromium network changes occurred during concurrent tests. The lab now rejects occupied ports before provisioning. Browser runs isolate origin resolution and retry initial navigation on network-change errors.

## 2026-12-31 · 7910 · Interrupted commissioning

The operator's installer completed host preparation and the Cloudflare zone and DNS reads, then stopped at SMTP with `SMTPServerDisconnected`. The token save precedes that failure. The service's protected files were not inspected. Both the host and the pinned Nextcloud image reached Gmail with verified implicit TLS on port 465. Authentication and delivery still require the operator's private session.

`make doctor`, `operations/commission --check`, `make verify-cloud` and `make verify-provision` passed. The release tests cover interrupted first installs and refusal to switch deployed storage. A separate pseudo-terminal test used generated secrets and a local TLS SMTP server to check visible defaults, hidden input, disconnect handling, token reuse and login. `MDS_GPU_LABEL=type:mdservice_gpu_t make verify-gpu` passed on the RTX 3060 Ti under the checkout owner. The service account still needs its own production playback check.

## 2027-01-01 · 7910 · DNS-01 retry

Commissioning reached certificate issuance after SMTP login and backup key confirmation. The container's recursive resolver returned NXDOMAIN for both TXT challenges until Lego timed out. Both authoritative Cloudflare nameservers answered directly from a rootless container. Neither showed leftover challenge TXT answers after cleanup.

The pinned Lego and Pebble test reproduced the failure with a recursive server returning NXDOMAIN while the authoritative server had the correct TXT records. Issuance and renewal passed after removing the recursive TXT wait. Authoritative checks and CA validation remain enabled. Release tests cover a confirmed key with empty storage, a mismatched confirmation and an existing repository. Real issuance and Nextcloud delivery remain pending.

## 2027-01-01 · Background commissioning

`make verify-commission` installed temporary units in the checkout owner's real systemd user manager with isolated stage substitutes. A failure exhausted three attempts. A request resumed only unfinished work, the enrollment guard stopped the job, a mailbox response completed it and a later start skipped completed work. `make verify-accounts` exercised the separate mail request and confirmation against a disposable Nextcloud SMTP sink, including rejection of an incorrect response. `make verify-cloud` covered saved credentials, a changed backup key and the pre-firewall router gate. `make verify-provision` passed the private TOTP and playback probe. The service-account installation and live commissioning require the one-time privileged activation.

## Production evidence still required

The [approved plan](PLAN.md) and [launch runbook](operations/LAUNCH.md) define the remaining gates. No production deployment, trusted public TLS, real Cloudflare record or real SMTP delivery has been attested. Verify service-UID confinement, actual GPU operation, boot recovery, timer execution, pressure behavior on the live SSD, private acceptance, production recovery, external unaided access and physical mobile and TV coverage. The migration drill used a temporary filesystem. No separate physical backup SSD was installed. Live storage is unencrypted and the default encrypted repository shares the SSD. Same-device failure can destroy both.

Enrollment and public ingress remain closed.
