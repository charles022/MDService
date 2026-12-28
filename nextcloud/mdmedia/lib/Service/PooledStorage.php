<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use OC\Files\Storage\Wrapper\Wrapper;
use OC\Files\Stream\Quota;
use OCP\Files\NotEnoughSpaceException;
use OCP\Files\Storage\IStorage;

/** Apply the pool inside Files, including shared destinations and DAV staging. */
final class PooledStorage extends Wrapper {
	public function __construct(IStorage $storage, private StorageBudget $budget, private string $uid) {
		parent::__construct(['storage' => $storage]);
	}

	public function free_space(string $path): int|float|false {
		return $this->budget->reserve($this->uid)[1];
	}

	public function mkdir(string $path): bool {
		// Nextcloud initializes empty home roots before membership is assigned.
		if (!in_array(trim($path, '/'), ['', 'files'], true)) {
			$lease = $this->budget->reserve($this->uid, 4096);
		}
		return parent::mkdir($path);
	}

	public function touch(string $path, ?int $mtime = null): bool {
		if (!$this->file_exists($path)) {
			$lease = $this->budget->reserve($this->uid, 4096);
		}
		return parent::touch($path, $mtime);
	}

	public function file_put_contents(string $path, mixed $data): int|float|false {
		$lease = $this->budget->reserve($this->uid, strlen($data));
		return parent::file_put_contents($path, $data);
	}

	public function writeStream(string $path, $stream, ?int $size = null): int {
		[$lease, $free] = $this->budget->reserve($this->uid, $size);
		$target = parent::fopen($path, 'wb');
		if (!$target) {
			throw new NotEnoughSpaceException();
		}
		try {
			$count = stream_copy_to_stream($stream, $target, $size ?? $free);
			if ($count === false || fread($stream, 1) !== '') {
				throw new NotEnoughSpaceException();
			}
			return $count;
		} finally {
			fclose($target);
			fclose($stream);
		}
	}

	public function fopen(string $path, string $mode) {
		if (in_array($mode, ['r', 'rb'], true)) {
			return parent::fopen($path, $mode);
		}
		[$lease, $free] = $this->budget->reserve($this->uid, null);
		if (!$free) {
			return false;
		}
		$stream = parent::fopen($path, $mode);
		if (!$stream) {
			return false;
		}
		return \Icewind\Streams\CallbackWrapper::wrap(Quota::wrap($stream, $free), null, null, static function () use ($lease): void {
			fclose($lease);
		});
	}

	private function reserveCopy(IStorage $storage, string $source): array {
		$size = $storage->filesize($source);
		if ($storage->is_dir($source)) {
			$entry = $storage->getCache()->get($source);
			$size = $entry ? $entry->getSize() : false;
		}
		if (!is_int($size)) {
			throw new NotEnoughSpaceException();
		}
		return $this->budget->reserve($this->uid, $size);
	}

	public function copy(string $source, string $target): bool {
		$lease = $this->reserveCopy($this, $source);
		return parent::copy($source, $target);
	}

	public function copyFromStorage(IStorage $sourceStorage, string $sourceInternalPath, string $targetInternalPath): bool {
		if ($sourceStorage === $this) {
			return $this->copy($sourceInternalPath, $targetInternalPath);
		}
		$lease = $this->reserveCopy($sourceStorage, $sourceInternalPath);
		return parent::copyFromStorage($sourceStorage, $sourceInternalPath, $targetInternalPath);
	}

	public function moveFromStorage(IStorage $sourceStorage, string $sourceInternalPath, string $targetInternalPath): bool {
		if ($sourceStorage->getId() !== $this->getId()) {
			$lease = $this->reserveCopy($sourceStorage, $sourceInternalPath);
		}
		return parent::moveFromStorage($sourceStorage, $sourceInternalPath, $targetInternalPath);
	}
}
