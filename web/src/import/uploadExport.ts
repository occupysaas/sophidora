/** Sends an export to the server and says how much of it has arrived, from 0 to
 * 1, which fetch can't. Answers with the status, or 0 if the connection broke. */
export function uploadExport(file: File, onProgress: (part: number) => void, signal: AbortSignal) {
  return new Promise<number>((resolve) => {
    const request = new XMLHttpRequest()
    request.upload.onprogress = (event) => event.lengthComputable && onProgress(event.loaded / event.total)
    request.onloadend = () => resolve(request.status)
    signal.addEventListener('abort', () => request.abort())
    request.open('POST', '/api/sophidora/1/imports/files')
    const form = new FormData()
    form.append('file', file, file.name)
    request.send(form)
  })
}
