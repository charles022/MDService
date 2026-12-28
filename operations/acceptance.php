<?php

declare(strict_types=1);

// Sent to a private Nextcloud CLI only. This file is outside the application
// bundle, never a route, and cannot accept user-selected names from a browser.
use OCA\MDMedia\Service\Devices;
use OCA\MDMedia\Service\Households;
use OCA\MDMedia\Service\Registry;
use OCA\TwoFactorBackupCodes\Service\BackupCodeStorage;
use OCA\TwoFactorTOTP\Service\ITotp;
use OCP\Authentication\Token\IToken;
use OCP\IConfig;
use OCP\IGroupManager;
use OCP\IUserManager;
use OCP\Mail\IMailer;
use OCP\Server;

if (PHP_SAPI !== 'cli') {
	exit(1);
}
require '/var/www/html/lib/base.php';
$input = json_decode(stream_get_contents(STDIN), true, flags: JSON_THROW_ON_ERROR);
$config = Server::get(IConfig::class);
$action = $input['action'];
if (!in_array($action, ['cleanup', 'verify-clean'], true) && ($config->getSystemValueBool('mdmedia.enrollment', false)
	|| is_file($config->getSystemValueString('mdmedia.enrollment_gate', '/budget/enrollment-open'))
	|| !$config->getSystemValueBool('token_auth_enforced', false)
	|| $config->getSystemValue('twofactor_enforced') !== 'true')) {
	exit(1);
}
if ($action === 'mail') {
	if (!$input['lab'] && ($config->getSystemValueString('mail_smtpsecure') !== 'ssl'
		|| $config->getSystemValueInt('mail_smtpport') !== $input['port']
		|| $config->getSystemValueString('mail_smtphost') !== $input['host']
		|| !$config->getSystemValueBool('mail_smtpauth', false))) {
		exit(1);
	}
	$mailer = Server::get(IMailer::class);
	$message = $mailer->createMessage();
	$message->setTo([$input['recipient']]);
	$message->setSubject('MoranData Files delivery check');
	$message->setPlainBody("Enter this code in your local commissioning terminal.\n\n" . $input['code'] . "\n");
	exit($mailer->send($message) ? 1 : 0);
}

$registry = Server::get(Registry::class);
if ($action === 'verify-clean') {
	// An older recovery image can reintroduce a test user whose local
	// credential file belonged to a different release. Never attest that.
	foreach ($registry->read() as $house) {
		foreach ($house['members'] as $uid => $state) {
			if ($config->getUserValue($uid, 'mdmedia', 'test_owner', '') !== ''
				&& ($state !== 'removed' || Server::get(IUserManager::class)->get($uid)?->isEnabled())) {
				exit(1);
			}
		}
	}
	exit(0);
}
$id = $input['id'];
$uid = $input['uid'];
if (!preg_match('/^check-[a-f0-9]{20}$/D', $id) || !preg_match('/^member-[a-f0-9]{24}$/D', $uid)) {
	exit(1);
}
$house = $registry->read()[$id] ?? null;
$group = Server::get(IGroupManager::class)->get($id);
$users = Server::get(IUserManager::class);
$user = $users->get($uid);
if ($action === 'cleanup' && $user === null) {
	exit(0);
}
if (!$house || !$group || $house['invites'] || array_diff(array_keys($house['members']), $input['allowed'])
	|| array_diff(array_keys($group->getUsers()), $input['allowed'])) {
	exit(1);
}
if ($user !== null && !hash_equals($input['marker'], $config->getUserValue($uid, 'mdmedia', 'test_owner', ''))) {
	exit(1);
}
if ($action === 'cleanup') {
	$state = $house['members'][$uid] ?? null;
	if ($state !== null && $state !== 'removed') {
		Server::get(Households::class)->update($id, $uid, 'remove');
	} else {
		$user->setEnabled(false);
		Server::get(Devices::class)->revokeAll($uid);
		if ($group->inGroup($user)) {
			$group->removeUser($user);
		}
	}
	exit($user->isEnabled() || $group->inGroup($user) ? 1 : 0);
}
if ($action === 'prepare') {
	if ($user === null) {
		$user = $users->createUser($uid, bin2hex(random_bytes(32)));
		$user->setEnabled(false);
		$config->setUserValue($uid, 'mdmedia', 'test_owner', $input['marker']);
	}
	if ($user->isEnabled() || !$user->setPassword($input['password'])) {
		exit(1);
	}
	echo json_encode(Server::get(ITotp::class)->createSecret($user), JSON_THROW_ON_ERROR);
	exit(0);
}
if ($action !== 'activate' || !$user || $user->isEnabled()
	|| !Server::get(ITotp::class)->enable($user, $input['otp'])) {
	exit(1);
}
$codes = Server::get(BackupCodeStorage::class)->createCodes($user);
$registry->change(function (array &$houses) use ($id, $uid, $group, $user): void {
	if (isset($houses[$id]['members'][$uid]) || Households::seatsUsed($houses[$id]) >= $houses[$id]['seats']) {
		throw new RuntimeException('Test household full.');
	}
	$group->addUser($user);
	if (!$group->inGroup($user)) {
		throw new RuntimeException('Could not assign test group.');
	}
	$houses[$id]['owner'] ??= $uid;
	$houses[$id]['members'][$uid] = 'active';
}, afterCommit: static function () use ($user): void {
	$user->setEnabled(true);
});
Server::get(\OC\Authentication\Token\IProvider::class)->generateToken(
	$input['api_password'], $uid, $uid, $input['password'], 'MoranData acceptance', IToken::PERMANENT_TOKEN,
	expires: time() + 86400,
);
echo json_encode($codes, JSON_THROW_ON_ERROR);
