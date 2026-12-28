<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IUserManager;
use OCP\Share\IShare;

final class MediaEvents {
	private array $pending = [];

	public function __construct(
		private IConfig $config,
		private IUserManager $users,
		private IGroupManager $groups,
	) {
	}

	public function household(string $uid): ?string {
		$user = $this->users->get($uid);
		if ($user === null) {
			return null;
		}
		$origins = json_decode($this->config->getAppValue('mdmedia', 'household_origins', '{}'), true, flags: JSON_THROW_ON_ERROR);
		$matches = array_intersect($this->groups->getUserGroupIds($user), array_keys($origins));
		if (count($matches) > 1) {
			throw new \RuntimeException('Media household membership is ambiguous.');
		}
		return $matches ? reset($matches) : null;
	}

	public function share(IShare $share, bool $existing = false): void {
		$owner = (string)$share->getShareOwner();
		$id = $this->household($owner);
		if ($id !== null) {
			$individual = $share->getShareType() === IShare::TYPE_USER;
			$scope = $individual && $existing ? $share->getFullId() : '';
			if (!preg_match('/^ocinternal:[0-9]+$/D', $scope)) {
				$scope = '';
			}
			$this->changing($id, $individual ? [$share->getSharedWith()] : [], '', $scope);
		}
	}

	public function source(string $uid): void {
		$id = $this->household($uid);
		if ($id !== null) {
			$this->changing($id, [], $uid);
		}
	}

	// Coalesce repeated events during one request. A crash before the end ACK
	// leaves the durable barrier closed until the operator verifies quiescence.
	public function changing(string $household, array $members = [], string $source = '', string $share = ''): void {
		$socket = $this->config->getSystemValueString('mdmedia.event_socket', '');
		$key = json_encode([$household, $members, $source, $share], JSON_THROW_ON_ERROR);
		if ($socket === '' || isset($this->pending[$key])) {
			return;
		}
		$result = $this->send($socket, $household . '/begin', ['members' => $members, 'source' => $source, 'share' => $share]);
		$operation = $result['operation'] ?? '';
		if (!is_string($operation) || !preg_match('/^[a-f0-9]{48}$/D', $operation)) {
			throw new \RuntimeException('Media permission invalidation could not be confirmed.');
		}
		$this->pending[$key] = true;
		register_shutdown_function(function () use ($socket, $household, $operation): void {
			$this->send($socket, $household . '/end', ['operation' => $operation]);
		});
	}

	private function send(string $socket, string $route, array $body): array {
		if (!preg_match('~^[a-z][a-z0-9-]{1,63}/(?:begin|end)$~D', $route)) {
			throw new \RuntimeException('Media household identifier is unavailable.');
		}
		$curl = curl_init('http://localhost/households/' . $route);
		curl_setopt_array($curl, [
			CURLOPT_UNIX_SOCKET_PATH => $socket,
			CURLOPT_PROXY => '',
			CURLOPT_POST => true,
			CURLOPT_HTTPHEADER => ['Content-Type: application/json'],
			CURLOPT_POSTFIELDS => json_encode($body, JSON_THROW_ON_ERROR),
			CURLOPT_RETURNTRANSFER => true,
			CURLOPT_CONNECTTIMEOUT_MS => 800,
			CURLOPT_TIMEOUT_MS => 1500,
		]);
		$response = curl_exec($curl);
		if (!is_string($response) || curl_getinfo($curl, CURLINFO_RESPONSE_CODE) !== 200) {
			throw new \RuntimeException('Media permission invalidation service is unavailable.');
		}
		return json_decode($response, true, flags: JSON_THROW_ON_ERROR);
	}
}
