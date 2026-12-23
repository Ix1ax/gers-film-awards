export function coverSource(source) {
  return source && !/(?:^|\/)media\/cinema\.jpg(?:[?#].*)?$/.test(source) ? source : ''
}

export function drawTitleCover(ctx, title, x, y, width, height) {
  const name = title.toLocaleUpperCase('ru')
  const maxWidth = width * .88
  const font = (size) => `800 ${size}px Unbounded, Arial, sans-serif`
  ctx.save()
  ctx.fillStyle = '#351917'
  ctx.fillRect(x, y, width, height)
  const largest = height * .255
  ctx.font = font(largest)
  const measured = ctx.measureText(name).width
  if (measured > maxWidth) ctx.font = font(Math.max(height * .095, largest * maxWidth / measured))
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  for (const [offset, color] of [[.20, '#a7755e'], [.50, '#f4d0a0'], [.80, '#a7755e']]) {
    ctx.fillStyle = color
    ctx.fillText(name, x + width / 2, y + height * offset, maxWidth)
  }
  ctx.restore()
}
