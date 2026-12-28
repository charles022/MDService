<?php

declare(strict_types=1);

namespace OCA\MDMedia\Listener;

use OCA\Files\Event\LoadAdditionalScriptsEvent;
use OCP\EventDispatcher\Event;
use OCP\EventDispatcher\IEventListener;
use OCP\Util;

/** @implements IEventListener<LoadAdditionalScriptsEvent> */
final class LoadFilesAction implements IEventListener {
	public function handle(Event $event): void {
		if ($event instanceof LoadAdditionalScriptsEvent) {
			Util::addInitScript('mdmedia', 'files-action');
		}
	}
}
