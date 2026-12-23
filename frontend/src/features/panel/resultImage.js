import { nomination, resultsFor } from '../../shared/data'
import { coverSource, drawTitleCover } from '../../shared/cover'

async function loadCover(source) {
  if (!coverSource(source)) return null
  const img = new Image()
  img.src = source
  try {
    await img.decode()
    return img
  } catch {
    return null
  }
}

function drawCover(ctx, image, title, x, y, width, height) {
  if (!image) return drawTitleCover(ctx, title, x, y, width, height)
  const factor = Math.min(image.naturalWidth / width, image.naturalHeight / height)
  const cropWidth = width * factor
  const cropHeight = height * factor
  ctx.drawImage(image, (image.naturalWidth - cropWidth) / 2, (image.naturalHeight - cropHeight) / 2, cropWidth, cropHeight, x, y, width, height)
}

export async function exportResults(state) {
  const { rows } = resultsFor(state)
  const [images] = await Promise.all([
    Promise.all(rows.map((film) => loadCover(film.image))),
    document.fonts.load('800 43px Unbounded', nomination.title + ' ' + rows.map((film) => film.title.toLocaleUpperCase('ru')).join(' ')),
    document.fonts.load('700 36px Golos', rows.map((film) => film.title).join(' ') + '0123456789%,'),
  ])
  const canvas = document.createElement('canvas')
  canvas.width = 1200
  canvas.height = 286 + 153 * rows.length + 44
  const { width, height } = canvas
  const ctx = canvas.getContext('2d')
  ctx.fillStyle = '#f0e7d8'
  ctx.fillRect(0, 0, width, height)
  ctx.fillStyle = '#321b1a'
  ctx.fillRect(0, 0, width, 224)
  ctx.strokeStyle = '#9b6b50'
  ctx.strokeRect(20.5, 20.5, width - 41, height - 41)
  ctx.strokeRect(27.5, 27.5, width - 55, 169)
  ctx.fillStyle = '#e5bb83'
  ctx.font = '700 23px Golos, Arial'
  ctx.fillText(state.closed ? 'ИТОГИ ГОЛОСОВАНИЯ' : 'ХОД ГОЛОСОВАНИЯ', 70, 91)
  ctx.fillStyle = '#faebd8'
  ctx.font = '800 43px Unbounded, Arial'
  ctx.fillText(nomination.title, 70, 154, 1060)

  if (!rows.length) {
    ctx.fillStyle = '#654a45'
    ctx.font = '700 30px Golos, Arial'
    ctx.fillText('В номинации пока нет дел', 70, 290)
  }

  rows.forEach((film, index) => {
    const y = 247 + index * 153
    const leading = state.closed && film.winner
    drawCover(ctx, images[index], film.title, 70, y + 6, 251, 121)
    ctx.fillStyle = '#321b1a'
    ctx.font = '700 36px Golos, Arial'
    ctx.fillText(film.title, 350, y + 55, 590)
    ctx.fillStyle = '#dbc6af'
    ctx.fillRect(350, y + 76, 630, 13)
    ctx.fillStyle = leading ? '#7a2527' : '#9d5346'
    ctx.fillRect(350, y + 76, 630 * film.percent / 100, 13)
    ctx.textAlign = 'right'
    ctx.font = '700 39px Golos, Arial'
    ctx.fillText(film.label, 1130, y + 87)
    ctx.textAlign = 'left'
    ctx.fillStyle = '#c9ae98'
    ctx.fillRect(70, y + 143, 1060, 1)
  })
  const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/png'))
  if (!blob) throw new Error('Не удалось создать изображение.')
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.download = 'gers-film-awards-results.png'
  link.href = downloadUrl
  link.hidden = true
  document.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(downloadUrl), 1000)
}





