<?php

declare(strict_types=1);

namespace OCA\MDMedia\AppInfo;

use OCA\Files\Event\LoadAdditionalScriptsEvent;
use OCA\MDMedia\Listener\LoadFilesAction;
use OCA\MDMedia\Listener\SharePermissionListener;
use OCP\AppFramework\App;
use OCP\AppFramework\Bootstrap\IBootContext;
use OCP\AppFramework\Bootstrap\IBootstrap;
use OCP\AppFramework\Bootstrap\IRegistrationContext;
use OCP\Share\Events\BeforeShareDeletedEvent;
use OCP\Share\Events\ShareDeletedEvent;

final class Application extends App implements IBootstrap {
	public function __construct() {
		parent::__construct('mdmedia');
	}

	public function register(IRegistrationContext $context): void {
		$context->registerEventListener(LoadAdditionalScriptsEvent::class, LoadFilesAction::class);
		$context->registerEventListener(BeforeShareDeletedEvent::class, SharePermissionListener::class);
		$context->registerEventListener(ShareDeletedEvent::class, SharePermissionListener::class);
	}

	public function boot(IBootContext $context): void {
	}
}
