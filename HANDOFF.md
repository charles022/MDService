# Handoff — MDService commissioning and launch

Updated 2026-12-31

## State

The first commissioning run prepared 7910 and saved the Cloudflare token after the zone and DNS read checks. It stopped on an SMTP disconnect before saving mail settings. Resume with `make commission` from the updated main branch. The installer can switch an unbuilt first installation with empty storage to the new release. Preserve the unrelated company deployment and its working-tree changes.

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

Use interactive sudo. Check for the saved Cloudflare token confirmation. Review the visible mail defaults, press Enter and supply the sending account's Google app password. Save the backup credential in an independent password manager and follow the reservation, TCP forwarding and mailbox confirmation prompts. Retry the same command after a local interruption. Never paste credentials, recovery or verification codes into chat.

## Resume

The plan is approved. Begin executing Phase 2 immediately once prerequisites are available. Do not enable invitations during testing.

1. Check the active service release and private status. If commissioning stopped, identify the last successful step and resolve the specific failure. A missing recent backup is expected before the first successful production backup.
2. Run the service-account synthetic seed and probe described in the launch runbook. The probe is private even when the host is online. Repeat the rest of the production suite, including actual confined NVENC on 7910 and a verified production restore and rollback. Refresh the backup and review private evidence before publication.
3. Check public access from a genuinely external connection. Record available physical client coverage. Clean up generated identities before enrolling real users. Preserve the release identity until attestation is complete, then update the verification record and this handoff.

## Working knowledge

- Interactive sudo is scoped to the owner's terminal. A successful disposable test never supplies production authorization.
- Nextcloud 35 cannot require successful STARTTLS negotiation for SMTP. The installer verifies an implicit-TLS connection, normally on port 465.
- The gateway consults a read-only manager socket. Exact static direct reads have per-item authorization. Ambiguous changes and stale indexes close the affected broader view.
- Keep the media watcher running for each synthetic household. Manual mappings, blanket privilege labels, driver changes and manual enrollment markers would invalidate the acceptance evidence.
- If a lab port is occupied, use a different free `MDS_LAB_PORT`. Each run must own its own temporary stack.
