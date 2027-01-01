<?php
// Private, loopback-only SMTP sink for synthetic enrollment. Never forward mail
// or emit addresses, secrets or message bodies in the acceptance transcript.
$socket = stream_socket_server('tcp://127.0.0.1:2525');
if (!$socket) {
	exit(1);
}
touch('/io/ready');
while ($client = stream_socket_accept($socket, -1)) {
	fwrite($client, "220 localhost\r\n");
	while (($line = fgets($client)) !== false) {
		if (str_starts_with($line, 'QUIT')) {
			fwrite($client, "221 Bye\r\n");
			break;
		}
		if (str_starts_with($line, 'DATA')) {
			fwrite($client, "354 Send message\r\n");
			$body = '';
			while (($line = fgets($client)) !== false && $line !== ".\r\n") {
				$body .= $line;
			}
			if (preg_match('/^([a-f0-9]{64})\r?$/m', quoted_printable_decode($body), $match)) {
				file_put_contents('/io/invitation', $match[1]);
			} elseif (preg_match('/^([a-f0-9]{10}|[a-f0-9]{32})\r?$/m', quoted_printable_decode($body), $match)) {
				file_put_contents('/io/receipt', $match[1]);
			}
		}
		fwrite($client, "250 OK\r\n");
	}
	fclose($client);
}
