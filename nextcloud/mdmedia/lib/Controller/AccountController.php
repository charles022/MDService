<?php

declare(strict_types=1);

namespace OCA\MDMedia\Controller;

use DomainException;
use OC\Security\CSRF\CsrfTokenManager;
use OCA\MDMedia\Service\Devices;
use OCA\MDMedia\Service\Households;
use OCA\MDMedia\Service\Invitations;
use OCA\MDMedia\Service\Registry;
use OCP\AppFramework\Controller;
use OCP\AppFramework\Http\Attribute\AnonRateLimit;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\Attribute\PublicPage;
use OCP\AppFramework\Http\Attribute\UserRateLimit;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\AppFramework\Http\TemplateResponse;
use OCP\IConfig;
use OCP\IRequest;
use OCP\IURLGenerator;
use OCP\IUserManager;
use OCP\IUserSession;

final class AccountController extends Controller {
	public function __construct(
		IRequest $request,
		private IUserSession $session,
		private IUserManager $users,
		private IURLGenerator $urls,
		private IConfig $config,
		private CsrfTokenManager $csrf,
		private Registry $registry,
		private Devices $devices,
		private Invitations $invites,
		private Households $houses,
	) {
		parent::__construct('mdmedia', $request);
	}

	private function page(string $name, array $params, int $status = 200): TemplateResponse {
		$params['token'] = $this->csrf->getToken()->getEncryptedValue();
		$params['media'] = $this->urls->linkToRoute('mdmedia.media.index');
		$params['login'] = $this->urls->linkToRoute('core.login.showLoginForm');
		return new TemplateResponse('mdmedia', $name, $params,
			$name === 'join' ? TemplateResponse::RENDER_AS_GUEST : TemplateResponse::RENDER_AS_USER, $status,
			['Cache-Control' => 'no-store', 'Referrer-Policy' => 'no-referrer']);
	}

	#[PublicPage]
	#[NoCSRFRequired]
	public function join(): TemplateResponse {
		return $this->page('join', []);
	}

	#[PublicPage]
	#[AnonRateLimit(limit: 12, period: 600)]
	#[UserRateLimit(limit: 12, period: 600)]
	public function enroll(string $code = '', string $password = '', string $continuation = '', string $otp = ''): TemplateResponse {
		try {
			if ($continuation !== '') {
				return $this->page('join', ['codes' => $this->invites->confirm($continuation, $otp)]);
			}
			return $this->page('join', $this->invites->redeem($code, $password));
		} catch (DomainException $error) {
			return $this->page('join', ['error' => $error->getMessage(), 'continuation' => $continuation], 400);
		} catch (\Throwable) {
			return $this->page('join', ['error' => 'Could not finish setup. Contact your operator before trying again.'], 503);
		}
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	public function settings(): TemplateResponse {
		return $this->overview();
	}

	private function overview(?string $notice = null, int $status = 200): TemplateResponse {
		$uid = $this->session->getUser()->getUID();
		try {
			$devices = $this->devices->paired($uid);
		} catch (\Throwable) {
			$devices = null;
		}
		$members = [];
		$limits = null;
		try {
			$house = $this->registry->household($uid);
			$limits = ['allocated' => \OCP\Util::humanFileSize($house['bytes']), 'seats' => $house['seats'],
				'used' => Households::seatsUsed($house), 'streams' => $house['streams']];
			if (($house['owner'] ?? '') === $uid && $house['members'][$uid] === 'active') {
				foreach ($house['members'] as $id => $state) {
					if ($state !== 'removed') {
						$members[$id] = ['email' => $this->users->get($id)?->getSystemEMailAddress(), 'state' => $state];
					}
				}
			}
		} catch (DomainException) {
			// Device controls also work for pre-existing application users.
		}
		$categories = Households::CATEGORIES;
		$selected = json_decode($this->config->getUserValue($uid, 'mdmedia', 'categories', 'null'), true) ?? $categories;
		return $this->page('household', compact('devices', 'members', 'uid', 'notice', 'categories', 'selected', 'limits'), $status);
	}

	#[NoAdminRequired]
	#[UserRateLimit(limit: 30, period: 600)]
	public function update(string $action, string $target = '', array $categories = []): TemplateResponse|RedirectResponse {
		$uid = $this->session->getUser()->getUID();
		try {
			switch ($action) {
				case 'signout':
					$this->devices->revokeAll($uid);
					$this->session->logout();
					return new RedirectResponse($this->urls->linkToRoute('core.login.showLoginForm'));
				case 'revoke':
					$this->devices->revoke($uid, $target);
					return $this->overview('Device access revoked.');
				case 'categories':
					$this->houses->categories($uid, $categories);
					return $this->overview('Media selection saved. Indexing may take a few minutes.');
				case 'invite':
					$this->invites->send($this->registry->household($uid)['id'], $target, $uid);
					return $this->overview('Invitation sent. The code expires in 24 hours.');
				default:
					$this->houses->update($this->registry->household($uid)['id'], $target, $action, $uid);
					return $this->overview('Household membership updated.');
			}
		} catch (DomainException $error) {
			return $this->overview($error->getMessage(), 400);
		} catch (\Throwable) {
			return $this->overview('Could not complete this change. Check the account and retry or contact your operator.', 503);
		}
	}
}
