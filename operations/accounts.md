# Household accounts

Run operator commands as the MDService account from the deployed checkout. Provision each household through the stack so the gateway route, private Jellyfin server, Nextcloud group and stream limit agree. The stack invokes `operations/accounts create ID ORIGIN BYTES SEATS STREAMS`. Repeating this command updates the limits for the same origin. Changing the stream limit also requires regenerating the matching gateway route through the stack.

After private and public acceptance, the launch workflow opens enrollment with the host readiness marker and the Nextcloud enrollment setting. Both are checked on sending, redemption and authenticator confirmation. An existing login does not authorize invitations while enrollment is closed. Do not manually open the gate to test SMTP.

- `operations/accounts owner ID EMAIL` sends a one-day invitation to the household's first owner. Resending replaces an outstanding owner invitation.
- Follow the link to Join MoranData and paste the private email code. Set a password of at least 14 characters. Register the time-based secret in an authenticator and enter its current six-digit code within twenty minutes. Save the ten single-use recovery codes. Sign in with the verified email address.
- In **Media → Household**, the owner can invite another member, suspend access, resume or remove a suspended member. A pending invitation reserves a seat. Inviting the same address again replaces its previous pending invitation. If setup expires, request another invitation. Incomplete setup leaves the new user disabled.
- Each member can select included media categories, revoke a paired device or sign out everywhere. Normal portal logout preserves separately paired devices. For WebDAV and OCS clients, use a Nextcloud app password issued after two-factor authentication.
- Use `operations/accounts suspend ID UID`, `operations/accounts resume ID UID` and `operations/accounts remove ID UID` for operator interventions. Obtain the UID from the private Nextcloud account list. Suspension and removal disable login, invalidate sessions and revoke outgoing shares. Removal also frees the seat and removes household membership. Neither command deletes private files. Resuming does not recreate revoked shares. If a change reports failure, check gateway, event and device services, then repeat the operation. A disabled account may already have lost access.
- A removed owner can be replaced through another owner invitation. Previously removed accounts remain disabled and reserved for operator-directed recovery. Do not reuse their UIDs or assign them to other groups.

## Storage and recovery

The registry lives in `data/.mdmedia/accounts.json` with the Nextcloud data volume. Restore it together with PostgreSQL, Files and the gateway state. The same filesystem must support advisory locks, durable atomic rename and local filesystem access. Upstream account IDs use the generated `member-` prefix. Manual account creation and external home storage are unsupported.

The sum of allocated household pools cannot exceed 1 TiB. Files, versions, trash, pending uploads and retained former members' homes all count. The read-only projection is outside the home trees. Each write reserves bytes against the pool and free-disk budget. A crashed process releases its lock and its reservation is discarded on the next check. During concurrent uploads accounting can conservatively include both a reservation and bytes already written. Retry after other transfers finish. Missing reserve information defaults to 1 TiB of backup headroom plus 128 GiB. The external storage watchdog covers overall live use, including service data.

Run `make verify-accounts` for the isolated PostgreSQL, Redis, Nextcloud and gateway drill with a local SMTP sink, generated identities and containerized Chromium. The test publishes no ports. Set `MDS_CAPTURE=1` to collect masked household-page captures in `.artifacts/`.

## Production acceptance identities

Use these commands only from the deployed commit. Keep invitation enrollment closed. The private CLI checks the deployed release, the loopback gateway and both enrollment interlocks. The PHP helper is outside the Nextcloud web application.

- `operations/as-service operations/acceptance mail` sends one code through Nextcloud to the commissioned test recipient. Enter the code at the private terminal. It requires authenticated implicit TLS and records a successful check for this release. Repeat calls reuse that confirmation.
- `operations/as-service operations/acceptance seed` creates two isolated synthetic households with three generated identities, TOTP, recovery codes and one-day API passwords. Repeat calls resume provisioning and reuse completed identities. Use these identities for private and off-LAN tests while general enrollment stays closed. No external email is assigned to synthetic users.
- `operations/as-service operations/acceptance cleanup` disables the generated users, revokes their sessions, removes their memberships and deletes local test credentials. Run this after external checks and before enrollment. Repeat after a rollback that may restore test accounts. Private original files and empty test households remain under operator control. If a seed attempt stopped during activation, run cleanup before seeding another cohort.

The service owns the mode-0600 state file at `/var/lib/mdservice/state/acceptance/<commit>.json`. A local test driver reads its `release` and `households` array. Each household has an `id`, a `provisioned` flag and `members`. The first member is the owner. Each member has a generated `uid`, web `password`, WebDAV and OCS `api_password`, Base32 authenticator `secret`, one-use recovery `codes` and an ownership `marker`. Treat all fields as private. Never print this file, use credentials in command arguments, copy it to the repository or include it in reports.

The matching `.mail` and `.clean` files contain the release identifier only. After cleanup, `.retired` preserves household IDs, UIDs and ownership markers so cleanup can revoke identities restored from backup. It contains no login credentials.
