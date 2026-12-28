<?php

declare(strict_types=1);

namespace OCA\MDMedia\Listener;

use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IUserManager;
use OCP\Share\Events\BeforeShareDeletedEvent;
use OCP\Share\Events\ShareDeletedEvent;

/** @implements IEventListener<BeforeShareDeletedEvent|ShareDeletedEvent> */
final class SharePermissionListener implements IEventListener {
	/** @var array<string, array{string, string}> */
	private array $operations = [];

	public function __construct(
		private IConfig $config,
		private IUserManager $users,
		private IGroupManager $groups,
	) {
	}

	public function handle(Event $event): void {
		if (!$event instanceof BeforeShareDeletedEvent && !$event instanceof ShareDeletedEvent) {
			return;
		}
		$socket = $this->config->getSystemValueString('mdmedia.event_socket', '');
		if ($socket === '') {
			return;
		}

		$share = $event->getShare();
		$shareId = $share->getFullId();
		if ($event instanceof ShareDeletedEvent) {
			if (isset($this->operations[$shareId])) {
				[$household, $operation] = $this->operations[$shareId];
				$this->send($socket, $household . '/end', ['operation' => $operation]);
				unset($this->operations[$shareId]);
			}
			return;
		}

		$ownerId = $share->getShareOwner();
		$owner = is_string($ownerId) ? $this->users->get($ownerId) : null;
		if ($owner === null) {
			return;
		}
		$origins = json_decode($this->config->getAppValue('mdmedia', 'household_origins', '{}'), true);
		if (!is_array($origins)) {
			throw new \RuntimeException('Media household membership is unavailable.');
		}
		$households = array_intersect($this->groups->getUserGroupIds($owner), array_keys($origins));
		if ($households === []) {
			return;
		}
		if (count($households) !== 1) {
			throw new \RuntimeException('Media household membership is ambiguous.');
		}
		$household = reset($households);
		$result = $this->send($socket, $household . '/begin', []);
		$operation = $result['operation'] ?? '';
		if (!is_string($operation) || !preg_match('/^[a-f0-9]{48}$/D', $operation)) {
			throw new \RuntimeException('Media permission invalidation could not be confirmed.');
		}
		$this->operations[$shareId] = [$household, $operation];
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
