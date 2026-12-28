<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\Files\Events\BeforeFileSystemSetupEvent;
use OCP\Files\NotEnoughSpaceException;
use OCP\Files\Storage\IStorage;
use OCP\IConfig;
use RecursiveDirectoryIterator;
use RecursiveIteratorIterator;

/** @implements IEventListener<BeforeFileSystemSetupEvent> */
final class StorageBudget implements IEventListener {
	public function __construct(private Registry $registry, private IConfig $config) {
	}

	public function handle(Event $event): void {
		if (!$event instanceof BeforeFileSystemSetupEvent) {
			return;
		}
		$event->addStorageWrapper(PooledStorage::class, function (string $mount, IStorage $storage): IStorage {
			if (!preg_match('/^home::(member-[0-9a-f]{12,24})$/D', $storage->getId(), $match)) {
				return $storage;
			}
			return new PooledStorage($storage, $this, $match[1]);
		}, 10);
	}

	// Count unfinished uploads, versions, trash and retained former members
	// against the same pool. The projection is outside each user's home.
	public function available(array $house): int {
		$reserveFile = $this->config->getSystemValueString('mdmedia.storage_reserve', '/budget/reserve');
		$raw = is_readable($reserveFile) ? trim((string)file_get_contents($reserveFile)) : '';
		$reserve = ctype_digit($raw) ? max(128 << 30, (int)$raw) : Registry::LIVE_BYTES + (128 << 30);
		// Read reservations before scanning. A writer finishing during the scan
		// may be counted twice briefly, but can never disappear from both.
		$reserved = 0;
		$pool = $house['bytes'];
		$leases = glob($this->registry->directory . '/write-*');
		if ($leases === false) {
			throw new NotEnoughSpaceException();
		}
		foreach ($leases as $path) {
			$file = fopen($path, 'r');
			if (!$file) {
				throw new NotEnoughSpaceException();
			}
			if (flock($file, LOCK_EX | LOCK_NB)) {
				// Even after a worker crash, a closed descriptor releases its reservation.
				unlink($path);
			} else {
				[$id, $bytes] = json_decode(stream_get_contents($file), true, flags: JSON_THROW_ON_ERROR);
				$reserved += $bytes;
				if ($id === $house['id']) {
					$pool -= $bytes;
				}
			}
			fclose($file);
		}
		$free = (int)disk_free_space($this->registry->data) - $reserve - $reserved;
		clearstatcache();
		foreach ($house['members'] as $uid => $state) {
			$path = $this->registry->data . '/' . $uid;
			if (!is_dir($path)) {
				continue;
			}
			$files = new RecursiveDirectoryIterator($path, RecursiveDirectoryIterator::SKIP_DOTS);
			foreach (new RecursiveIteratorIterator($files) as $file) {
				if ($file->isLink()) {
					throw new NotEnoughSpaceException();
				}
				$pool -= $file->getSize();
			}
		}
		return max(0, min($pool, $free));
	}

	/** Keep the returned handle open for the duration of the write. */
	public function reserve(string $uid, ?int $bytes = 0): array {
		$guard = $this->registry->budgetLock();
		try {
			$house = $this->registry->household($uid);
			$free = $house['members'][$uid] === 'active' ? $this->available($house) : 0;
			$bytes ??= $free;
			if ($bytes < 0 || $bytes > $free) {
				throw new NotEnoughSpaceException();
			}
			if (!$bytes) {
				return [null, $free];
			}
			$lease = fopen($this->registry->directory . '/write-' . bin2hex(random_bytes(16)), 'x');
			$entry = json_encode([$house['id'], $bytes], JSON_THROW_ON_ERROR);
			if (!$lease || !flock($lease, LOCK_EX) || fwrite($lease, $entry) !== strlen($entry) || !fflush($lease)) {
				throw new NotEnoughSpaceException();
			}
			return [$lease, $free];
		} catch (\DomainException) {
			throw new NotEnoughSpaceException();
		} finally {
			fclose($guard);
		}
	}
}
