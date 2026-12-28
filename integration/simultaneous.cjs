const assert = require('node:assert/strict')
const { randomUUID } = require('node:crypto')
const { lookup } = require('node:dns/promises')
const https = require('node:https')
const { chromium } = require('playwright')
const { auth, signIn, verifyActiveRevocation } = require('./browser.cjs')

// Keep a second direct stream backpressured through the affected stream's
// revocation and then require its entire body to arrive.
async function holdStream(url, headers) {
	return new Promise((resolve, reject) => {
		const client = https.get(url, { headers, rejectUnauthorized: false }, stream => {
			const expected = Number(stream.headers['content-length'])
			if (stream.statusCode !== 200 || expected < 16 * 1024 * 1024) {
				reject(new Error('Unrelated direct stream did not start'))
				client.destroy()
				return
			}
			let received = 0
			const complete = new Promise(finish => {
				stream.on('end', () => finish(received === expected))
				stream.on('error', () => finish(false))
				stream.on('aborted', () => finish(false))
			})
			stream.on('data', chunk => {
				received += chunk.length
				if (received === chunk.length) {
					stream.pause()
					resolve({ stream, complete })
				}
			})
		})
		client.on('error', reject)
		client.setTimeout(15000, () => client.destroy(new Error('Unrelated direct stream timed out')))
	})
}

async function main() {
	const files = process.env.FILES_ORIGIN
	const media = process.env.MEDIA_ORIGIN
	const { address } = await lookup(new URL(files).hostname)
	const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP *.mdservice.test ' + address] })
	try {
		// Confirm Chromium's network service sees the newly joined lab
		// network before entering the single-use OIDC flow.
		const probe = await browser.newPage({ ignoreHTTPSErrors: true })
		for (let attempt = 1; ; attempt++) {
			try {
				const status = await probe.goto(files + '/status.php')
				assert.ok(status.ok() && (await status.json()).installed, 'Files is unavailable')
				break
			} catch (error) {
				if (attempt >= 3 || !error.message.includes('ERR_NETWORK_CHANGED')) throw error
			}
		}
		await probe.close()
		const { context, page, headers } = await signIn(browser, files + '/index.php/apps/mdmedia/',
			process.env.MDS_PEER, process.env.MDS_PEER_PASS)
		const library = await context.request.get(media + '/Items?Recursive=true&IncludeItemTypes=Video,Movie', { headers })
		assert.equal(library.status(), 200)
		const { Items } = await library.json()
		const own = Items.find(item => item.Type === 'Movie')
		const shared = Items.find(item => item.Type === 'Video')
		assert.ok(own && shared && Items.length === 2, 'Expected distinct private and shared items')

		const device = randomUUID()
		const pending = await context.request.post(media + '/QuickConnect/Initiate', { headers: auth(device) })
		assert.equal(pending.status(), 200)
		const { Code, Secret } = await pending.json()
		await page.getByRole('link', { name: 'Pair a device' }).click()
		await page.getByRole('textbox', { name: 'Quick Connect code' }).fill(Code)
		await page.getByRole('button', { name: 'Authorize' }).click()
		await page.getByRole('status').getByText(/Approved!/).waitFor()
		const paired = await context.request.post(media + '/Users/AuthenticateWithQuickConnect',
			{ headers: auth(device), data: { Secret } })
		assert.equal(paired.status(), 200)
		const native = auth(device, (await paired.json()).AccessToken)
		const direct = item => media + '/Videos/' + item.Id + '/stream?static=true'
		const { stream, complete } = await holdStream(direct(own), native)
		try {
			const owner = await browser.newContext({ ignoreHTTPSErrors: true })
			const credentials = Buffer.from(process.env.MDS_USERNAME + ':' + process.env.MDS_PASSWORD).toString('base64')
			await verifyActiveRevocation(direct(shared), native, async () => {
				const removed = await owner.request.delete(files + '/ocs/v2.php/apps/files_sharing/api/v1/shares/' +
					encodeURIComponent(process.env.MDS_SHARE) + '?format=json',
					{ headers: { Authorization: 'Basic ' + credentials, 'OCS-APIRequest': 'true' } })
				assert.equal(removed.status(), 200)
			})
			stream.resume()
			assert.ok(await complete, 'Revocation interrupted independent direct playback')
			const range = { headers: { ...native, Range: 'bytes=0-100' } }
			assert.equal((await context.request.get(direct(own), range)).status(), 206)
			assert.equal((await context.request.get(direct(shared), range)).status(), 503)
			assert.equal((await context.request.get(media + '/Users/Me', { headers: native })).status(), 503)
			console.log('Share revocation stopped the affected stream within five seconds and preserved simultaneous playback.')
		} finally {
			stream.destroy()
		}
	} finally {
		await browser.close()
	}
}

main().catch(error => {
	console.error('Simultaneous playback failed', error.code || error.name, error.stack?.match(/simultaneous\.cjs:\d+/)?.[0])
	process.exitCode = 1
})
