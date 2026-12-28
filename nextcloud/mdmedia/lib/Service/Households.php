<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use DomainException;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IUser;
use OCP\IUserManager;
use OCP\Share\IManager;
use OCP\Share\IShare;
use RuntimeException;

final class Households {
	public const CATEGORIES = ['Movies', 'TV Shows', 'Music', 'Pictures', 'Personal Videos', 'Camera Uploads', 'Shared'];

	public function __construct(
		private Registry $registry,
		private StorageBudget $budget,
		private IConfig $config,
		private IGroupManager $groups,
		private IUserManager $users,
		private IManager $shares,
		private MediaEvents $events,
		private Devices $devices,
	) {
	}

	public function create(string $id, string $origin, int $bytes, int $seats, int $streams): void {
		if (!preg_match('/^[a-z][a-z0-9-]{0,61}[a-z0-9]$/D', $id) || $id === 'admin' || str_starts_with($id, 'mdm-')
			|| !preg_match('~^https://[a-z0-9-]+(?:\.[a-z0-9-]+)+(?:[:][0-9]{1,5})?$~D', $origin)
			|| $seats < 1 || $streams < 1 || $bytes < 1 || $bytes > Registry::LIVE_BYTES) {
			throw new DomainException('Invalid household, HTTPS origin or limits.');
		}
		$this->registry->change(function (array &$houses) use ($id, $origin, $bytes, $seats, $streams): void {
			$previous = $houses[$id] ?? null;
			if ($previous === null && $this->groups->groupExists($id)) {
				throw new DomainException('Choose an unused household identifier.');
			}
			if ($previous) {
				$pending = array_filter($previous['invites'], static fn (array $entry) => $entry['expires'] > time());
				if ($previous['origin'] !== $origin || self::seatsUsed($previous) + count($pending) > $seats) {
					throw new DomainException('Origin cannot change. Retain enough seats for members and pending invitations.');
				}
				$decrease = $previous['bytes'] - $bytes;
				if ($decrease > 0 && $decrease > $this->budget->available(['id' => $id] + $previous)) {
					throw new DomainException('The smaller pool cannot cover retained files, pending writes or disk reserves.');
				}
			}
			$houses[$id] = compact('origin', 'bytes', 'seats', 'streams') + ($previous ?? ['members' => [], 'invites' => []]);
			$origins = array_column($houses, 'origin');
			if (count(array_unique($origins)) !== count($origins) || array_sum(array_column($houses, 'bytes')) > Registry::LIVE_BYTES) {
				throw new DomainException('Duplicate origin or allocation exceeds 1 TiB.');
			}
			if (!$this->groups->get($id) && !$this->groups->createGroup($id)) {
				throw new RuntimeException('Group creation failed.');
			}
			$origins = array_map(static fn (array $house) => $house['origin'], $houses);
			$this->config->setAppValue('mdmedia', 'household_origins', json_encode($origins, JSON_THROW_ON_ERROR));
		}, guardWrites: true);
	}

	public static function seatsUsed(array $house): int {
		return count(array_filter($house['members'], static fn (string $state) => $state !== 'removed'));
	}

	public function update(string $id, string $uid, string $action, ?string $actor = null): void {
		$this->registry->change(function (array &$houses) use ($id, $uid, $action, $actor): ?IUser {
			$house = $houses[$id] ?? [];
			if (!isset($house['members'][$uid]) || !in_array($action, ['suspend', 'remove', 'resume'], true)
				|| ($actor !== null && (($house['owner'] ?? '') !== $actor || $actor === $uid || $house['members'][$actor] !== 'active'))) {
				throw new DomainException('Only the household owner can manage members.');
			}
			$user = $this->users->get($uid);
			$group = $this->groups->get($id);
			if (!$user || !$group || $house['members'][$uid] === 'removed') {
				throw new DomainException('Membership unavailable.');
			}
			$this->events->changing($id, [$uid]);
			if ($action === 'resume') {
				if ($house['members'][$uid] !== 'suspended' || !$group->inGroup($user)) {
					throw new DomainException('Only suspended members can be resumed.');
				}
				$this->devices->revokeAll($uid);
				$houses[$id]['members'][$uid] = 'active';
				return $user;
			}

			$user->setEnabled(false);
			$this->devices->revokeAll($uid);
			foreach ([IShare::TYPE_USER, IShare::TYPE_GROUP] as $type) {
				foreach ($this->shares->getSharesBy($uid, $type, limit: -1, onlyValid: false) as $share) {
					$this->shares->deleteShare($share);
				}
			}
			if ($action === 'remove') {
				foreach ($this->shares->getSharedWith($uid, IShare::TYPE_USER, limit: -1) as $share) {
					$this->shares->deleteShare($share);
				}
				$group->removeUser($user);
			}
			$houses[$id]['members'][$uid] = $action === 'remove' ? 'removed' : 'suspended';
			if (($house['owner'] ?? '') === $uid) {
				$houses[$id]['invites'] = [];
				if ($action === 'remove') {
					unset($houses[$id]['owner']);
				}
			}
			return null;
		}, afterCommit: static function (?IUser $resumed): void {
			$resumed?->setEnabled(true);
		});
	}

	public function categories(string $uid, array $selected): void {
		$house = $this->registry->household($uid);
		$this->events->changing($house['id'], [$uid]);
		$categories = array_values(array_intersect(self::CATEGORIES, $selected));
		$this->config->setUserValue($uid, 'mdmedia', 'categories', json_encode($categories, JSON_THROW_ON_ERROR));
	}
}
