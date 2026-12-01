export function drawEditRegions(context, width, height, selections, firstNumber = 1) {
  const scale = Math.min(width, height);
  const lineWidth = Math.max(2, Math.round(scale / 160));
  const fontSize = Math.max(14, Math.round(scale / 32));
  const padding = fontSize / 4;
  context.lineWidth = lineWidth;
  context.font = `600 ${fontSize}px sans-serif`;
  context.textBaseline = 'top';
  selections.forEach((selection, index) => {
    const x = selection.x1 / 1000 * width;
    const y = selection.y1 / 1000 * height;
    const radius = Math.max(8, scale / 40);
    context.strokeStyle = '#e14947';
    if (selection.mode === 'point') {
      context.beginPath();
      context.arc(x, y, radius, 0, Math.PI * 2);
      context.stroke();
    } else {
      context.strokeRect(x, y, (selection.x2 - selection.x1) / 1000 * width, (selection.y2 - selection.y1) / 1000 * height);
    }
    const label = String(firstNumber + index);
    const labelWidth = context.measureText(label).width + padding * 2;
    const labelHeight = fontSize + padding * 2;
    const labelX = Math.max(0, Math.min(width - labelWidth, x + (selection.mode === 'point' ? radius : 0)));
    const labelY = Math.max(0, Math.min(height - labelHeight, y));
    context.fillStyle = '#e14947';
    context.fillRect(labelX, labelY, labelWidth, labelHeight);
    context.fillStyle = '#ffffff';
    context.fillText(label, labelX + padding, labelY + padding);
  });
}

export async function createEditMarkup(image, selections, previousURL = '', firstNumber = 1) {
  const width = image.naturalWidth;
  const height = image.naturalHeight;
  if (!width || !height) throw new Error('请等待原图加载完成后再添加标记。');
  if (width * height > 16777216) throw new Error('OpenAI 局部编辑的底图不能超过 16,777,216 像素。');
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext('2d');
  if (previousURL) {
    const previous = new Image();
    previous.src = previousURL;
    await previous.decode();
    context.drawImage(previous, 0, 0);
  }
  drawEditRegions(context, width, height, selections, firstNumber);
  const blob = await new Promise((resolve, reject) => canvas.toBlob(
    result => result ? resolve(result) : reject(new Error('无法创建局部编辑标记。')), 'image/png',
  ));
  return new File([blob], 'edit-markup.png', { type: 'image/png' });
}
