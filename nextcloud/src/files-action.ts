import { registerFileAction } from '@nextcloud/files'
import { generateUrl } from '@nextcloud/router'

const icon = '<svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true"><path fill="currentColor" d="M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Zm0 2v12h14V6H5Zm5 2.5 6 3.5-6 3.5v-7Z"/></svg>'

registerFileAction({
	id: 'mdmedia:play',
	displayName: () => 'Play in Media',
	iconSvgInline: () => icon,
	enabled: ({ nodes }) => nodes.length === 1 && !!nodes[0].fileid &&
		/^(audio|image|video)\//.test(nodes[0].mime ?? ''),
	async exec({ nodes }) {
		const form = document.createElement('form')
		form.method = 'POST'
		form.action = generateUrl('/apps/mdmedia/play/{fileId}', { fileId: nodes[0].fileid })
		const token = document.createElement('input')
		token.type = 'hidden'
		token.name = 'requesttoken'
		token.value = document.head.dataset.requesttoken ?? ''
		form.append(token)
		document.body.append(form)
		form.submit()
		return null
	},
})
