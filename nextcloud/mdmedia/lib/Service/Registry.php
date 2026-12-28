<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use OCP\IConfig;
use RuntimeException;

/** Account state belongs to the same snapshot and permissions boundary as Files. */
final class Registry {
	public const LIVE_BYTES = 1 << 40;
	public readonly string $data;
	public readonly string $directory;

	public function __construct(IConfig $config) {
		$this->data = $config->getSystemValueString('datadirectory');
		$this->directory = $this->data . '/.mdmedia';
	}

	public function read(): array {
		$path = $this->directory . '/accounts.json';
		if (!is_file($path)) {
			return [];
		}
		return json_decode(file_get_contents($path), true, flags: JSON_THROW_ON_ERROR);
	}

	/** Hold this handle until the quota decision and its publication complete. */
	public function budgetLock() {
		$guard = fopen($this->directory . '/budget.lock', 'c');
		if (!$guard || !flock($guard, LOCK_EX)) {
			throw new RuntimeException('Could not lock storage budget.');
		}
		return $guard;
	}

	public function change(callable $mutation, bool $guardWrites = false, ?callable $afterCommit = null): mixed {
		if (!is_dir($this->directory) && !@mkdir($this->directory, 0700) && !is_dir($this->directory)) {
			throw new RuntimeException('Could not initialize account storage.');
		}
		$lock = fopen($this->directory . '/accounts.lock', 'c');
		if (!$lock || !flock($lock, LOCK_EX)) {
			throw new RuntimeException('Could not lock account storage.');
		}
		try {
			if ($guardWrites) {
				$guard = $this->budgetLock();
			}
			$houses = $this->read();
			$result = $mutation($houses);
			$data = json_encode($houses, JSON_THROW_ON_ERROR);
			$path = $this->directory . '/accounts.new';
			$file = fopen($path, 'wb');
			if (!$file || fwrite($file, $data) !== strlen($data) || !fsync($file)
				|| !rename($path, $this->directory . '/accounts.json') || !fsync(fopen($this->directory, 'r'))) {
				throw new RuntimeException('Could not persist account state.');
			}
			// Activate only after the record is durable, still serialized with
			// concurrent suspension and removal.
			if ($afterCommit !== null) {
				$afterCommit($result);
			}
			return $result;
		} finally {
			fclose($lock);
		}
	}

	public function household(string $uid): array {
		foreach ($this->read() as $id => $house) {
			if (isset($house['members'][$uid])) {
				return ['id' => $id] + $house;
			}
		}
		throw new \DomainException('This account is not in a managed household.');
	}
}
