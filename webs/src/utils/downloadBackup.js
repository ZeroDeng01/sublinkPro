export async function downloadBackup(request, filename) {
  const blob = await request;
  // The download route can also return a JSON application error. Never save it as a backup ZIP.
  if (blob instanceof Blob && blob.type.includes('json')) {
    const data = JSON.parse(await blob.text());
    const error = new Error(data.msg);
    error.response = { data };
    throw error;
  }
  if (!(blob instanceof Blob) || blob.size < 4) {
    throw new Error('Invalid backup ZIP');
  }
  const header = new Uint8Array(await blob.slice(0, 4).arrayBuffer());
  if (header[0] !== 0x50 || header[1] !== 0x4b || header[2] !== 0x03 || header[3] !== 0x04) {
    throw new Error('Invalid backup ZIP');
  }
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}
