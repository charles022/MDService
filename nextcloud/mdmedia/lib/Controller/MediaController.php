<?php

declare(strict_types=1);

namespace OCA\MDMedia\Controller;

use OCP\AppFramework\Controller;
use OCP\AppFramework\Http;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\NoCSRFRequired;
use OCP\AppFramework\Http\ContentSecurityPolicy;
use OCP\AppFramework\Http\RedirectResponse;
use OCP\AppFramework\Http\TemplateResponse;
use OCP\Files\File;
use OCP\Files\IRootFolder;
use OCP\Files\NotFoundException;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IRequest;
use OCP\IURLGenerator;
use OCP\IUserSession;

final class MediaController extends Controller {
	public function __construct(
		IRequest $request,
		private IConfig $config,
		private \OCA\MDMedia\Service\MediaEvents $events,
		private IUserSession $session,
		private IGroupManager $groups,
		private IRootFolder $root,
		private IURLGenerator $urls,
	) {
		parent::__construct('mdmedia', $request);
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	public function connect(): RedirectResponse|TemplateResponse {
		$origin = $this->mediaOrigin();
		$user = $this->session->getUser();
		if ($origin === null || $user === null) {
			return $this->page(null, null, 'Media is unavailable for this account.', Http::STATUS_NOT_FOUND);
		}
		$response = new RedirectResponse($origin . '/__mdservice/connect');
		$response->addHeader('X-MDMedia-Connect-User', $user->getUID());
		$response->addHeader('Cache-Control', 'no-store');
		return $response;
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	public function index(): TemplateResponse {
		$origin = $this->mediaOrigin();
		return $this->page($origin, $origin === null ? null : $origin . '/web/index.html');
	}

	#[NoAdminRequired]
	#[NoCSRFRequired]
	public function play(int $fileId): TemplateResponse {
		return $this->resolve($fileId, false);
	}

	#[NoAdminRequired]
	public function enqueue(int $fileId): TemplateResponse|RedirectResponse {
		$result = $this->resolve($fileId, true);
		if ($result->getStatus() === Http::STATUS_NOT_FOUND) {
			return $result;
		}
		return new RedirectResponse($this->urls->linkToRoute('mdmedia.media.play', ['fileId' => $fileId]));
	}

	private function resolve(int $fileId, bool $enqueue): TemplateResponse {
		$origin = $this->mediaOrigin();
		$user = $this->session->getUser();
		if ($origin === null || $user === null || $fileId < 1) {
			return $this->fileUnavailable();
		}
		try {
			$candidates = $this->root->getUserFolder($user->getUID())->getById($fileId);
		} catch (NotFoundException) {
			return $this->fileUnavailable();
		}
		foreach ($candidates as $node) {
			if ($node instanceof File && $node->isReadable() && preg_match('~^(audio|image|video)/~', $node->getMimetype())) {
				$uid = $user->getUID();
				$index = json_decode($this->config->getUserValue($uid, 'mdmedia', 'index', '{}'), true);
				$item = $index[$fileId] ?? '';
				if (!preg_match('/^[0-9a-f]{32}$/D', $item)) {
					$household = $this->events->household($uid);
					if ($enqueue && $household !== null) {
						$this->events->changing($household, [$uid]);
						$requested = json_decode($this->config->getUserValue($uid, 'mdmedia', 'requested', '[]'), true, flags: JSON_THROW_ON_ERROR);
						array_unshift($requested, $fileId);
						$this->config->setUserValue($uid, 'mdmedia', 'requested', json_encode(array_slice(array_values(array_unique($requested)), 0, 50)));
						$this->config->setUserValue($uid, 'mdmedia', 'state', 'indexing');
					}
					$message = match ($this->config->getUserValue($uid, 'mdmedia', 'state', '')) {
						'failed' => 'Indexing failed. Media will retry. Contact the operator if this continues.',
						'ready' => 'This file could not be indexed. Check its format and download permission.',
						default => 'Media is indexing your file. Check again in a moment.',
					};
					return $this->page($origin, null, $message, Http::STATUS_ACCEPTED);
				}
				return $this->page($origin, $origin . '/web/index.html#/details?id=' . $item);
			}
		}
		return $this->fileUnavailable();
	}

	private function fileUnavailable(): TemplateResponse {
		return $this->page(null, null, 'This file is unavailable in Media.', Http::STATUS_NOT_FOUND);
	}

	private function page(?string $origin, ?string $player, ?string $message = null, int $status = Http::STATUS_OK): TemplateResponse {
		$response = new TemplateResponse('mdmedia', 'media', [
			'origin' => $origin,
			'player' => $player,
			'message' => $message,
			'connect' => $this->urls->linkToRoute('mdmedia.media.connect'),
		], TemplateResponse::RENDER_AS_USER, $status);
		if ($origin !== null) {
			$policy = new ContentSecurityPolicy();
			$policy->addAllowedFrameDomain($origin);
			$response->setContentSecurityPolicy($policy);
		}
		$response->addHeader('Cache-Control', 'no-store');
		return $response;
	}

	private function mediaOrigin(): ?string {
		$user = $this->session->getUser();
		if ($user === null || !$user->isEnabled()) {
			return null;
		}

		$origins = json_decode($this->config->getAppValue('mdmedia', 'household_origins', '{}'), true);
		if (!is_array($origins)) {
			return null;
		}
		$eligible = [];
		foreach ($this->groups->getUserGroupIds($user) as $group) {
			$origin = $origins[$group] ?? null;
			if (is_string($origin) && preg_match('~^https://[a-z0-9-]+(?:\.[a-z0-9-]+)+(?:[:][0-9]{1,5})?$~D', $origin)) {
				$eligible[] = $origin;
			}
		}
		return count($eligible) === 1 ? $eligible[0] : null;
	}
}
