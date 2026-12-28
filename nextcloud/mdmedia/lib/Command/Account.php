<?php

declare(strict_types=1);

namespace OCA\MDMedia\Command;

use OCA\MDMedia\Service\Households;
use OCA\MDMedia\Service\Invitations;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Output\OutputInterface;

final class Account extends Command {
	public function __construct(
		private Households $houses,
		private Invitations $invites,
	) {
		parent::__construct();
	}

	protected function configure(): void {
		$this->setName('mdmedia:account')
			->setDescription('Manage a MoranData household without deleting private files')
			->addArgument('action', InputArgument::REQUIRED, 'create, owner, suspend, resume or remove')
			->addArgument('household', InputArgument::REQUIRED)
			->addArgument('values', InputArgument::IS_ARRAY, 'HTTPS origin, bytes, seats, streams for create. Email for owner. UID otherwise.');
	}

	protected function execute(InputInterface $input, OutputInterface $output): int {
		$action = $input->getArgument('action');
		$id = $input->getArgument('household');
		$args = $input->getArgument('values');
		try {
			if ($action === 'create' && count($args) === 4 && ctype_digit($args[1]) && ctype_digit($args[2]) && ctype_digit($args[3])) {
				$this->houses->create($id, $args[0], (int)$args[1], (int)$args[2], (int)$args[3]);
			} elseif ($action === 'owner' && count($args) === 1) {
				$this->invites->send($id, $args[0]);
			} elseif (count($args) === 1 && in_array($action, ['suspend', 'resume', 'remove'], true)) {
				$this->houses->update($id, $args[0], $action);
			} else {
				$output->writeln('Invalid arguments. See occ help mdmedia:account.');
				return self::INVALID;
			}
		} catch (\DomainException $error) {
			$output->writeln($error->getMessage());
			return self::FAILURE;
		} catch (\Throwable) {
			$output->writeln('Account operation failed. Check storage, mail, group, event and device services.');
			return self::FAILURE;
		}
		$output->writeln('Account operation completed.');
		return self::SUCCESS;
	}
}
