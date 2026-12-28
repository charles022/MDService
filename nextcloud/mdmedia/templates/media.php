<?php

declare(strict_types=1);

style('mdmedia', 'media');
$origin = $_['origin'];
$player = $_['player'];
?>
<main class="mdmedia">
	<header class="mdmedia-header">
		<h1>MoranData Media</h1>
		<?php if ($origin !== null): ?>
			<nav aria-label="Media controls">
				<a class="button primary" href="<?php p($_['connect']); ?>">Connect Media</a>
				<a class="button" href="<?php p($origin . '/sso/OIDC/QuickConnect/morandata'); ?>">Pair a device</a>
				<a class="button" href="<?php p(\OCP\Server::get(\OCP\IURLGenerator::class)->linkToRoute('mdmedia.account.settings')); ?>">Household</a>
			</nav>
		<?php endif; ?>
	</header>
	<?php if ($player !== null): ?>
		<iframe title="Media" src="<?php p($player); ?>" allow="autoplay; fullscreen" allowfullscreen></iframe>
	<?php else: ?>
		<div class="mdmedia-message">
			<p><?php p($_['message'] ?? 'Media is unavailable for this account.'); ?></p>
			<?php if ($origin !== null): ?>
				<a class="button" href="">Check again</a>
			<?php endif; ?>
		</div>
	<?php endif; ?>
</main>
