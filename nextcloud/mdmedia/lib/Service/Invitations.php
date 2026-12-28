<?php

declare(strict_types=1);

namespace OCA\MDMedia\Service;

use DomainException;
use OCA\TwoFactorBackupCodes\Service\BackupCodeStorage;
use OCA\TwoFactorTOTP\Service\ITotp;
use OCP\Accounts\IAccountManager;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IURLGenerator;
use OCP\IUserManager;
use OCP\Mail\IMailer;
use OCP\Server;
use RuntimeException;

final class Invitations {
	private const INVALID = 'The code is invalid, expired or already used. Request a new invitation.';

	public function __construct(
		private Registry $registry,
		private IConfig $config,
		private IGroupManager $groups,
		private IUserManager $users,
		private IMailer $mailer,
		private IURLGenerator $urls,
		private IAccountManager $accounts,
		private MediaEvents $events,
	) {
	}

	private function checkEnrollment(): void {
		$gate = $this->config->getSystemValueString('mdmedia.enrollment_gate', '/budget/enrollment-open');
		if (!is_file($gate) || !is_readable($gate) || !$this->config->getSystemValueBool('mdmedia.enrollment', false)
			|| !$this->config->getSystemValueBool('token_auth_enforced', false)
			|| $this->config->getSystemValueBool('allow_user_to_change_email', true)
			|| $this->config->getSystemValue('twofactor_enforced', 'false') !== 'true'
			|| $this->config->getSystemValue('twofactor_enforced_groups', [])
			|| $this->config->getSystemValue('twofactor_enforced_excluded_groups', [])) {
			throw new DomainException('Enrollment is closed.');
		}
	}

	/** Only the local operator can pass a null actor and designate an owner. */
	public function send(string $id, string $email, ?string $actor = null): void {
		$this->checkEnrollment();
		$email = strtolower(trim($email));
		if (!$this->mailer->validateMailAddress($email)) {
			throw new DomainException('Enter a valid email address.');
		}
		$this->registry->change(function (array &$houses) use ($id, $email, $actor): void {
			$house = $houses[$id] ?? null;
			$owner = $actor === null;
			if (!$house || ($owner && isset($house['owner'])) || (!$owner && (($house['owner'] ?? '') !== $actor
				|| ($house['members'][$actor] ?? '') !== 'active'))) {
				throw new DomainException('Invitation is unavailable.');
			}
			$invites = array_filter($house['invites'], static fn (array $entry) =>
				$entry['expires'] > time() && $entry['email'] !== $email && !($entry['owner'] && $owner));
			if (Households::seatsUsed($house) + count($invites) >= $house['seats']) {
				throw new DomainException('All seats are in use or reserved by pending invitations.');
			}
			$code = bin2hex(random_bytes(32));
			$expires = time() + 86400;
			$invites[hash('sha256', $code)] = compact('email', 'owner', 'expires');
			$houses[$id]['invites'] = $invites;
			$url = $this->urls->linkToRouteAbsolute('mdmedia.account.join');
			$message = $this->mailer->createMessage();
			$message->setTo([$email]);
			$message->setSubject('Your invitation to MoranData');
			$message->setPlainBody("Visit $url and enter this private invitation code within 24 hours.\n\n$code\n\n"
				. 'You will need an authenticator app. If you did not expect this invitation, ignore this message.');
			if ($this->mailer->send($message)) {
				throw new RuntimeException('Invitation delivery failed.');
			}
		});
	}

	private function find(array $houses, string $hash, bool $confirming): string {
		foreach ($houses as $id => $house) {
			$invite = $house['invites'][$hash] ?? null;
			if ($invite && $invite['expires'] > time() && isset($invite['uid']) === $confirming
				&& Households::seatsUsed($house) < $house['seats'] && (!$invite['owner'] || !isset($house['owner']))) {
				return $id;
			}
		}
		throw new DomainException(self::INVALID);
	}

	/** Redeem the emailed secret once. A separate short-lived key completes TOTP setup. */
	public function redeem(string $code, #[\SensitiveParameter] string $password): array {
		$this->checkEnrollment();
		if (strlen($password) < 14 || strlen($password) > 512) {
			throw new DomainException('Choose a password between 14 and 512 bytes.');
		}
		$hash = hash('sha256', trim($code));
		return $this->registry->change(function (array &$houses) use ($hash, $password): array {
			$id = $this->find($houses, $hash, false);
			$entry = $houses[$id]['invites'][$hash];
			if ($this->users->getByEmail($entry['email'])) {
				throw new DomainException('This address is already enrolled. Sign in to your account.');
			}
			$uid = 'member-' . bin2hex(random_bytes(12));
			$user = $this->users->createUser($uid, bin2hex(random_bytes(32)));
			if (!$user) {
				throw new RuntimeException('Account creation failed.');
			}
			$user->setEnabled(false);
			if (!$user->setPassword($password)) {
				throw new DomainException('Choose a different password.');
			}
			$secret = Server::get(ITotp::class)->createSecret($user);
			$continuation = bin2hex(random_bytes(32));
			$entry['uid'] = $uid;
			$entry['expires'] = min(time() + 1200, $entry['expires']);
			unset($houses[$id]['invites'][$hash]);
			$houses[$id]['invites'][hash('sha256', $continuation)] = $entry;
			return compact('secret', 'continuation');
		});
	}

	public function confirm(string $continuation, string $otp): array {
		$this->checkEnrollment();
		$hash = hash('sha256', $continuation);
		[, $codes] = $this->registry->change(function (array &$houses) use ($hash, $otp): array {
			$id = $this->find($houses, $hash, true);
			$invite = $houses[$id]['invites'][$hash];
			$uid = $invite['uid'];
			$user = $this->users->get($uid);
			if (!$user || $user->isEnabled() || $this->users->getByEmail($invite['email'])) {
				throw new DomainException(self::INVALID);
			}
			if (!preg_match('/^\d{6}$/D', $otp) || !Server::get(ITotp::class)->enable($user, $otp)) {
				throw new DomainException('Check the six-digit code and try again.');
			}
			$codes = Server::get(BackupCodeStorage::class)->createCodes($user);
			$user->setSystemEMailAddress($invite['email']);
			$account = $this->accounts->getAccount($user);
			$account->getProperty(IAccountManager::PROPERTY_EMAIL)->setValue($invite['email'])->setLocallyVerified(IAccountManager::VERIFIED);
			$this->accounts->updateAccount($account);
			$this->events->changing($id, [$uid]);
			$group = $this->groups->get($id);
			$group->addUser($user);
			if (!$group->inGroup($user)) {
				throw new RuntimeException('Household assignment failed.');
			}
			unset($houses[$id]['invites'][$hash]);
			$houses[$id]['members'][$uid] = 'active';
			if ($invite['owner']) {
				$houses[$id]['owner'] = $uid;
			}
			return [$user, $codes];
		}, afterCommit: static function (array $result): void {
			$result[0]->setEnabled(true);
		});
		return $codes;
	}
}
