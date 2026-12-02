import { toast } from './api.js';

document.documentElement.dataset.platform = 'android';

// The WebView file chooser loses ClipData returned by multi-select pickers.
// MyGo's native document picker handles it; retain the existing upload flow.
const fileInput = document.getElementById('file-input');
fileInput.addEventListener('click', async event => {
  event.preventDefault();
  try {
    const selected = await mygo.call('Android.PickImages');
    if (!selected.length) return;
    const files = new DataTransfer();
    for (const file of selected) {
      const response = await fetch(file.url);
      if (!response.ok) throw new Error(`无法读取参考图：${file.name}`);
      const blob = await response.blob();
      files.items.add(new File([blob], file.name, { type: blob.type }));
    }
    fileInput.files = files.files;
    fileInput.dispatchEvent(new Event('change'));
  } catch (error) { toast(error.message, true); }
});

// Android WebView does not expose image clipboard writes. Keep the existing
// viewer's PNG conversion, and hand its result to the native clipboard.
if (!window.ClipboardItem) {
  window.ClipboardItem = class {
    constructor(values) { this.values = values; }
    async getType(type) { return this.values[type]; }
  };
}
Object.defineProperty(navigator, 'clipboard', { value: {
  writeText: text => mygo.call('Android.WriteText', text),
  async write(items) {
    const blob = await items[0].getType('image/png');
    const bytes = new Uint8Array(await blob.arrayBuffer());
    let binary = '';
    for (let offset = 0; offset < bytes.length; offset += 0x8000) {
      binary += String.fromCharCode(...bytes.subarray(offset, offset + 0x8000));
    }
    await mygo.call('Android.WriteImage', btoa(binary));
  },
} });

document.addEventListener('click', event => {
  const link = event.target.closest('a[download]');
  if (!link) return;
  const path = new URL(link.href).pathname;
  const asset = path.match(/^\/api\/sessions\/([^/]+)\/assets\/([^/]+)$/);
  if (!asset) return;
  event.preventDefault();
  mygo.call('Android.SaveImage', decodeURIComponent(asset[1]), decodeURIComponent(asset[2]))
    .then(saved => { if (saved) toast('原图已保存到所选位置'); })
    .catch(error => toast(error.message, true));
}, true);

// Give Android's system Back gesture a page to pop while a panel is open.
let overlayHistory = false;
let popping = false;
let closingURL;
function topOverlay() {
  return document.querySelector('[role=combobox][aria-expanded=true]')
    || document.querySelector('dialog[open]')
    || document.querySelector('#settings-drawer.open')
    || document.querySelector('#sidebar.open');
}
function trackOverlay() {
  if (popping || closingURL) return;
  if (topOverlay() && !overlayHistory) {
    history.pushState({ pureagentOverlay: true }, '', location.href);
    overlayHistory = true;
  } else if (!topOverlay() && overlayHistory) {
    overlayHistory = false;
    closingURL = location.href;
    history.back();
  }
}
new MutationObserver(trackOverlay)
  .observe(document.body, { subtree: true, attributes: true, attributeFilter: ['open', 'class', 'aria-expanded'] });
window.addEventListener('popstate', () => {
  if (closingURL) {
    // Choosing a task changes the URL before the history drawer closes.
    history.replaceState(null, '', closingURL);
    closingURL = null;
    trackOverlay();
    return;
  }
  if (!overlayHistory) return;
  popping = true;
  overlayHistory = false;
  const overlay = topOverlay();
  if (overlay?.getAttribute('role') === 'combobox') overlay.click();
  else if (overlay?.tagName === 'DIALOG') overlay.close();
  else if (overlay?.id === 'settings-drawer') document.getElementById('settings-close').click();
  else overlay?.classList.remove('open');
  queueMicrotask(() => { popping = false; trackOverlay(); });
});
