<?php

declare(strict_types=1);

namespace OCA\MDMedia\Listener;

use OCA\MDMedia\Service\MediaEvents;
use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\Files\Events\Node\AbstractNodeEvent;
use OCP\Files\Events\Node\AbstractNodesEvent;
use OCP\Group\Events\BeforeUserAddedEvent;
use OCP\Group\Events\BeforeUserRemovedEvent;
use OCP\User\Events\BeforeUserDeletedEvent;
use OCP\User\Events\UserChangedEvent;

/** @implements IEventListener<Event> */
final class SharePermissionListener implements IEventListener {
	public function __construct(private MediaEvents $events, private \OCP\IConfig $config, private \OCP\Files\Mount\IMountManager $mounts) {
	}

	public function handle(Event $event): void {
		if ($event instanceof AbstractNodesEvent || $event instanceof AbstractNodeEvent) {
			$nodes = $event instanceof AbstractNodesEvent ? [$event->getSource(), $event->getTarget()] : [$event->getNode()];
			foreach ($nodes as $node) {
				if (preg_match('~^/([^/]+)/files(?:/|$)~D', $node->getPath(), $match)) {
					$this->events->source($match[1]);
					$mount = $this->mounts->find($node->getPath());
					if ($mount instanceof \OCA\Files_Sharing\SharedMount) {
						$this->events->source((string)$mount->getShare()->getShareOwner());
					}
				}
			}
		} elseif ($event instanceof BeforeUserAddedEvent || $event instanceof BeforeUserRemovedEvent) {
			$id = $event->getGroup()->getGID();
			$origins = json_decode($this->config->getAppValue('mdmedia', 'household_origins', '{}'), true, flags: JSON_THROW_ON_ERROR);
			if (isset($origins[$id])) {
				$this->events->changing($id, [], $event->getUser()->getUID());
			}
		} elseif ($event instanceof BeforeUserDeletedEvent || $event instanceof UserChangedEvent) {
			if (!$event instanceof UserChangedEvent || $event->getFeature() === 'enabled') {
				$this->events->source($event->getUser()->getUID());
			}
		} elseif (method_exists($event, 'getShare')) {
			$this->events->share($event->getShare(), $event instanceof \OCP\Share\Events\BeforeShareDeletedEvent);
		}
	}
}
