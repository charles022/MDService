# Launch verification

Work began on 7910 at 1ea0cdd. See [PLAN.md](PLAN.md) for acceptance criteria. This record describes generated fixtures only. No customer data, credentials, bearer tokens or raw traces belong here.

## 2026-12-28 · Disposable verification

| Area | Evidence | Result |
| --- | --- | --- |
| Host | make doctor and operations/commission --check | Rootless Podman, SELinux enforcing, Btrfs on /data and the required installer tools detected. No service account installation performed. |
| Authorization | make test | Race tests passed for journal persistence, publication, projections, proxy revocation, pooled stream limit, device restart, origin isolation and device removal. |
| Files and accounts | integration/accounts | Pinned Nextcloud, PostgreSQL, Redis, mail capture and Playwright. Enrollment gates, TOTP, recovery, single use and expiration, verification, membership removal with retained bytes, password-only DAV and OCS denial, concurrent quota rejection and pressure exercised. |
| Media | Two real rootless Jellyfin servers and Nextcloud with generated accounts | Automatic projection and indexing, explicit shares, per-member hard links, subtitle isolation, read-only mounts, selected categories, on-demand indexing, renamed non-media rejection and folder revocation exercised. The combined run needs a repeat after separating the status socket. |
| Browser | Containerized Playwright with generated H.264 | Connected via OIDC, launched from Files, played embedded video, paired with Quick Connect, preserved native access after logout and denied the browser, sought by range, checked audio and subtitles. Deleting the original interrupted the stream within five seconds. Inspected masked mobile dark and desktop light captures. |
| Playback | make verify-playback | Pinned Jellyfin FFmpeg passed 4K 10-bit HEVC MKV, two audio tracks, MP4 remux without re-encoding, seek and CPU H.264 transcode. |
| GPU | make verify-gpu | Default container label failed at NVML with insufficient permissions. Confined policy compiled. Loading it and testing the service UID require privileged installation. |
| Backup | make verify-backup | Restic encrypted save, full read-back, restore, byte comparison and preserved hard links passed. |
| DNS and TLS | make verify-cloud | Offline DNS planning, refusal of unmanaged records, pinned Lego flags and simulated certificate rotation passed. No external DNS or CA operation performed. |

## Release gates

Enrollment and public ingress remain closed. No production verification is implied by a disposable pass. The production checks in PLAN.md, including independent off-LAN access, SMTP, actual certificate lifecycle, GPU, physical devices and independent recovery-key escrow, remain outstanding.
