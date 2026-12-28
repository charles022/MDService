<?php

declare(strict_types=1);

return ['routes' => [
	['name' => 'session#check', 'url' => '/session', 'verb' => 'GET'],
	['name' => 'account#join', 'url' => '/join', 'verb' => 'GET'],
	['name' => 'account#enroll', 'url' => '/join', 'verb' => 'POST'],
	['name' => 'account#settings', 'url' => '/household', 'verb' => 'GET'],
	['name' => 'account#update', 'url' => '/household', 'verb' => 'POST'],
	['name' => 'media#index', 'url' => '/', 'verb' => 'GET'],
	['name' => 'media#connect', 'url' => '/connect', 'verb' => 'GET'],
	['name' => 'media#enqueue', 'url' => '/play/{fileId}', 'verb' => 'POST', 'requirements' => ['fileId' => '[0-9]+']],
	['name' => 'media#play', 'url' => '/play/{fileId}', 'verb' => 'GET', 'requirements' => ['fileId' => '[0-9]+']],
]];
