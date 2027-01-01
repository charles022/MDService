# Handoff — MDService commissioning and launch

Updated 2027-01-01

## State

7910 completed host preparation, Cloudflare reads, SMTP login and backup key confirmation. Initial certificate issuance stopped when the container resolver returned NXDOMAIN for both DNS-01 checks. The new release checks the authoritative servers directly. A release-pinned systemd user job now runs the private phase. Check `make status` first. If uninstalled, the operator must authorize installation once. Preserve the unrelated company deployment and its working-tree changes.

## Read first

- [PLAN.md](PLAN.md) contains the approved two-phase plan.
- [VERIFICATION.md](VERIFICATION.md) distinguishes lab evidence from outstanding production checks.
- [operations/LAUNCH.md](operations/LAUNCH.md) defines production reports, publication and final enrollment.
- [operations/RECOVERY.md](operations/RECOVERY.md) covers rollback, updates, restore activation and service timers.

## Owner checkpoint

On 7910 in a private terminal, run the following from the clean release.

```sh
cd /home/chuck/MDService
make commission
```

After the single local sudo step the operator may disconnect. Saved credentials remain with the locked account. Use `make status` and `make resume` without sudo. When waiting for delivery, verify the newest **MoranData Files delivery check** in the configured test inbox and supply its code via private stdin to `make confirm-mail`. Never paste credentials, recovery or verification codes into chat. Router confirmation is deferred to publication.

## Resume

The plan is approved. Begin executing Phase 2 immediately once prerequisites are available. Do not enable invitations during testing.

1. The commissioning service checks credentials, requests the certificate, starts the private stack, seeds synthetic identities, probes playback and isolation, verifies an encrypted backup and repeats the probe after restart. Check the stage before repeating work. The first successful backup clears the expected missing-backup condition.
2. Complete the rest of the production suite in the launch runbook, including actual confined NVENC on 7910 and a verified production restore and rollback. Refresh the backup and review private evidence before publication. Completion of the job does not attest to all launch checks.
3. Check public access from a genuinely external connection. Record available physical client coverage. Clean up generated identities before enrolling real users. Preserve the release identity until attestation is complete, then update the verification record and this handoff.

## Working knowledge

- Interactive sudo is scoped to the owner's terminal. A successful disposable test never supplies production authorization.
- Nextcloud 35 cannot require successful STARTTLS negotiation for SMTP. The installer verifies an implicit-TLS connection, normally on port 465.
- The gateway consults a read-only manager socket. Exact static direct reads have per-item authorization. Ambiguous changes and stale indexes close the affected broader view.
- Keep the media watcher running for each synthetic household. Manual mappings, blanket privilege labels, driver changes and manual enrollment markers would invalidate the acceptance evidence.
- If a lab port is occupied, use a different free `MDS_LAB_PORT`. Each run must own its own temporary stack.
