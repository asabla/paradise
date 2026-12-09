function bindLocalBuildReceipt() {
  const receiptInput = document.querySelector('#build-receipt');
  const result = document.querySelector('#build-result');
  if (!(receiptInput instanceof HTMLInputElement) || !(result instanceof HTMLElement)) return;
  receiptInput.addEventListener('change', async () => {
    const file = receiptInput.files?.[0];
    result.textContent = '';
    if (!file) return;
    try {
      if (file.size > 8192) throw new Error();
      const value = JSON.parse(await file.text());
      if (receiptInput.files?.[0] !== file) return;
      if (value?.schema !== 'paradise.build/v1' || typeof value.tag !== 'string'
          || !value.tag || value.tag.length > 255 || typeof value.framework !== 'string') throw new Error();
      if (value.status === 'failed' && value.imageID === undefined) {
        result.textContent = 'Local build failed. Check the Docker output, correct the project and open a receipt from the next build.';
      } else if (value.status === 'built' && /^sha256:[0-9a-f]{64}$/.test(value.imageID)) {
        result.textContent = 'Local image built: ' + value.tag + '. Publish and sign the image, then enter its registry digest below.';
      } else {
        throw new Error();
      }
    } catch {
      if (receiptInput.files?.[0] === file) result.textContent = 'This file is not a Paradise build receipt. Select the JSON file saved by the CLI.';
    }
  });
}
bindLocalBuildReceipt();
