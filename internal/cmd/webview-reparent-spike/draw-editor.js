const editorId = Math.random().toString(36)
let announce = false
function cell() {
  return window.__mincodeDrawUi?.editor?.graph?.getModel()?.getCell('probe')
}
addEventListener('message', ({ source, data }) => {
  if (source !== parent) return
  if (data === 'probe-edit') {
    const node = cell()
    if (node?.value === 'original Draw label') {
      window.__mincodeDrawUi.editor.graph.getModel().setValue(node, 'unsaved Draw label')
    }
  } else if (data === 'probe-ready' && !announce) {
    announce = true
    parent.postMessage('editor-ready', '*')
  } else if (data === 'read') {
    parent.postMessage({ editorId, editorDraft: window.__mincodeDraw?.isDirty() ? cell()?.value : '' }, '*')
  }
})
