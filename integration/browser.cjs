const assert = require('node:assert/strict')
const { randomUUID } = require('node:crypto')
const https = require('node:https')
const fs = require('node:fs')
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

async function signIn(browser, mediaPage, user, password, factor) {
	const context = await browser.newContext({ ignoreHTTPSErrors: new URL(mediaPage).hostname.endsWith('.mdservice.test'), viewport: { width: 1280, height: 900 } })
	const page = await context.newPage()
	let failures = 0
	page.on('requestfailed', req => { if (req.failure()?.errorText.includes('ERR_NETWORK_CHANGED')) failures++ })
	for (let attempt = 1; ; attempt++) {
		try {
			const response = await page.goto(mediaPage)
			assert.ok(response.ok(), 'Nextcloud login response HTTP ' + response.status())
			await page.locator('input[name="user"]').waitFor({ timeout: 12000 })
			break
		} catch (error) {
			console.log('Login readiness check', attempt, 'network changes', failures, 'redirected', page.url().includes('login'))
			if (attempt >= 3 || !failures) throw error
		}
	}
	await page.locator('input[name="user"]').fill(user)
	await page.locator('input[name="password"]').fill(password)
	await page.locator('input[name="password"]').press('Enter')
	if (factor) {
		await page.getByRole('link', { name: 'Use backup code' }).waitFor()
		if (await page.locator('.two-factor-provider').count()) await page.locator('.two-factor-provider').first().click()
		const challenge = page.locator('input[name=challenge]')
		await challenge.fill(factor())
		await challenge.press('Enter')
	}
	await page.getByRole('link', { name: 'Connect Media' }).click()
	const consent = page.getByRole('button', { name: 'Allow', exact: true })
	await consent.or(page.locator('iframe[title="Media"]')).first().waitFor()
	if (await consent.isVisible()) await consent.click()
	await page.waitForURL(mediaPage)
	const frame = page.frameLocator('iframe[title="Media"]')
	const storage = await frame.locator('body').evaluate(() => ({
		credentials: JSON.parse(localStorage.getItem('jellyfin_credentials')),
		deviceId: localStorage.getItem('_deviceId2'),
	}))
	const session = storage.credentials?.Servers?.[0]
	assert.ok(session?.AccessToken, 'OIDC must mint a real Jellyfin browser session')
	return { context, page, frame, headers: auth(storage.deviceId, session.AccessToken) }
}

async function main() {
	const files = process.env.FILES_ORIGIN
	const media = process.env.MEDIA_ORIGIN
	const mediaPage = files + '/index.php/apps/mdmedia/'
	const address = (await require('node:dns').promises.lookup('files.mdservice.test', { family: 4 })).address
	const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP *.mdservice.test ' + address] })
	try {
		const { context, page, frame, headers } = await signIn(browser, mediaPage, process.env.MDS_USERNAME, process.env.MDS_PASSWORD)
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
		const item = library.Items[0].Id
		const history = '/UserItems/' + item + '/UserData'
		const initial = await context.request.get(media + history, { headers })
		assert.equal(initial.status(), 200)
		const updated = await context.request.post(media + history, {
			headers, data: { ...await initial.json(), PlaybackPositionTicks: 60000000 },
		})
		assert.ok(updated.ok(), 'save playback position')
		assert.equal((await (await context.request.get(media + history, { headers })).json()).PlaybackPositionTicks, 60000000)
		for (const [origin, user, pass, title] of [
			[media, process.env.MDS_PEER, process.env.MDS_PEER_PASS, process.env.MDS_PRIVATE],
			[process.env.MDS_OTHER, process.env.MDS_OUTSIDER, process.env.MDS_OUTSIDER_PASS, process.env.MDS_EXTERNAL],
		]) {
			console.log('Checking private access for ' + (origin === media ? 'household member' : 'other household'))
			const peer = await signIn(browser, mediaPage, user, pass)
			const request = peer.context.request
			const options = { headers: peer.headers }
			const visible = await request.get(origin + '/Items?Recursive=true&IncludeItemTypes=Movie', options)
			assert.equal(visible.status(), 200)
			const movies = await visible.json()
			assert.ok(movies.TotalRecordCount === 1 && movies.Items[0].Name === title, 'only own movies visible')
			for (const route of [history, '/Items/' + item + '/Images/Primary', '/Videos/' + item + '/stream?static=true',
				'/Videos/' + item + '/master.m3u8', '/Items/' + item + '/Download', '/Items/' + item + '/PlaybackInfo']) {
				const result = await request.get(origin + route, options)
				assert.ok([400, 401, 403, 404].includes(result.status()),
					'private owner resource must be inaccessible in ' + route.split('/')[1] + ' (HTTP ' + result.status() + ')')
			}
			await peer.context.close()
		}
		console.log('Playback position and private movie, artwork, history and direct-stream isolation passed.')
		const crossed = await context.request.get(process.env.MDS_OTHER + '/Users/Me', { headers })
		assert.equal(crossed.status(), 401, 'a credential cannot cross media origins')
		const index = await context.request.get(media + '/web/index.html')
		assert.ok(index.headers()['content-security-policy'].includes('frame-ancestors ' + files))
		const callback = await context.request.get(media + '/sso/OIDC/Callback/morandata')
		assert.equal(callback.headers()['x-frame-options'], 'DENY')
		console.log('Nextcloud Media navigation, top-level OIDC and embedded library passed.')

		const itemId = encodeURIComponent(library.Items[0].Id)
		await page.goto(files + '/index.php/apps/files/files?dir=/Movies')
		await page.waitForFunction(() => window._nc_files_scope?.v4_0?.fileActions?.has('mdmedia:play'))
		const row = page.locator('[data-cy-files-list-row]').filter({ hasText: process.env.MDS_CLIP }).filter({ hasNotText: '.srt' })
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
		for (const [layout, width, height] of [['desktop', 1280, 900], ['mobile', 390, 844]]) {
			await page.setViewportSize({ width, height })
			for (const colorScheme of ['light', 'dark']) {
				await page.emulateMedia({ colorScheme })
				await page.getByRole('link', { name: 'Pair a device' }).waitFor()
				assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
					'Media controls must fit the viewport')
				await page.screenshot({ path: layout + '-' + colorScheme + '.png',
					mask: [page.locator('.header-end'), page.locator('iframe')] })
			}
		}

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
		assert.equal(native.User.Name, process.env.MDS_USERNAME)
		const nativeHeaders = auth(deviceId, native.AccessToken)
		assert.equal((await context.request.get(media + "/Users/Me", { headers: nativeHeaders })).status(), 200, "device authorized immediately after exchange")
		fs.writeFileSync('check.conf', 'header = ' + JSON.stringify('Authorization: ' + nativeHeaders.Authorization) + '\n', { mode: 0o600 })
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
		const seek = await context.request.get(streamUrl, { headers: { ...nativeHeaders, Range: 'bytes=4096-5119' } })
		assert.equal(seek.status(), 206)
		assert.equal((await seek.body()).length, 1024)
		const info = await context.request.get(media + '/Items/' + itemId + '/PlaybackInfo', { headers: nativeHeaders })
		assert.equal(info.status(), 200)
		const streams = (await info.json()).MediaSources[0].MediaStreams
		assert.equal(streams.filter(s => s.Type === 'Audio').length, 2)
		assert.ok(streams.some(s => s.Type === 'Subtitle' && s.IsExternal))
		console.log('Range seeking, dual audio and external subtitle discovery passed.')
		await verifyActiveRevocation(streamUrl, nativeHeaders, async () => {
			const credentials = Buffer.from(process.env.MDS_USERNAME + ':' + process.env.MDS_PASSWORD).toString('base64')
			const member = await browser.newContext({ ignoreHTTPSErrors: true })
			try {
				const deleted = await member.request.delete(files + '/ocs/v2.php/apps/files_sharing/api/v1/shares/' +
					encodeURIComponent(process.env.MDS_SHARE) + '?format=json', {
					headers: { Authorization: 'Basic ' + credentials, 'OCS-APIRequest': 'true' },
				})
				assert.equal(deleted.status(), 200, 'Nextcloud must complete the share deletion')
				const unaffected = await context.request.get(streamUrl, { headers: { ...nativeHeaders, Range: 'bytes=0-100' } })
				assert.equal(unaffected.status(), 206, 'share revocation must preserve owner playback')
				const removed = await member.request.delete(files + '/remote.php/dav/files/' +
					process.env.MDS_USERNAME + '/Movies/' + process.env.MDS_CLIP + '.mp4',
					{ headers: { Authorization: 'Basic ' + credentials } })
				assert.equal(removed.status(), 204, 'file deletion must complete')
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

module.exports = { auth, signIn, verifyActiveRevocation }

if (require.main === module) main().catch((error) => {
	let message = error.message.replace(/([?&])[^\s"']+/g, '$1[redacted]')
	for (const name of Object.keys(process.env).filter(name => name.startsWith('MDS_'))) {
		if (process.env[name]) message = message.replaceAll(process.env[name], '[redacted]')
	}
	console.error(message)
	process.exitCode = 1
})
