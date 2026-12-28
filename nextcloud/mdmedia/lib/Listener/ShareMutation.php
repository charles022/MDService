<?php

declare(strict_types=1);

namespace OCA\MDMedia\Listener;

use OCA\Files_Sharing\Controller\ShareAPIController;
use OCA\MDMedia\Service\MediaEvents;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Middleware;
use OCP\IRequest;
use OCP\IUserSession;
use OCP\Share\Exceptions\ShareNotFound;
use OCP\Share\IManager;

// Nextcloud 35 has no before-update event. Its share dispatcher also catches
// listener exceptions. Gate OCS edits before they can reach the controller.
final class ShareMutation extends Middleware {
	public function __construct(
		private MediaEvents $events,
		private IManager $shares,
		private IUserSession $session,
		private IRequest $request,
	) {
	}

	public function beforeController(Controller $controller, string $methodName): void {
		if (!$controller instanceof ShareAPIController || !in_array($methodName, ['deleteShare', 'updateShare', 'acceptShare'], true)) {
			return;
		}
		$user = $this->session->getUser();
		if ($user === null) {
			return;
		}
		try {
			$share = $this->shares->getShareById('ocinternal:' . $this->request->getParam('id'), $user->getUID());
		} catch (ShareNotFound) {
			return;
		}
		if (in_array($user->getUID(), [$share->getShareOwner(), $share->getSharedWith(), $share->getSharedBy()], true)) {
			$this->events->share($share, $methodName === 'deleteShare');
		}
	}
}
