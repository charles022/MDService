Prompt:
> Recommend the best open source software options to use for the following.
> 
> We want to host isolated user accounts for uploading files/content to a private, secure location, and allow users to stream their media.
> 
> We are looking at hosting Jellyfin for users to stream their media, but that doesn't allow for document and other file upload/download.
> 
> We are also looking at NextCloud for documents in addition to Jellyfin, then move media over to their Jellyfin account in the background. That would allow us to host documents, but would split it into separate apps. We would like to be able to use our service internally in the company as well for sharing our own documents and files, with the added benefit that we could use the same platform for hosting small meetings and calendar events, though we prefer Thunderbird and Signal for everything we would want NextCloud for internally.
> 
> I'm thinking that we could fork Jellyfin to 1) give it a sign in page for accounts hosted on our server, 2) allow users to upload/download documents and other files, and 3) add a group or sharing feature.
> 
> Is there a better solution that already exists?

**Yes. I would build your service around Nextcloud and extend its media capabilities before considering a Jellyfin fork.**

There are several existing open-source projects that get surprisingly close to what you're describing. One particularly interesting Nextcloud extension was first released in November 2026.

## 1. Best existing solutions

| Solution | File storage | Media streaming | Group sharing | Meetings & calendar |
|---|---|---|---|---|
| **Nextcloud + multimedia extensions** | Excellent | Good | Excellent | Excellent |
| **Nextcloud + Jellyfin** | Excellent | Excellent | Separate permissions | Excellent |
| **FileBrowser Quantum** | Excellent | Basic | Good | No |
| **OpenCloud** | Excellent | Basic | Excellent | Limited |

My ranking prioritizes your intended use as a hosted service for independent customers.

## 2. Nextcloud with multimedia extensions

This is what I would investigate first. You could provide a single website, branded with your company's identity, where users sign in and access everything.

Nextcloud already provides account management, configurable storage quotas, file synchronization, granular sharing permissions and customizable branding. [Nextcloud 35 Administration Manual](https://docs.nextcloud.com/server/stable/admin_manual/configuration_user/user_configuration.html?utm_source=chatgpt.com)

I would evaluate the following extensions.

| Extension | Functionality |
|---|---|
| [Folder Video Player](https://apps.nextcloud.com/apps/folder_video_player) | Personal video libraries, streaming and playback history |
| [Memories](https://memories.gallery/) | Photo and video organization, adaptive streaming |
| [Music](https://apps.nextcloud.com/apps/music) | Music libraries, playlists and streaming |
| [Group folders](https://apps.nextcloud.com/apps/groupfolders) | Shared storage with granular permissions |
| [Nextcloud Talk](https://nextcloud.com/talk/) | Video conferencing and meetings |
| [Calendar](https://apps.nextcloud.com/apps/calendar) | Shared calendars and scheduling |

### Folder Video Player

**This is the most directly relevant discovery.**

Its documented features include:

- Personal video libraries selected by each user.
- Shared libraries respecting Nextcloud file permissions.
- Streaming without downloading the entire file.
- Cross-device playback progress.
- Subtitle support.
- Audio track selection.
- Automatic playback of subsequent videos.
- Configurable concurrent streaming limits.
- Optional FFmpeg transcoding.
- Per-user playback sessions and caches.

It is open source under AGPLv3+. However, its initial release was November 21, 2026. I would thoroughly test it before trusting it with customer data. [GitHub](https://github.com/castrocristiano/nextcloud-video-player?utm_source=chatgpt.com)

[GitHub repository](https://github.com/castrocristiano/nextcloud-video-player)

### Memories

Memories is particularly interesting because it already implements some of the more complicated infrastructure that makes Jellyfin valuable.

- On-demand video transcoding.
- Adaptive bitrate streaming using HLS.
- NVIDIA NVENC hardware acceleration.
- VA-API hardware acceleration.
- External, independently hosted transcoding workers.

Interestingly, its external transcoder uses Jellyfin's FFmpeg distribution. [Memories](https://memories.gallery/config/?utm_source=chatgpt.com)

Its primary focus is personal photos and videos, so I would still evaluate dedicated movie-library functionality separately.

### Music

The Music extension provides an integrated music library and exposes both Subsonic and Ampache-compatible APIs, allowing users to stream through compatible third-party music applications. [GitHub](https://github.com/nc-music/music?utm_source=chatgpt.com)

## 3. Where Jellyfin remains superior

If you envision customers uploading their own movie and television collections, particularly the high-quality 4K MKV archives we've previously discussed, Jellyfin remains compelling.

Its advantages include:

- Dedicated smart TV applications.
- Movie and television metadata.
- Sophisticated codec compatibility handling.
- Direct playback, remuxing and transcoding.
- HDR playback support.
- Extensive subtitle and multichannel audio support. [Jellyfin](https://jellyfin.org/clients/?utm_source=chatgpt.com)


Jellyfin already supports locally hosted user accounts, sign-in and individual library permissions. However, newly created users receive access to all libraries by default unless configured otherwise. [Jellyfin](https://jellyfin.org/docs/general/server/users/adding-managing-users/?utm_source=chatgpt.com)

I would be uncomfortable relying exclusively on that permission model to isolate unrelated customers.

## 4. How I would architect the combined service

You don't need to move or duplicate uploaded media between Nextcloud and Jellyfin.

Both applications can access the same underlying media storage.

```mermaid
flowchart TD
    A[Customer] --> B[Nextcloud]
    B --> C[Private storage]
    C --> D[Documents]
    C --> E[Photos]
    C --> F[Movies and TV]
    C --> G[Music]
    E --> H[Memories]
    G --> I[Music]
    F --> J[Folder Video Player]
    F -->|Read-only access| K[Optional Jellyfin instance]
    K --> L[Smart TV and native clients]
```

Nextcloud supports external storage directories with automatic username substitution. Jellyfin supports read-only access to media directories. [Nextcloud 35 Administration Manual](https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/external_storage_configuration_gui.html?utm_source=chatgpt.com)

For your Fedora infrastructure, I would consider:

| Component | Recommendation |
|---|---|
| Operating system | Fedora Server |
| Containers | Rootless Podman |
| Storage | Btrfs subvolumes per customer |
| Authentication | Authentik, if centralized identity becomes necessary |
| Primary application | Nextcloud |
| Database | PostgreSQL |
| Cache and locking | Redis |
| Media processing | FFmpeg with hardware acceleration |
| Advanced streaming | Optional Jellyfin instance per customer or household |

Nextcloud would manage uploads, downloads and sharing. Jellyfin would receive read-only access exclusively to the customer's designated media directories.

This preserves a single copy of each original file. Jellyfin would still require separate permission management and client integration.

## 5. Two other alternatives worth evaluating

### [FileBrowser Quantum](https://filebrowserquantum.com/)

A lightweight, Apache-licensed file management platform offering:

- Automatically provisioned user directories.
- User and group access controls.
- Storage quotas.
- File sharing.
- Integrated video and music players.
- Subtitle support.

Its video playback depends on browser codec compatibility, which limits its suitability as a comprehensive Jellyfin replacement. [FileBrowser Quantum Documentation](https://filebrowserquantum.com/en/docs/access-control/access-control-overview/?utm_source=chatgpt.com)

I would consider this if you wanted a smaller foundation for developing your own service.

### [OpenCloud](https://opencloud.eu/)

A modern open-source file storage and collaboration platform with an API-first architecture, organizational workspaces, granular permissions and integrated video playback. [OpenCloud Docs](https://docs.opencloud.eu/docs/admin/resources/faq/?utm_source=chatgpt.com)

I would consider this if file storage and organizational collaboration were your primary objectives.

## 6. Privacy and customer isolation

Given your interest in providing privacy-focused services, I would establish three distinct security boundaries.

- **Customer isolation.** Customers cannot discover unrelated accounts, files, thumbnails, libraries or playback histories.
- **Corporate isolation.** Your company's internal Nextcloud deployment runs separately from customer-facing infrastructure.
- **Administrator privacy.** Customers can optionally maintain end-to-end encrypted document storage.

Nextcloud supports restricting user discovery, sharing and address book visibility by group. These settings require deliberate configuration. [Nextcloud 35 Administration Manual](https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/file_sharing_configuration.html?utm_source=chatgpt.com)

There is also an important architectural tradeoff. **Server-side transcoding requires the server to access decrypted media.** If you want to guarantee that even your company cannot access customer content, you would need client-side media processing. [Ente](https://ente.io/) has an interesting implementation of encrypted video streaming worth studying. [Nextcloud 35 Administration Manual](https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/encryption_configuration.html?utm_source=chatgpt.com)

## 7. Internal company use

You can retain your existing preferences.

- **Thunderbird** for email, calendars and contacts.
- **Signal** for everyday communications.
- **Nextcloud** for document storage and collaboration.
- **Nextcloud Talk** for hosted meetings when needed.

Thunderbird natively supports Nextcloud calendars and contacts through CalDAV and CardDAV. Nextcloud Calendar also integrates directly with Talk for scheduling meetings. [Nextcloud 35 User Manual](https://docs.nextcloud.com/server/stable/user_manual/en/talk/calendar_integration.html?utm_source=chatgpt.com)

## My recommendation

I would proceed in three stages.

1. Deploy Nextcloud with Memories, Music and Folder Video Player.
2. Test customer isolation, concurrent streaming, 4K HEVC MKV playback, subtitles, seeking and mobile compatibility.
3. Develop a dedicated Nextcloud media extension if those existing capabilities prove insufficient.

**If you decide to invest in software development, I would build a Jellyfin-like media application inside Nextcloud.**

That allows you to inherit Nextcloud's established authentication, storage, synchronization, sharing and collaboration infrastructure while concentrating your development efforts on the media experience that differentiates your service.

My assessment is based on the current project documentation. I haven't independently tested these applications together or audited their customer isolation.


Prompt:
> Could we build a Nextcloud app that uses Jellyfin as the backend, allowing users to access all of Jellyfin’s streaming capabilities directly within Nextcloud without having to maintain separate accounts or duplicate functionality?


**Yes. This is the architecture I would recommend for your service.** You could build a relatively lightweight Nextcloud integration that leverages Jellyfin's existing server, web interface and streaming engine without forking either project.

From the customer's perspective, everything would be one platform.

## 1. Proposed architecture

```mermaid
flowchart TD
    U[Customer] --> N[Nextcloud]
    N --> F[Files and Documents]
    N --> C[Calendar and Meetings]
    N --> M[Custom Media App]
    N --> A[Account Management]
    A -->|Single sign-on| J[Jellyfin Server]
    M --> W[Jellyfin Web]
    W --> J
    J --> T[Hardware Transcoding]
    F --> S[(Private User Storage)]
    J -->|Read-only access| S
    TV[Smart TV and Mobile Clients] --> J
```

Nextcloud would manage the overall customer experience. Jellyfin would handle media-specific functionality.

## 2. What already exists

Much of the infrastructure required to accomplish this is already available.

| Component | Existing software |
|---|---|
| Account management | Nextcloud |
| Single sign-on | [Nextcloud OIDC Identity Provider](https://apps.nextcloud.com/apps/oidc) |
| Automatic Jellyfin account creation | [Jellyfin OIDC Plugin](https://github.com/aussierk/jellyfin-plugin-oidc) |
| Media streaming backend | Jellyfin Server |
| Media browsing and playback | [Jellyfin Web](https://github.com/jellyfin/jellyfin-web) |
| Programmatic integration | [Jellyfin TypeScript SDK](https://typescript-sdk.jellyfin.org/) |
| File storage and sharing | Nextcloud Files |
| Hardware transcoding | Jellyfin FFmpeg |

The OIDC plugin is particularly interesting because it already supports automatic account provisioning, group-based library permissions, identity mapping and centralized session revocation. [GitHub](https://github.com/aussierk/jellyfin-plugin-oidc?utm_source=chatgpt.com)

## 3. How authentication would work

Nextcloud itself can function as the identity provider, potentially eliminating the need to host another service such as Authentik or Keycloak.

The process would be:

1. A customer creates an account with your service.
2. Nextcloud authenticates the customer.
3. The customer opens the Media application.
4. Jellyfin authenticates through Nextcloud using OpenID Connect.
5. Jellyfin automatically provisions or retrieves the associated user profile.
6. The customer's media library appears.

The customer would have:

- One username.
- One password.
- One registration process.
- One account management interface.
- One multifactor authentication configuration.

Technically, Jellyfin would still maintain an internal user record for playback history, preferences, permissions and favorites. The customer would never need to manage it independently.

## 4. Two ways to build the Nextcloud app

### Option A — Embed Jellyfin Web

**This is where I would start.**

Jellyfin already maintains a standalone web frontend that communicates with its backend. Nextcloud supports embedding external web applications. [Official Web Client · GitHub](https://github.com/jellyfin/jellyfin-web?utm_source=chatgpt.com)

We could build a Nextcloud Media app that loads Jellyfin Web within the Nextcloud interface, handles authentication and applies consistent branding.

This would preserve Jellyfin's existing web functionality, including:

- Movie and television libraries.
- Continue Watching.
- Playback history.
- Metadata and artwork.
- Audio track selection.
- Subtitles.
- Quality selection.
- Direct Play.
- Remuxing.
- Hardware-accelerated transcoding.

The main engineering challenges would involve secure embedding, browser authentication, fullscreen playback, session management and consistent styling.

### Option B — Build a native Nextcloud frontend

We could instead build a dedicated Nextcloud interface using Jellyfin's existing API and TypeScript SDK.

This would provide considerably more control over the customer experience.

For example, a customer could right-click an uploaded MKV file within Nextcloud Files and select **Play in Media**. Nextcloud explicitly supports registering custom file actions. [Nextcloud 35 Developer Manual](https://docs.nextcloud.com/server/stable/developer_manual/release_notes/previous/upgrade_to_28.html?utm_source=chatgpt.com)

However, we would assume responsibility for implementing parts of the playback client, including device capability negotiation, streaming controls and playback reporting. Jellyfin exposes the necessary APIs. [@jellyfin/sdk](https://typescript-sdk.jellyfin.org/classes/generated-client.SessionApi.html?utm_source=chatgpt.com)

| Consideration | Embedded Jellyfin Web | Custom frontend |
|---|---|---|
| Development effort | Low–moderate | High |
| Existing feature coverage | Near-complete web experience | Incremental |
| Branding flexibility | Moderate | Complete |
| Nextcloud integration | Moderate | Extensive |
| Maintenance burden | Lower | Higher |
| Streaming backend duplication | None | None |

I would eventually pursue a hybrid approach, developing native Nextcloud features while retaining Jellyfin's existing playback capabilities wherever practical.

## 5. Storage without duplication

Each customer could have a dedicated Btrfs subvolume containing folders such as:

```text
Documents/
Pictures/
Music/
Movies/
TV Shows/
Personal Videos/
```

Nextcloud would have read/write access to the customer's storage. Jellyfin would receive read-only access exclusively to designated media directories.

When a customer uploads a movie, Jellyfin's filesystem monitoring can automatically detect and index it. [Jellyfin](https://jellyfin.org/docs/general/administration/troubleshooting.html/?utm_source=chatgpt.com)

There would be no need to transfer, synchronize or duplicate the original media files. Metadata, artwork and temporary transcoding data would consume additional storage.

## 6. Customer isolation

This is the part I would devote the most engineering attention to.

For your intended hosted service, I would initially favor a shared Nextcloud deployment with isolated, rootless Podman Jellyfin containers per customer or household.

Each Jellyfin instance would have access only to its associated customer's media.

We would also need to ensure:

- Customers cannot authenticate against another customer's Jellyfin instance.
- Disabling a Nextcloud account terminates its Jellyfin access.
- Logging out prevents subsequent users of the same device from accessing previous sessions.
- Revoking shared media permissions also revokes streaming access.
- Sharing one video never inadvertently exposes an entire library.

Nextcloud file-sharing permissions and Jellyfin library permissions are independent. Our integration would need to reconcile them explicitly.

## 7. Smart TV and mobile applications

An additional advantage of this architecture is that customers could continue using existing Jellyfin applications on supported televisions and mobile devices.

Jellyfin's Quick Connect functionality allows users to authorize another device through an already authenticated client without entering their credentials on that device. [Jellyfin](https://jellyfin.org/docs/general/server/quick-connect/?utm_source=chatgpt.com)

We could integrate that authorization process into our Nextcloud Media app.

## My recommendation

I would structure the development around three components:

- **Nextcloud Media app** — customer-facing integration, navigation and file actions.
- **Jellyfin authentication integration** — automatic provisioning, permissions and session management.
- **Infrastructure management service** — storage allocation, container provisioning and resource management.

We could retain both upstream projects and continue receiving their improvements and security updates.

**The software we would be developing is primarily the integration between Nextcloud and Jellyfin.** Neither the cloud storage platform nor the streaming engine needs to be rebuilt.

The exact combination of OIDC plugins, embedded playback and automatic session revocation still needs a working prototype to verify compatibility and customer isolation.
