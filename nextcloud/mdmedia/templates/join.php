<?php

declare(strict_types=1);

style('mdmedia', 'account');
?>
<main class="md-join">
	<h1>Join MoranData</h1>
	<?php if (isset($_['error'])): ?><p role="alert"><?php p($_['error']); ?></p><?php endif; ?>
	<?php if (isset($_['codes'])): ?>
		<h2>Save your recovery codes</h2>
		<p>Keep these in your password manager. Each works once in place of your authenticator. They will only be shown here.</p>
		<ul><?php foreach ($_['codes'] as $code): ?><li><code><?php p($code); ?></code></li><?php endforeach; ?></ul>
		<a class="button primary" href="<?php p($_['login']); ?>">Sign in with your email</a>
	<?php else: ?>
		<form method="post" autocomplete="off">
			<input type="hidden" name="requesttoken" value="<?php p($_['token']); ?>">
			<?php if (!empty($_['continuation'])): ?>
				<input type="hidden" name="continuation" value="<?php p($_['continuation']); ?>">
				<h2>Set up your authenticator</h2>
				<?php if (isset($_['secret'])): ?>
					<p>Enter this key in your authenticator app as a time-based account. Finish within 20 minutes.</p>
					<code><?php p($_['secret']); ?></code>
				<?php endif; ?>
				<label>Six-digit code<input type="text" name="otp" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required></label>
				<button class="primary" type="submit">Verify and continue</button>
			<?php else: ?>
				<p>Use the private code from your invitation email. Have your authenticator app ready.</p>
				<label>Invitation code<input name="code" type="password" autocomplete="off" required></label>
				<label>New password<input name="password" type="password" minlength="14" autocomplete="new-password" required></label>
				<p>Use at least 14 characters.</p>
				<button class="primary" type="submit">Continue</button>
			<?php endif; ?>
		</form>
	<?php endif; ?>
</main>
