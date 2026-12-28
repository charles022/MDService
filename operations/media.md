# Media indexing and permission recovery

Nextcloud is authoritative. The operator creates each household before invitations. The deployed media watcher starts after private Jellyfin provisioning. One journal covers all households. Only the manager has the read-write control socket and per-household administrator files. Nextcloud has a separate event-only socket. The gateway's status socket only exposes an authorization epoch for a specific household and member.

The watcher scans readable local files for active household members. It checks recipient mounts, download permission, independent subtitle visibility, extension, detected content type and container headers. A subtitle must match an authorized video's directory and basename in both the original and projected views. Jellyfin receives only a read-only mount of hard links. Empty roots contain an inert hidden file because Jellyfin treats entirely empty library roots as disconnected and can retain stale entries.

Each member has an exclusive, generated Nextcloud role group and five Jellyfin library roots. Do not reuse roles or grant them manually. Camera, Camera Uploads, InstantUpload and Instant Upload feed Pictures and Personal Videos. The Shared option includes explicitly shared media. Play in Media can add up to 50 recent out-of-folder file IDs per user. Every scan checks those IDs against current permissions. Unsupported or malformed media may require conversion. Rename television episodes using season and episode numbers and keep each series in its own folder.

## Diagnostics

Use these commands under the service account. Replace HOUSEHOLD with the internal identifier. Do not paste journal contents, account identifiers, paths or command output containing them into support chat.

```sh
systemctl --user is-active mdservice-media-HOUSEHOLD.service
podman exec mdservice-manager mdmanager -socket /control/control.sock status HOUSEHOLD |
  jq '{revision,published,closed,inflight:(.outstanding|length),affected:(.dirty|length),active:(.members|length)}'
```

If the journal is dirty without active writes, the watcher retries automatically. Check service availability, local storage, valid media formats and Jellyfin library paths. The watcher stages verified member permissions only after the Jellyfin index matches the manifest. The view becomes available after Nextcloud imports the lookup table and the same revision is still current. Expiration is enforced on every authorization check even if the watcher is down. When an individual share is revoked, each plain direct stream keeps its epoch only if its item is independently authorized. The gateway recognizes exact static GET requests for a single audio or video item. Other requests, including playlists, segmented streams and media-source overrides, require an up-to-date member view. Changes can interrupt multiple streams if they depend on the same owner or the consumer set is uncertain.

If an operation remains outstanding after a crash, first stop ingress, cron, the household watcher and Nextcloud. Verify all Nextcloud writers and reconciliation processes are stopped and the original data and database are consistent. Keep the manager running. End only confirmed abandoned operations. Never manually publish a replacement revision.

```sh
manager() { podman exec mdservice-manager mdmanager -socket /control/control.sock "$@"; }
manager status HOUSEHOLD | jq -r '.outstanding // {} | keys[]' |
while read -r op; do manager end HOUSEHOLD "$op" >/dev/null || exit 1; done
```

Bring Nextcloud and the watcher back up privately. Confirm the revision is published with no pending operations and repeat the isolation checks before restarting ingress. If consistency is uncertain, recover from a verified encrypted backup instead.
