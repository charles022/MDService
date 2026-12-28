<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use OCP\Authentication\Token\IProvider;
use OCP\IConfig;
use RuntimeException;

final class Devices {
	public function __construct(
		private IConfig $config,
		private IProvider $tokens,
	) {
	}

	public function paired(string $uid): array {
		return $this->request('GET', $uid);
	}

	public function revoke(string $uid, string $id): void {
		if (!preg_match('/^[a-zA-Z0-9_-]{1,128}$/D', $id)) {
			throw new \DomainException('Invalid device.');
		}
		$this->request('DELETE', $uid, '/' . $id);
	}

	public function revokeAll(string $uid): void {
		$this->tokens->invalidateTokensOfUser($uid, null);
		$this->request('DELETE', $uid);
	}

	private function request(string $method, string $uid, string $suffix = ''): array {
		$socket = $this->config->getSystemValueString('mdmedia.device_socket', '');
		if ($socket === '') {
			throw new RuntimeException('Device service is not configured.');
		}
		$curl = curl_init('http://localhost/devices/' . rawurlencode($uid) . $suffix);
		curl_setopt_array($curl, [
			CURLOPT_UNIX_SOCKET_PATH => $socket,
			CURLOPT_PROXY => '',
			CURLOPT_CUSTOMREQUEST => $method,
			CURLOPT_RETURNTRANSFER => true,
			CURLOPT_CONNECTTIMEOUT_MS => 800,
			CURLOPT_TIMEOUT_MS => 2000,
		]);
		$response = curl_exec($curl);
		if (!is_string($response) || curl_getinfo($curl, CURLINFO_RESPONSE_CODE) !== 200) {
			throw new RuntimeException('Device service is unavailable.');
		}
		return $method === 'GET' ? json_decode($response, true, flags: JSON_THROW_ON_ERROR) : [];
	}
}
