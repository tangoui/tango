function startDrawFixture(frame, url) {
  const session = { sessionId: crypto.randomUUID(), nonce: crypto.randomUUID(), generation: 1 }
  const xml = '<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/><mxCell id="probe" value="original Draw label" vertex="1" parent="1"><mxGeometry x="100" y="60" width="160" height="50" as="geometry"/></mxCell></root></mxGraphModel>'
  let channel
  window.addEventListener('message', ({ source, data }) => {
    if (source !== frame.contentWindow) return
    if (data?.type === 'mincode-draw-diag') {
      window.__tango.post('Draw fixture: ' + data.stage)
      if (data.stage === 'drawio-loaded') source.postMessage('probe-edit', '*')
      return
    }
    if (data?.type !== 'mincode.plugin.ready' ||
        data.sessionId !== session.sessionId || data.nonce !== session.nonce || channel) return
    channel = new MessageChannel()
    channel.port1.onmessage = ({ data: request }) => {
      let result = null
      if (request.type === 'mincode.plugin.document.read') {
        result = { data: btoa(xml), eof: true, size: xml.length }
      } else if (request.type === 'mincode.plugin.document.dirty' && request.dirty) {
        frame.contentWindow.postMessage('probe-ready', '*')
      }
      channel.port1.postMessage({ type: 'mincode.host.response', id: request.id, ok: true, result })
    }
    source.postMessage({
      type: 'mincode.host.connect', protocolVersion: 1, ...session,
      features: { document: 1 }, context: { locale: 'en', theme: 'light', surface: 'document' },
      document: { name: 'probe.drawio', relativePath: 'probe.drawio', access: 'readWrite',
        size: xml.length, maxReadBytes: 65536, maxWriteBytes: 65536, chunkBytes: 32768 },
      actions: [],
    }, '*', [channel.port2])
  })
  frame.src = url + '#mincodeSession=' + session.sessionId + '&nonce=' + session.nonce + '&generation=1'
}
