# Production acceptance on 7910

Keep the service on loopback during private acceptance. Run from the exact deployed commit. Use synthetic households on a fresh installation, operator-controlled email and generated media. Do not point disposable scripts at production or enable general invitations for testing. Never change company DNS, proxy or storage. Preserve sanitized evidence for each check in the repository and keep operational reports private.

## Private checks

1. Confirm the installed release, enforcing mode, service UID, Quadlet startup and private port bindings. Check the manager cannot reach customer file APIs with administrator credentials. Check that a household server sees only its read-only projection, its own writable config and cache, no sibling server and no default route.
2. The commissioning service runs `operations/acceptance seed` and `operations/probe` with enrollment closed. Check `make status` before repeating either through `operations/as-service`. The probe uploads generated footage with app passwords and checks each TOTP login, OIDC binding, library, direct stream and cross-account denial on the private Files network. Keep credentials private and never print the fixture file. See [account procedures](accounts.md). Use the disposable acceptance tests as the specification. Check private and shared media, library results, direct access by item ID, thumbnails, history, seeking, HLS, remux, audio, subtitles, Quick Connect, ordinary logout, device revocation and sign-out everywhere. Time active revocation and confirm unaffected streams continue. Exercise denied discovery, DAV, OCS, quota and disk-pressure paths. Test suspended and removed identities and retain originals. Test real TOTP and recovery. Do not count mocked providers as production evidence.
3. Confirm the installed Jellyfin security label and NVIDIA CDI devices. Verify real 4K HEVC hardware decode and encode in the running production household, including observed GPU use and absence of SELinux denials. Never disable enforcement, change drivers or use a privileged label as a workaround. Restart services and confirm automatic recovery and paired device access.
4. Run the encrypted backup and full check. Restore into a separate private recovery tree and verify the database, credentials, original bytes, link relationships, access controls, clean restart and rollback. Check service and timer health. Follow [recovery instructions](RECOVERY.md).
5. Confirm Nextcloud delivery with `make confirm-mail` once the service requests it, or run `operations/as-service operations/acceptance mail` from a private terminal. Verify issuance, both certificate names, the renewal timer and renewal path using `operations/as-service operations/cloud renew`. Confirm the DNS updater refuses unmanaged records. Dynamic address discovery requires matching public IPv4 results from two HTTPS services. The publication command checks the router reservation and TCP 443 to TCP 8443 forwarding confirmation before making firewall changes.

## Publish and verify

The launch command checks a reviewed JSON object produced from the acceptance record. Include the full deployed commit in `release`, set `environment` to `production` and use a boolean for each observed result. The command checks the report for completeness and release identity. It cannot establish that someone actually performed a test. Keep a missing or failed result false. No secret or account values belong in a report.

The private report requires `provisioning`, `isolation`, `permissions`, `playback`, `accounts`, `restart`, `storage`, `selinux`, `nvenc`, `smtp`, `backup`, `restore`, `rollback` and `renewal`.

```sh
operations/launch attest-private PRIVATE_REPORT
operations/launch publish
```

Publication opens the routed firewall zone on TCP 8443, changes the gateway listener and creates or updates only MDService-managed DNS-only A records. Verify both public names resolve to the current address. Confirm the DNS timer and IPv4 readback after a scheduled run. Never replace unrelated records on a name conflict. On failure return to private mode and inspect any partially created records, which can still resolve after the listener is closed.

From an independent internet connection without a VPN, verify certificate chain and hostname, sign-in, two-factor enforcement, file upload, playback and timed revocation with test identities. Exercise available phones and TVs and record missing physical coverage separately. Verify monitoring and the scheduled backup. If ingress fails, check ISP NAT, router forwarding, the local firewall zone and the actual listener before changing anything.

The external report requires `dns`, `https`, `outside_lan`, `authentication`, `upload`, `playback`, `revocation`, `monitoring` and `scheduled_backup`.

```sh
operations/launch attest-public PUBLIC_REPORT
operations/as-service operations/acceptance cleanup
operations/launch enroll
```

Only after both checks may the operator send real invitations. To close enrollment, invalidate the two attestations and return the gateway to loopback, run `operations/launch private`. This leaves DNS and the firewall entry in place. Verify that no public listener remains. Review changes to shared infrastructure before removing any records or firewall rules.
