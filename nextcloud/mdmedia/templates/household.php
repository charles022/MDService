<?php

declare(strict_types=1);

style('mdmedia', 'account');
$csrf = static function () use ($_): void { ?>
	<input type="hidden" name="requesttoken" value="<?php p($_['token']); ?>">
<?php }; ?>
<main class="md-account">
	<div>
		<a href="<?php p($_['media']); ?>">← Media</a>
		<h1>Household</h1>
		<?php if ($_['notice']): ?><p role="status"><?php p($_['notice']); ?></p><?php endif; ?>
		<?php if ($_['limits']): ?>
			<p><?php p($_['limits']['allocated']); ?> shared storage · <?php p($_['limits']['used']); ?> of <?php p($_['limits']['seats']); ?> seats in use · <?php p($_['limits']['streams']); ?> simultaneous stream<?php if ($_['limits']['streams'] !== 1) { print 's'; } ?></p>
			<section>
				<h2>My media</h2>
				<p>Choose what appears in your library. Other files stay in Files.</p>
				<form method="post">
					<?php $csrf(); ?>
					<div class="md-categories">
						<?php foreach ($_['categories'] as $category): ?>
							<label><input type="checkbox" name="categories[]" value="<?php p($category); ?>" <?php if (in_array($category, $_['selected'], true)) { print 'checked'; } ?>><?php p($category); ?></label>
						<?php endforeach; ?>
					</div>
					<button class="primary" name="action" value="categories">Save selection</button>
				</form>
			</section>
		<?php endif; ?>
		<section>
			<h2>Connected devices</h2>
			<?php if ($_['devices'] === null): ?><p>Device list unavailable. Try again later.</p>
			<?php elseif (!$_['devices']): ?><p>No devices paired. Use Pair a device in Media to get started.</p>
			<?php else: foreach ($_['devices'] as $device): ?>
				<form class="md-row" method="post">
					<?php $csrf(); ?>
					<span><?php p($device['name']); ?></span>
					<input type="hidden" name="target" value="<?php p($device['id']); ?>">
					<button name="action" value="revoke">Revoke</button>
				</form>
			<?php endforeach; endif; ?>
			<form method="post">
				<?php $csrf(); ?>
				<button name="action" value="signout">Sign out everywhere</button>
			</form>
		</section>
		<?php if ($_['members']): ?>
			<section>
				<h2>Members</h2>
				<p>Suspending a member blocks access and revokes their outgoing shares. Removing a member also frees their seat. Both actions keep their private files.</p>
				<?php foreach ($_['members'] as $uid => $member): ?>
					<form class="md-row" method="post">
						<?php $csrf(); ?>
						<span><?php p($member['email']); ?></span>
						<?php if ($uid !== $_['uid']): ?>
							<input type="hidden" name="target" value="<?php p($uid); ?>">
							<?php if ($member['state'] === 'active'): ?>
								<button name="action" value="suspend">Suspend</button>
							<?php else: ?>
								<button name="action" value="resume">Resume</button>
								<button name="action" value="remove">Remove</button>
							<?php endif; ?>
						<?php else: ?>Owner<?php endif; ?>
					</form>
				<?php endforeach; ?>
				<form class="md-row" method="post">
					<?php $csrf(); ?>
					<label>Email address<input type="email" name="target" required></label>
					<button class="primary" name="action" value="invite">Invite member</button>
				</form>
			</section>
		<?php endif; ?>
	</div>
</main>
