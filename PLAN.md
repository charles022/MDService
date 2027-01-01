# MDService launch plan

Complete and publicly launch MDService from 1ea0cdd on main. Keep enrollment closed until isolation, recovery and external access pass. Track evidence and remaining work in VERIFICATION.md. Maintain the plan and commit verified milestones here. The operator controls privileged installation and secret entry on 7910.

## Phase 1

1. Extend nextcloud/mdmedia, operations/files-policy and account tooling. Operator-defined household limits, verified single-use expiring owner and member invitations, mandatory TOTP and recovery, suspension and removal without file deletion, household-only discovery and sharing, branded settings and device control.
2. Extend internal/control and Nextcloud listeners. Infer per-member media from readable local originals, selected categories, camera uploads, explicit shares and Play in Media. Check file type and subtitles independently. Project read-only hard links, reconcile per-household Jellyfin instances and member libraries without external lookups, record progress, retry errors and invalidate before mutations and at expiration.
3. Extend internal/edge and cmd/mdgateway. Route distinct origins, bind browsers to live Nextcloud sessions, persist device grants, support revocation and sign-out everywhere. Bound concurrency. Cut affected streams in five seconds and preserve unrelated streams.
4. Build private rootless Quadlets and operator tools in operations and fedora_init. Preserve the company deployment and drivers. Pin Nextcloud 35, Jellyfin 12.4 and OIDC, PostgreSQL and Redis. Confine NVIDIA CDI with SELinux. Enforce 1 TiB live, pooled quotas, concurrent writes, reserve backup space and block under pressure. Keep live storage unencrypted and encrypted backups on the same SSD. Schedule consistent nightly backups and retention. Test restoration, migration to a second SSD and rollback.
5. Integrate private commissioning, SMTP, Cloudflare DNS-only updates and Let's Encrypt DNS-01 renewal. Use local private prompts only for missing prerequisites. Avoid publishing names or exposing ingress before readiness.
6. Exercise deployment and failure recovery in disposable rootless environments using synthetic accounts and generated media. Verify identity lifecycle, WebDAV/API isolation, private artwork/history, permissions, recovery after interrupted reconciliation, playback and revocation, remux, seeking, subtitles, multiple audio tracks, resume, concurrency and 4K HEVC. Inspect masked containerized Playwright captures on desktop/mobile in light/dark themes. Verify backups, storage exhaustion, migration, restart and service isolation. Record production-only gaps.

## Owner checkpoint

Authorize the private systemd job once with make commission on 7910. Supply missing credentials only, including the morandata.com Zone Read and DNS Edit token, SMTP, test recipient and independent password-manager escrow of the recovery key. Resume from the recorded state. Confirm delivery before private attestation. Confirm LAN reservation and TCP 443 to 8443 forwarding before publication. Keep secrets outside Git, chat and diagnostics.

## Phase 2

Install privately, verify enforcing SELinux and actual GPU, repeat synthetic acceptance on production, test restart and storage, backup, isolated restore and rollback. Verify mail delivery, certificate issuance and renewal and DNS updates. Publish files.morandata.com and the household wildcard only after private gates. Check trusted HTTPS, authentication, upload, playback and revocation off LAN without VPN. Record available physical mobile and TV coverage. Verify monitoring, schedules and operator recovery instructions. Only after all gates pass enable invitation-only enrollment.

Out of scope are billing, Calendar, Talk, public registration and custom native clients.
