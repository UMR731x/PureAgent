import { $, assetURL, escapeHTML as esc, fileSize, toast } from './api.js';
import { icon } from './icons.js';
import { drawEditRegions } from './markup.js';

export async function copyImage(sessionID, asset) {
  if (!navigator.clipboard?.write || !window.ClipboardItem) {
    throw new Error('当前浏览器不支持复制图片，请使用下载原图。');
  }
  const png = (async () => {
    const response = await fetch(assetURL(sessionID, asset.id));
    if (!response.ok) throw new Error('无法读取本地原图');
    const blob = await response.blob();
    if (blob.type === 'image/png') return blob;
    const bitmap = await createImageBitmap(blob);
    const canvas = document.createElement('canvas');
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    canvas.getContext('2d').drawImage(bitmap, 0, 0);
    bitmap.close();
    return new Promise((resolve, reject) => canvas.toBlob(result => result ? resolve(result) : reject(new Error('无法复制此图片格式')), 'image/png'));
  })();
  await navigator.clipboard.write([new ClipboardItem({ 'image/png': png })]);
  toast(asset.mime === 'image/gif' ? '已复制 GIF 首帧为 PNG；完整动画请下载原图' : asset.mime === 'image/png' ? '图片已复制' : '已按原始尺寸复制为 PNG');
}

export function createViewer(callbacks) {
  let session;
  let asset;
  let selectionMode = 'bbox';
  let selections = [];
  let selection;
  let pointerStart;
  let previousMarkup;
  let firstNumber = 1;
  let saving = false;

  function metadata(output) {
    const panel = $('image-metadata');
    panel.hidden = !output || (!output.name && !output.bounding_box && !output.text_recognition);
    if (panel.hidden) return;
    const recognition = output.text_recognition;
    panel.innerHTML = `<h3>${esc(output.name || '图层信息')}</h3>
      ${output.description ? `<p>${esc(output.description)}</p>` : ''}
      ${output.z_index != null ? `<p>图层顺序 ${esc(output.z_index)}</p>` : ''}
      ${recognition?.text ? `<h3>识别的文字</h3><div class="ocr-text">${esc(recognition.text)}</div><button class="subtle-button" id="copy-ocr">${icon('copy')}复制文字</button>` : ''}
      <details><summary>位置与文字样式</summary><pre>${esc(JSON.stringify({ bounding_box: output.bounding_box, text_recognition: recognition }, null, 2))}</pre></details>`;
    if ($('copy-ocr')) $('copy-ocr').onclick = async () => {
      try {
        await navigator.clipboard.writeText(recognition.text);
        toast('文字已复制');
      } catch (error) { toast(error.message, true); }
    };
  }

  function resetSelection() {
    selections = [];
    selection = null;
    pointerStart = null;
    previousMarkup = null;
    firstNumber = 1;
    drawSelection();
  }

  function open(currentSession, selectedAsset, localEdit = false) {
    session = currentSession;
    asset = selectedAsset;
    $('viewer-image').src = assetURL(session.id, asset.id);
    $('viewer-title').textContent = asset.name;
    $('viewer-dimensions').textContent = `${asset.mime === 'image/gif' ? 'GIF 动图 · ' : ''}${asset.width ? `${asset.width} × ${asset.height} · ` : ''}${fileSize(asset.bytes)}`;
    $('viewer-copy').innerHTML = `${icon('copy')}${asset.mime === 'image/gif' ? '复制首帧' : '复制图片'}`;
    $('viewer-download').href = assetURL(session.id, asset.id, true);
    $('viewer-download').download = asset.name;
    $('viewer-stage').classList.remove('original');
    $('selection-toolbar').hidden = true;
    $('image-surface').classList.remove('selecting');
    resetSelection();
    $('viewer-layers').hidden = !callbacks.supportsLayers();
    metadata(session.turns.flatMap(turn => turn.outputs).find(output => output.asset_id === asset.id));
    if (!$('image-dialog').open) $('image-dialog').showModal();
    if (localEdit) startSelection();
  }

  function close() { $('image-dialog').close(); }

  function startSelection() {
    if (!$('selection-toolbar').hidden) return;
    const notice = callbacks.selectionNotice(asset);
    if (notice) { toast(notice, true); return; }
    $('selection-toolbar').hidden = false;
    $('image-surface').classList.add('selecting');
    resetSelection();
    const markup = callbacks.getMarkup(asset);
    if (markup) {
      firstNumber = markup.count + 1;
      previousMarkup = new Image();
      previousMarkup.onload = drawSelection;
      previousMarkup.src = markup.url;
    }
    drawSelection();
  }

  function coordinates(event) {
    const bounds = $('viewer-image').getBoundingClientRect();
    return {
      x: Math.min(999, Math.max(0, Math.round((event.clientX - bounds.left) / bounds.width * 1000))),
      y: Math.min(999, Math.max(0, Math.round((event.clientY - bounds.top) / bounds.height * 1000))),
    };
  }

  function drawSelection() {
    const canvas = $('selection-overlay');
    const image = $('viewer-image');
    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;
    const context = canvas.getContext('2d');
    if (previousMarkup?.complete && previousMarkup.naturalWidth) context.drawImage(previousMarkup, 0, 0);
    if (canvas.width && canvas.height) {
      drawEditRegions(context, canvas.width, canvas.height, selection ? [...selections, selection] : selections, firstNumber);
    }
    $('insert-selection').disabled = saving || !!pointerStart || !selections.length;
    $('undo-selection').disabled = saving || !selections.length;
    $('select-box').disabled = saving;
    $('select-point').disabled = saving;
    $('selection-hint').textContent = selections.length
      ? `新选 ${selections.length} 处 · 可继续框选或点选`
      : '可连续框选多个区域，也可切换点选';
  }

  $('image-surface').addEventListener('pointerdown', event => {
    if ($('selection-toolbar').hidden || saving) return;
    event.preventDefault();
    $('image-surface').setPointerCapture(event.pointerId);
    pointerStart = coordinates(event);
    selection = { mode: selectionMode, x1: pointerStart.x, y1: pointerStart.y, x2: pointerStart.x, y2: pointerStart.y };
    drawSelection();
  });

  $('image-surface').addEventListener('pointermove', event => {
    if (!pointerStart || selectionMode !== 'bbox') return;
    const end = coordinates(event);
    selection = {
      mode: 'bbox', x1: Math.min(pointerStart.x, end.x), y1: Math.min(pointerStart.y, end.y),
      x2: Math.max(pointerStart.x, end.x), y2: Math.max(pointerStart.y, end.y),
    };
    drawSelection();
  });

  $('image-surface').addEventListener('pointerup', event => {
    if (!pointerStart) return;
    pointerStart = null;
    $('image-surface').releasePointerCapture(event.pointerId);
    if (selection.mode === 'point' || (selection.x1 !== selection.x2 && selection.y1 !== selection.y2)) selections.push(selection);
    selection = null;
    drawSelection();
  });
  $('image-surface').addEventListener('pointercancel', () => {
    pointerStart = null;
    selection = null;
    drawSelection();
  });

  for (const [id, mode] of [['select-box', 'bbox'], ['select-point', 'point']]) {
    $(id).onclick = () => {
      selectionMode = mode;
      $('select-box').classList.toggle('active', mode === 'bbox');
      $('select-point').classList.toggle('active', mode === 'point');
      drawSelection();
    };
  }

  $('undo-selection').onclick = () => { selections.pop(); drawSelection(); };
  $('insert-selection').onclick = async () => {
    saving = true;
    drawSelection();
    try {
      if (await callbacks.onSelection(asset, selections)) close();
    } catch (error) { toast(error.message, true); }
    finally { saving = false; drawSelection(); }
  };
  $('viewer-close').onclick = close;
  $('viewer-edit').onclick = () => { if (callbacks.onEdit(asset)) close(); };
  $('viewer-select').onclick = startSelection;
  $('viewer-layers').onclick = () => { callbacks.onLayers(asset); close(); };
  $('viewer-zoom').onclick = () => $('viewer-stage').classList.toggle('original');
  $('viewer-copy').onclick = () => copyImage(session.id, asset).catch(error => toast(error.message, true));
  $('viewer-image').addEventListener('load', drawSelection);
  $('image-dialog').addEventListener('click', event => { if (event.target === $('image-dialog')) close(); });
  $('viewer-image').addEventListener('error', () => {
    $('viewer-dimensions').textContent = '浏览器无法预览此格式，可以下载原图或直接用作参考图。';
  });
  return { open };
}
