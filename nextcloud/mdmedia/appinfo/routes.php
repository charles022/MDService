<?php

declare(strict_types=1);

return ['routes' => [
	['name' => 'media#index', 'url' => '/', 'verb' => 'GET'],
	['name' => 'media#connect', 'url' => '/connect', 'verb' => 'GET'],
	['name' => 'media#play', 'url' => '/play/{fileId}', 'verb' => 'GET', 'requirements' => ['fileId' => '[0-9]+']],
]];
