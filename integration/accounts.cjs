const { chromium } = require('playwright')
const { randomBytes, createHmac } = require('node:crypto')
const fs = require('node:fs')
const assert = require('node:assert/strict')

const app = 'https://127.0.0.1:18443/index.php/apps/mdmedia'
const button = (page, name) => page.getByRole('button', { name, exact: true })
const random = () => randomBytes(20).toString('hex')
let step = 'initialization'

function totp(base32, offset = 0) {
	const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
	const bits = Array.from(base32, c => alphabet.indexOf(c).toString(2).padStart(5, '0')).join('')
	const key = Buffer.from(bits.match(/.{8}/g).map(octet => parseInt(octet, 2)))
	const counter = Buffer.alloc(8)
	counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000) + offset))
	const mac = createHmac('sha1', key).update(counter).digest()
	const value = mac.readUInt32BE(mac[mac.length - 1] & 15) & 0x7fffffff
	return (value % 1000000).toString().padStart(6, '0')
}

async function enroll(page, email) {
	step = 'redeem emailed invitation'
	const password = random()
	const code = fs.readFileSync('/io/invitation', 'utf8')
	await page.goto(app + '/join')
	await page.getByLabel('Invitation code').fill(code)
	await page.getByLabel('New password').fill(password)
	await button(page, 'Continue').click()
	if (await page.getByRole('alert').count()) throw Error()
	step = 'verify authenticator'
	const key = await page.locator('.md-join code').textContent()
	await page.getByLabel('Six-digit code').fill(totp(key))
	await button(page, 'Verify and continue').click()
	await page.getByRole('heading', { name: 'Save your recovery codes' }).waitFor()
	const codes = await page.locator('.md-join code').allTextContents()
	assert.equal(new Set(codes).size, 10)
	step = 'reject invitation replay'
	await page.goto(app + '/join')
	await page.getByLabel('Invitation code').fill(code)
	await page.getByLabel('New password').fill(password)
	await button(page, 'Continue').click()
	await page.getByText(/invalid, expired or already used/).waitFor()
	return { email, password, key, codes }
}

async function login(page, credentials, recovery = false) {
	step = 'mandatory second factor'
	await page.goto(app + '/household')
	await page.locator('input[name=user]').fill(credentials.email)
	await page.locator('input[name=password]').fill(credentials.password)
	await page.locator('input[name=password]').press('Enter')
	const backup = page.getByRole('link', { name: 'Use backup code' })
	await backup.waitFor()
	if (recovery) await backup.click()
	else if (await page.locator('.two-factor-provider').count()) await page.locator('.two-factor-provider').first().click()
	step = recovery ? 'recovery login' : 'TOTP login'
	const challenge = page.locator('input[name=challenge]')
	await challenge.fill(recovery ? credentials.codes[0] : totp(credentials.key, 1))
	await challenge.press('Enter')
	await page.getByRole('heading', { name: 'Household', exact: true }).waitFor()
	assert.ok(await page.getByText('No devices paired.', { exact: false }).count())
}

async function pictures(page) {
	await page.goto(app + '/household')
	for (const [width, height] of [[1280, 920], [390, 844]]) {
		await page.setViewportSize({ width, height })
		for (const colorScheme of ['light', 'dark']) {
			await page.emulateMedia({ colorScheme })
			await page.reload()
			await page.getByRole('heading', { name: 'Members' }).waitFor()
			assert.ok(await page.locator('.md-account').evaluate(e => e.scrollWidth <= e.clientWidth))
			await page.screenshot({
				path: 'household-' + width + '-' + colorScheme + '.png',
				mask: [page.locator('.header-end, .md-row span, .md-row input, #notifications, .toastify')],
				animations: 'disabled',
			})
		}
	}
}

async function upload(page, bytes) {
	const uid = await page.locator('head').getAttribute('data-user')
	const token = await page.locator('head').getAttribute('data-requesttoken')
	const name = random() + '.bin'
	const url = new URL('/remote.php/dav/files/' + uid + '/' + name, app)
	const result = await page.request.put(url.href, { data: randomBytes(bytes), headers: { requesttoken: token } })
	return { status: result.status(), url: url.href, name }
}

async function main() {
	const browser = await chromium.launch()
	const blank = () => browser.newPage({ ignoreHTTPSErrors: true })
	try {
		const owner = await blank()
		const credentials = await enroll(owner, process.env.OWNER_EMAIL)
		await login(owner, credentials)
		const recovery = await blank()
		await login(recovery, credentials, true)
		console.log('Verified invitation delivery, single use, mandatory TOTP and recovery login.')
		step = 'password-only WebDAV and OCS denial'
		const detached = await blank()
		const uid = await owner.locator('head').getAttribute('data-user')
		const headers = {
			Authorization: 'Basic ' + Buffer.from(uid + ':' + credentials.password).toString('base64'),
			'OCS-APIRequest': 'true',
		}
		const dav = await detached.request.fetch(new URL('/remote.php/dav/files/' + uid + '/', app).href,
			{ method: 'PROPFIND', headers: { ...headers, Depth: '0' } })
		assert.ok([401, 403].includes(dav.status()))
		const ocs = await detached.request.get(new URL('/ocs/v2.php/cloud/user?format=json', app).href, { headers })
		assert.ok([401, 403].includes(ocs.status()))
		console.log('Password-only WebDAV and OCS access blocked.')
		step = 'save library selection'
		await owner.getByLabel('Camera Uploads').uncheck()
		await button(owner, 'Save selection').click()
		await owner.getByText('Media selection saved.', { exact: false }).waitFor()
		await owner.reload()
		assert.ok(!await owner.getByLabel('Camera Uploads').isChecked())
		step = 'owner invitation'
		const other = random() + '@mdservice.test'
		await owner.getByLabel('Email address').fill(other)
		await button(owner, 'Invite member').click()
		await owner.getByText('Invitation sent.', { exact: false }).waitFor()
		const member = await blank()
		const memberCreds = await enroll(member, other)
		await login(member, memberCreds)
		step = 'reject third seat'
		await owner.getByLabel('Email address').fill(random() + '@mdservice.test')
		await button(owner, 'Invite member').click()
		await owner.getByText('All seats are in use', { exact: false }).waitFor()
		assert.equal(await member.getByRole('heading', { name: 'Members' }).count(), 0)
		step = 'household layout'
		await pictures(owner)
		step = 'initial WebDAV write'
		const seed = await upload(member, 20000)
		assert.equal(seed.status, 201)
		step = 'disk pressure'
		fs.writeFileSync('/io/reserve', String(2 ** 54))
		assert.equal((await upload(owner, 1024)).status, 507)
		fs.writeFileSync('/io/reserve', String(128 * 2 ** 30))
		step = 'concurrent writes'
		const writes = await Promise.all([upload(owner, 600000), upload(member, 600000)])
		console.log('Concurrent PUT statuses', writes.map(x => x.status).sort())
		// DAV quota preflight returns 507. Losing the later reservation race
		// raises NotEnoughSpaceException which Nextcloud 35 maps to 413.
		assert.equal(writes.filter(x => x.status === 201).length, 1)
		assert.equal(writes.filter(x => [413, 507].includes(x.status)).length, 1)
		step = 'oversize write'
		assert.equal((await upload(owner, 1000000)).status, 507)
		console.log('Verified owner invitation, seat limit, selection, household UI and concurrent pooled quota.')
		step = 'explicit file share'
		const shared = await member.request.post(new URL('/ocs/v2.php/apps/files_sharing/api/v1/shares?format=json', app).href,
			{ headers: { requesttoken: await member.locator('head').getAttribute('data-requesttoken'), 'OCS-APIRequest': 'true' },
				form: { path: '/' + seed.name, shareType: '0', shareWith: uid } })
		assert.equal(shared.status(), 200)
		const sharedUrl = new URL('/remote.php/dav/files/' + uid + '/' + seed.name, app).href
		assert.equal((await owner.request.get(sharedUrl)).status(), 200)
		step = 'suspension and removal'
		await button(owner, 'Suspend').click()
		await button(owner, 'Resume').waitFor()
		assert.ok([401, 403].includes((await member.request.get(seed.url)).status()))
		assert.equal((await owner.request.get(sharedUrl)).status(), 404)
		await button(owner, 'Remove').click()
		await owner.getByText('Household membership updated.').waitFor()
		assert.equal(await button(owner, 'Resume').count(), 0)
		step = 'sign out everywhere'
		await button(owner, 'Sign out everywhere').click()
		await owner.locator('input[name=user]').waitFor()
		await recovery.reload()
		await recovery.locator('input[name=user]').waitFor()
		console.log('Verified suspension, removal and sign-out across independent browser sessions.')
	} finally {
		await browser.close()
	}
}

module.exports = { totp }

if (require.main === module) main().catch(error => {
	if (Number.isInteger(error.actual)) console.error('Observed value', error.actual)
	console.error('Accounts check failed during ' + step + ' (' + error.name + ').')
	process.exitCode = 1
})
