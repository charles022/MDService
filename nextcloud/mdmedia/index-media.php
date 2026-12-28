<?php

declare(strict_types=1);

// Called only via podman exec as the Nextcloud web user. Keep synchronization
// credentials, the manager control socket and indexing operations out of HTTP.
if (PHP_SAPI !== 'cli') {
	http_response_code(404);
	exit;
}

use OCA\Files_Sharing\SharedMount;
use OCP\Files\File;
use OCP\Files\Folder;
use OCP\Files\IRootFolder;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\Server;
use OCP\Share\IShare;

const CATEGORIES = ['Movies', 'TV Shows', 'Music', 'Pictures', 'Personal Videos', 'Camera Uploads', 'Shared'];

function readableFiles(Folder $directory): Generator {
	foreach ($directory->getDirectoryListing() as $node) {
		if (!$node->isReadable()) {
			continue;
		}
		if ($node instanceof Folder) {
			yield from readableFiles($node);
		} elseif ($node instanceof File) {
			yield $node;
		}
	}
}

function shareAccess(SharedMount $mount, string $uid, string $household, string $owner): ?array {
	foreach ($mount->getGroupedShares() as $share) {
		if (($share->getPermissions() & \OCP\Constants::PERMISSION_READ) === 0
			|| $share->getShareOwner() !== $owner || $share->getSharedBy() !== $owner
			|| $share->getHideDownload() || $share->getAttributes()?->getAttribute('permissions', 'download') === false) {
			continue;
		}
		if (($share->getShareType() === IShare::TYPE_USER && $share->getSharedWith() === $uid)
			|| ($share->getShareType() === IShare::TYPE_GROUP && $share->getSharedWith() === $household)) {
			$deadline = $share->getExpirationDate()?->getTimestamp() ?? 0;
			if (!$deadline || $deadline > time()) {
				return [$deadline, $share->getFullId()];
			}
		}
	}
	return null;
}

function manifest(string $household, array $members, IConfig $config): array {
	$root = Server::get(IRootFolder::class);
	$home = [];
	foreach ($members as $uid => $_) {
		$home[$uid] = $root->getUserFolder($uid);
	}
	$files = [];
	$policies = [];
	$finfo = new finfo(FILEINFO_MIME_TYPE);
	$data = rtrim($config->getSystemValueString('datadirectory'), '/');
	foreach ($home as $uid => $folder) {
		$categories = json_decode($config->getUserValue($uid, 'mdmedia', 'categories', json_encode(CATEGORIES)), true, flags: JSON_THROW_ON_ERROR);
		$requested = json_decode($config->getUserValue($uid, 'mdmedia', 'requested', '[]'), true, flags: JSON_THROW_ON_ERROR);
		$expires = 0;
		$sources = [];
		foreach (readableFiles($folder) as $node) {
			$ext = strtolower($node->getExtension());
			$subtitle = in_array($ext, ['srt', 'ass', 'ssa', 'vtt'], true);
			$kind = match ($ext) {
				'mkv', 'mp4', 'mov', 'webm', 'm4v', 'srt', 'ass', 'ssa', 'vtt' => 'video',
				'flac', 'm4a', 'mp3', 'ogg', 'opus', 'wav' => 'audio',
				'avif', 'gif', 'jpeg', 'jpg', 'png', 'webp' => 'image',
				default => null,
			};
			if (!$kind) {
				continue;
			}
			$owner = $node->getOwner()?->getUID();
			if (!isset($home[$owner])) {
				continue;
			}
			$id = $node->getId();
			$name = ltrim($folder->getRelativePath($node->getPath()), '/');
			$mount = $node->getMountPoint();
			$shareId = '';
			$shared = $mount instanceof SharedMount;
			if ($shared) {
				[$deadline, $shareId] = shareAccess($mount, $uid, $household, $owner) ?? [null, null];
				if ($deadline === null) {
					continue;
				}
				if ($deadline && (!$expires || $deadline < $expires)) {
					$expires = $deadline;
				}
			} elseif ($uid !== $owner) {
				continue;
			}
			$section = $shared ? 'Shared' : explode('/', $name)[0];
			if (in_array($section, ['Camera', 'InstantUpload', 'Instant Upload'], true)) {
				$section = 'Camera Uploads';
			}
			if (!in_array($section, $categories, true) && !in_array($id, $requested, true) && !$subtitle) {
				continue;
			}
			$category = match ($kind) {
				'audio' => 'Music',
				'image' => 'Pictures',
				default => in_array($section, ['Movies', 'TV Shows'], true) ? $section : 'Personal Videos',
			};
			$original = $shared ? $home[$owner]->getFirstNodeById($id) : $node;
			if (!$original instanceof File || !$original->isReadable() || $original->getMountPoint() instanceof SharedMount
				|| !$original->getStorage()->isLocal() || $original->getOwner()?->getUID() !== $owner) {
				continue;
			}
			$relative = $owner . '/files/' . ltrim($home[$owner]->getRelativePath($original->getPath()), '/');
			$path = $data . '/' . $relative;
			if (realpath($path) !== $path || !is_file($path)) {
				continue;
			}
			$mime = $finfo->file($path);
			if (!$subtitle && !str_starts_with($mime, $kind . '/') && !($kind === 'audio' && in_array($mime, ['application/ogg', 'video/mp4'], true))) {
				continue;
			}
			if ($shared) {
				$sources[$owner] = true;
				$name = 'Shared/' . $name;
			} elseif (str_starts_with($name, $category . '/')) {
				$name = substr($name, strlen($category) + 1);
			}
			$files[] = ['ID' => $id, 'Share' => $shareId, 'Source' => 'originals/' . $relative, 'Member' => $uid, 'Category' => $category, 'Name' => $name];
		}
		$policies[$uid] = ['expires' => $expires, 'sources' => array_keys($sources)];
	}
	return ['members' => (object)$policies, 'files' => $files];
}

try {
	define('OC_CONSOLE', true);
	require_once '/var/www/html/lib/base.php';
	\OC_App::loadApps();
	[$script, $mode, $household] = $argv;
	$config = Server::get(IConfig::class);
	$groups = Server::get(IGroupManager::class);
	$origins = json_decode($config->getAppValue('mdmedia', 'household_origins', '{}'), true, flags: JSON_THROW_ON_ERROR);
	if (!isset($origins[$household])) {
		throw new RuntimeException();
	}
	$members = [];
	foreach ($groups->get($household)->getUsers() as $user) {
		$uid = $user->getUID();
		if (!$user->isEnabled()) {
			continue;
		}
		if (!preg_match('/^[a-z][a-z0-9-]{1,63}$/D', $uid) || count(array_intersect($groups->getUserGroupIds($user), array_keys($origins))) !== 1) {
			throw new RuntimeException();
		}
		$members[$uid] = $user;
	}
	if ($mode === 'export') {
		foreach ($members as $uid => $user) {
			$role = 'mdm-' . substr(hash('sha256', $household . '/' . $uid), 0, 24);
			$group = $groups->get($role) ?? $groups->createGroup($role);
			if (!$group->inGroup($user)) {
				$group->addUser($user);
			}
			if (count($group->getUsers()) !== 1 || array_diff(array_filter($groups->getUserGroupIds($user),
				static fn (string $id) => str_starts_with($id, 'mdm-')), [$role])) {
				throw new RuntimeException();
			}
			$config->setUserValue($uid, 'mdmedia', 'state', 'indexing');
		}
		echo json_encode(manifest($household, $members, $config), JSON_THROW_ON_ERROR);
	} elseif ($mode === 'import' || $mode === 'failed') {
		$lookups = $mode === 'import' ? json_decode(stream_get_contents(STDIN), true, flags: JSON_THROW_ON_ERROR) : [];
		foreach ($members as $uid => $user) {
			if ($mode === 'import') {
				$config->setUserValue($uid, 'mdmedia', 'index', json_encode($lookups[$uid] ?? [], JSON_THROW_ON_ERROR));
			}
			$config->setUserValue($uid, 'mdmedia', 'state', $mode === 'failed' ? 'failed' : 'ready');
		}
	} else {
		throw new RuntimeException();
	}
} catch (Throwable $e) {
	fprintf(STDERR, "Nextcloud indexing failed in %s at line %d (%s).\n", basename($e->getFile()), $e->getLine(), $e::class);
	exit(1);
}
