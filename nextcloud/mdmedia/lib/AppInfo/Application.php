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
use OCP\Share\Events as Share;
use OCP\Files\Events\Node;

final class Application extends App implements IBootstrap {
	public function __construct() {
		parent::__construct('mdmedia');
	}

	public function register(IRegistrationContext $context): void {
		$context->registerEventListener(LoadAdditionalScriptsEvent::class, LoadFilesAction::class);
		$context->registerEventListener(\OCP\Files\Events\BeforeFileSystemSetupEvent::class, \OCA\MDMedia\Service\StorageBudget::class);
		$context->registerMiddleware(\OCA\MDMedia\Listener\ShareMutation::class, true);
		foreach ([
			Share\BeforeShareDeletedEvent::class, Share\BeforeShareCreatedEvent::class,
			Share\ShareDeletedFromSelfEvent::class, Share\ShareAcceptedEvent::class, Share\ShareMovedEvent::class,
			Node\BeforeNodeCopiedEvent::class, Node\BeforeNodeCreatedEvent::class,
			Node\BeforeNodeDeletedEvent::class, Node\BeforeNodeRenamedEvent::class,
			Node\BeforeNodeWrittenEvent::class, Node\BeforeNodeTouchedEvent::class,
			\OCP\Group\Events\BeforeUserAddedEvent::class, \OCP\Group\Events\BeforeUserRemovedEvent::class,
			\OCP\User\Events\BeforeUserDeletedEvent::class, \OCP\User\Events\UserChangedEvent::class,
		] as $event) {
			$context->registerEventListener($event, SharePermissionListener::class);
		}
	}

	public function boot(IBootContext $context): void {
	}
}
