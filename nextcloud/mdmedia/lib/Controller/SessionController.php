<?php

declare(strict_types=1);

namespace OCA\MDMedia\Controller;

use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\DataResponse;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IRequest;
use OCP\IUserSession;

final class SessionController extends Controller {
	public function __construct(
		IRequest $request,
		private IUserSession $session,
		private IGroupManager $groups,
		private IConfig $config,
	) {
		parent::__construct('mdmedia', $request);
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	public function check(): DataResponse {
		$user = $this->session->getUser();
		$origins = json_decode($this->config->getAppValue('mdmedia', 'household_origins', '{}'), true);
		if (!$user?->isEnabled() || !is_array($origins)) {
			return new DataResponse([], 403);
		}
		$groups = array_intersect($this->groups->getUserGroupIds($user), array_keys($origins));
		if (count($groups) !== 1) {
			return new DataResponse([], 403);
		}
		return new DataResponse(['user' => $user->getUID(), 'origin' => $origins[reset($groups)]],
			200, ['Cache-Control' => 'no-store']);
	}
}
