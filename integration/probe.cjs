const assert = require('node:assert/strict')
const fs = require('node:fs')
const { lookup } = require('node:dns/promises')
const { chromium, request } = require('playwright')
const { signIn } = require('./browser.cjs')
const { totp } = require('./accounts.cjs')

const { households } = JSON.parse(fs.readFileSync('/identities.json'))
const domain = process.env.DOMAIN
const files = 'https://files.' + domain
const title = member => 'Probe-' + member.marker.slice(0, 12)
let step = 'preflight'

async function upload() {
	for (const house of households) for (const member of house.members) {
		const client = await request.newContext({ ignoreHTTPSErrors: domain === 'mdservice.test' })
		try {
			assert.match(member.uid, /^member-[0-9a-f]{24}$/)
			const headers = { Authorization: 'Basic ' + Buffer.from(member.uid + ':' + member.api_password).toString('base64') }
			const movies = files + '/remote.php/dav/files/' + member.uid + '/Movies'
			step = 'authenticated WebDAV collection'
			const folder = await client.fetch(movies, { method: 'MKCOL', headers })
			step += ' (HTTP ' + folder.status() + ')'
			assert.ok([201, 405].includes(folder.status()))
			step = 'app-password upload'
			const result = await client.put(movies + '/' + title(member) + '.mp4', {
				headers, data: fs.readFileSync('movie.mp4'),
			})
			step += ' (HTTP ' + result.status() + ')'
			assert.ok([201, 204].includes(result.status()))
		} finally {
			await client.dispose()
		}
	}
	console.log('Synthetic WebDAV uploads completed with application passwords.')
}

async function playback() {
	const { address } = await lookup('files.' + domain, { family: 4 })
	const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP *.' + domain + ' ' + address] })
	try {
		const clients = []
		for (const house of households) for (const member of house.members) {
			const media = 'https://' + house.id + '.media.' + domain
			step = 'portal login with TOTP and OIDC'
			const { context, headers } = await signIn(browser, files + '/index.php/apps/mdmedia/',
				member.uid, member.password, () => totp(member.secret, 1))
			step = 'member library'
			const response = await context.request.get(media + '/Items?Recursive=true&IncludeItemTypes=Movie', { headers })
			assert.equal(response.status(), 200)
			const library = await response.json()
			assert.ok(library.TotalRecordCount === 1 && library.Items[0].Name === title(member))
			clients.push({ media, request: context.request, headers, id: library.Items[0].Id })
		}
		for (const member of clients) for (const item of clients) {
			step = 'direct play and isolation'
			const headers = { ...member.headers, Range: 'bytes=0-4095' }
			const response = await member.request.get(item.media + '/Videos/' + item.id + '/stream?static=true', { headers })
			if (item === member) {
				assert.equal(response.status(), 206)
				assert.equal((await response.body()).length, 4096)
			} else {
				assert.equal(response.status(), 401)
			}
		}
		console.log('Three TOTP sign-ins, OIDC, member libraries, playback and six cross-account denials passed.')
	} finally {
		await browser.close()
	}
}

;(process.argv[2] === 'upload' ? upload() : playback()).catch(error => {
	console.error('Synthetic probe failed during ' + step + ' (' + error.name + ').')
	process.exitCode = 1
})
