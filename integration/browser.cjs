const assert = require('node:assert/strict')
const { randomUUID } = require('node:crypto')
const https = require('node:https')
const { chromium } = require('playwright')

function auth(deviceId, token) {
	const identity = 'MediaBrowser Client="MDService Integration", Device="Generated Client", Version="1"'
	return { Authorization: identity + ', DeviceId="' + deviceId + '"' + (token ? ', Token="' + token + '"' : '') }
}

async function verifyActiveRevocation(url, headers, revoke) {
	let bytes = 0
	let expected = 0
	let activeStream
	let client
	let ready, failStart
	const firstBytes = new Promise((resolve, reject) => { ready = resolve; failStart = reject })
	const finished = new Promise((resolve) => {
		client = https.get(url, { headers, rejectUnauthorized: false }, (stream) => {
			activeStream = stream
			expected = Number(stream.headers['content-length'])
			if (stream.statusCode !== 200 || expected < 16 * 1024 * 1024) {
				failStart(new Error('Expected a large direct Jellyfin stream'))
				client.destroy()
				return
			}
			stream.on('data', (chunk) => {
				bytes += chunk.length
				if (bytes === chunk.length) {
					stream.pause()
					ready()
				}
			})
			stream.on('aborted', () => resolve(true))
			stream.on('error', () => resolve(stream.aborted))
			stream.on('end', () => resolve(false))
		})
		client.setTimeout(5000, () => {
			failStart(new Error('Jellyfin stream did not open'))
			resolve(false)
			client.destroy()
		})
		client.on('error', (error) => { failStart(error); resolve(false) })
	})
	await firstBytes
	const startRevocation = performance.now()
	await revoke()
	// Hold the reader behind TCP backpressure through a permission poll, then
	// drain bytes already sent before revocation without client-side throttling.
	setTimeout(() => activeStream.resume(), 1500)
	let timedOut = false
	const expired = setTimeout(() => { timedOut = true; client.destroy() }, 4950)
	try {
		assert.ok(await finished && !timedOut, 'existing Jellyfin stream must terminate early')
	} finally {
		clearTimeout(expired)
	}
	assert.ok(bytes < expected && performance.now() - startRevocation < 5000,
		'active Jellyfin media must stop within five seconds')
}

async function main() {
	const files = process.env.FILES_ORIGIN
	const media = process.env.MEDIA_ORIGIN
	const mediaPage = files + '/index.php/apps/mdmedia/'
	const browser = await chromium.launch()
	try {
		const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1280, height: 900 } })
		const page = await context.newPage()
		await page.goto(mediaPage)
		await page.locator('input[name="user"]').fill(process.env.MDS_USERNAME)
		await page.locator('input[name="password"]').fill(process.env.MDS_PASSWORD)
		await page.locator('input[name="password"]').press('Enter')
		await page.getByRole('link', { name: 'Connect Media' }).click()
		await page.getByRole('button', { name: 'Allow', exact: true }).click()
		await page.waitForURL((url) => url.origin === files && url.pathname.endsWith('/apps/mdmedia/'))
		const frame = page.frameLocator('iframe[title="Media"]')
		const storage = await frame.locator('body').evaluate(() => ({
			credentials: JSON.parse(localStorage.getItem('jellyfin_credentials')),
			deviceId: localStorage.getItem('_deviceId2'),
		}))
		const session = storage.credentials?.Servers?.[0]
		assert.ok(session?.AccessToken, 'OIDC must mint a real Jellyfin browser session')

		const headers = auth(storage.deviceId, session.AccessToken)
		const detached = await browser.newContext({ ignoreHTTPSErrors: true })
		try {
			const response = await detached.request.get(media + '/Users/Me', { headers })
			assert.equal(response.status(), 401, 'a browser credential requires the bound media cookie')
		} finally {
			await detached.close()
		}
		const result = await context.request.get(media + '/Items?Recursive=true&IncludeItemTypes=Movie', { headers })
		assert.equal(result.status(), 200, 'browser member must be allowed to query their library')
		const library = await result.json()
		assert.equal(library.TotalRecordCount, 1, 'browser member must see exactly one authorized clip')
		assert.equal(library.Items[0].Name, process.env.MDS_CLIP)
		const index = await context.request.get(media + '/web/index.html')
		assert.ok(index.headers()['content-security-policy'].includes('frame-ancestors ' + files))
		const callback = await context.request.get(media + '/sso/OIDC/Callback/morandata')
		assert.equal(callback.headers()['x-frame-options'], 'DENY')
		console.log('Nextcloud Media navigation, top-level OIDC and embedded library passed.')

		const itemId = encodeURIComponent(library.Items[0].Id)
		await page.goto(files + '/index.php/apps/files/')
		await page.waitForFunction(() => window._nc_files_scope?.v4_0?.fileActions?.has('mdmedia:play'))
		const row = page.locator('[data-cy-files-list-row]').filter({ hasText: process.env.MDS_CLIP })
		await row.click({ button: 'right' })
		await page.locator('[data-cy-files-list-row-action="mdmedia:play"]').click()
		await page.waitForURL((url) => url.origin === files && url.pathname.includes('/apps/mdmedia/play/'))
		assert.ok((await page.locator('iframe[title="Media"]').getAttribute('src')).endsWith('id=' + itemId),
			'Files action must resolve the authorized Jellyfin item')
		await frame.locator('button.btnPlay:not(.hide)').first().click()
		await frame.locator('video').evaluate((video) => new Promise((resolve, reject) => {
			const timeout = setTimeout(() => reject(new Error('Embedded video did not play')), 15_000)
			function played() {
				if (video.currentTime <= 0) return
				clearTimeout(timeout)
				video.removeEventListener('timeupdate', played)
				resolve()
			}
			video.addEventListener('timeupdate', played)
			played()
		}))
		console.log('Embedded playback of a generated H.264 clip passed.')

		await page.reload()
		await page.getByRole('heading', { name: 'MoranData Media' }).waitFor()
		await page.screenshot({ path: 'desktop.png', mask: [page.locator('.header-end'), page.locator('iframe')] })
		await page.setViewportSize({ width: 390, height: 844 })
		await page.emulateMedia({ colorScheme: 'dark' })
		assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
			'the Media controls must fit the mobile viewport')
		await page.screenshot({ path: 'mobile.png', mask: [page.locator('.header-end'), page.locator('iframe')] })

		const deviceId = randomUUID()
		const deviceHeaders = auth(deviceId)
		const pending = await context.request.post(media + '/QuickConnect/Initiate', { headers: deviceHeaders })
		assert.equal(pending.status(), 200, 'native client can initiate Quick Connect')
		const { Code, Secret } = await pending.json()
		await page.getByRole('link', { name: 'Pair a device' }).click()
		await page.getByRole('textbox', { name: 'Quick Connect code' }).fill(Code)
		await page.getByRole('button', { name: 'Authorize' }).click()
		await page.getByRole('status').getByText(/Approved!/).waitFor()
		const paired = await context.request.post(media + '/Users/AuthenticateWithQuickConnect', {
			headers: deviceHeaders,
			data: { Secret },
		})
		assert.equal(paired.status(), 200, 'paired client can exchange its Quick Connect secret')
		const native = await paired.json()
		assert.equal(native.User.Id, session.UserId)
		const nativeHeaders = auth(deviceId, native.AccessToken)
		console.log('Upstream Quick Connect pairing passed.')

		await page.goto(mediaPage)
		const csrf = await page.locator('head').getAttribute('data-requesttoken')
		const logout = new URL('/index.php/logout', files)
		logout.searchParams.set('requesttoken', csrf)
		const logoutResponse = page.waitForResponse((response) => new URL(response.url()).pathname.endsWith('/logout'))
		await page.goto(logout.toString())
		assert.ok((await logoutResponse).headers()['x-user-id'] === process.env.MDS_USERNAME,
			'the normal Nextcloud browser logout must complete')
		await page.locator('input[name="user"]').waitFor()

		const logoutDeadline = performance.now() + 3500
		let browserStatus
		do {
			browserStatus = await context.request.get(media + '/Users/Me', { headers })
			if (browserStatus.status() === 401) break
			await new Promise((resolve) => setTimeout(resolve, 150))
		} while (performance.now() < logoutDeadline)
		const nativeStatus = await context.request.get(media + '/Users/Me', { headers: nativeHeaders })
		assert.equal(nativeStatus.status(), 200, 'Nextcloud browser logout must preserve the paired device')
		if (browserStatus.status() === 401) {
			console.log('Browser logout revoked the browser session and preserved the paired device.')
		}

		const streamUrl = media + '/Videos/' + itemId + '/stream?static=true'
		await verifyActiveRevocation(streamUrl, nativeHeaders, async () => {
			const credentials = Buffer.from(process.env.MDS_USERNAME + ':' + process.env.MDS_PASSWORD).toString('base64')
			const member = await browser.newContext({ ignoreHTTPSErrors: true })
			try {
				const deleted = await member.request.delete(files + '/ocs/v2.php/apps/files_sharing/api/v1/shares/' +
					encodeURIComponent(process.env.MDS_SHARE) + '?format=json', {
					headers: { Authorization: 'Basic ' + credentials, 'OCS-APIRequest': 'true' },
				})
				assert.equal(deleted.status(), 200, 'Nextcloud must complete the share deletion')
			} finally {
				await member.close()
			}
		})
		const denied = await context.request.get(streamUrl, { headers: nativeHeaders })
		assert.equal(denied.status(), 503, 'a pending permission change must close media access')
		console.log('Permission invalidation cut off an active Jellyfin stream and blocked new playback.')
		assert.equal(browserStatus.status(), 401, 'Nextcloud logout must revoke the corresponding browser token')
	} finally {
		await browser.close()
	}
}

main().catch((error) => {
	let message = error.message.replace(/([?&])[^\s"']+/g, '$1[redacted]')
	for (const name of ['MDS_USERNAME', 'MDS_PASSWORD', 'MDS_CLIP']) {
		if (process.env[name]) message = message.replaceAll(process.env[name], '[redacted]')
	}
	console.error(message)
	process.exitCode = 1
})
