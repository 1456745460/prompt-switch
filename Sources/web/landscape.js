const canvas = document.querySelector('canvas')
const dark = matchMedia('(prefers-color-scheme: dark)')
const reduce = matchMedia('(prefers-reduced-motion: reduce)')
let light = 0
let animation

export function landscape(active) {
  cancelAnimationFrame(animation)
  const start = performance.now()
  const from = light
  const to = Number(active)
  function frame(now) {
    const progress = reduce.matches || from === to ? 1 : Math.min(1, (now - start) / 480)
    light = from + (to - from) * progress * progress * (3 - 2 * progress)
    paint()
    if (progress < 1) animation = requestAnimationFrame(frame)
  }
  frame(start)
}

function paint() {
  const { clientWidth: width, clientHeight: height } = canvas
  if (!width || !height) return
  const ratio = devicePixelRatio
  if (canvas.width !== Math.round(width * ratio) || canvas.height !== Math.round(height * ratio)) {
    canvas.width = Math.round(width * ratio)
    canvas.height = Math.round(height * ratio)
  }
  const ctx = canvas.getContext('2d')
  const scale = (ratio * height) / 136
  ctx.setTransform(scale, 0, 0, scale, canvas.width - 460 * scale, 0)
  const sky = dark.matches ? '#303340' : '#ffefdf'
  const ink = '#293845'
  ctx.fillStyle = sky
  ctx.fillRect(-width, 0, width + 462, 138)
  const glow = ctx.createLinearGradient(30, 0, 430, 80)
  glow.addColorStop(0, sky)
  glow.addColorStop(1, dark.matches ? '#745055' : '#ffd5ab')
  ctx.fillStyle = glow
  ctx.fillRect(0, 0, 462, 138)
  for (const r of [68, 49, 31]) {
    ctx.fillStyle = r === 31 ? '#ff7840' : '#ffffff2b'
    ctx.beginPath()
    ctx.arc(292 + 24 * light, 62 - 25 * light, r, 0, 2 * Math.PI)
    ctx.fill()
  }
  ctx.fillStyle = '#ffffff99'
  for (const [x, y, w] of [
    [210, 44, 54],
    [240, 49, 39],
    [354, 32, 68],
    [331, 37, 33],
  ])
    ctx.fillRect(x, y, w, 2)
  function ridge(color, points) {
    ctx.beginPath()
    ctx.moveTo(points[0][0], 138)
    for (const point of points) ctx.lineTo(...point)
    ctx.lineTo(462, 138)
    ctx.fillStyle = color
    ctx.fill()
  }
  function pine(x, y, h) {
    for (let i = 0; i < 3; i++) {
      const top = y - h + i * h * 0.2
      const span = h * (0.095 + i * 0.036)
      ctx.beginPath()
      ctx.moveTo(x, top)
      ctx.lineTo(x - span, top + h * 0.48)
      ctx.lineTo(x + span, top + h * 0.48)
      ctx.fill()
    }
    ctx.fillRect(x - h * 0.018, y - h * 0.2, h * 0.036, h * 0.23)
  }
  ridge('#f29766', [
    [0, 136],
    [126, 88],
    [153, 94],
    [194, 72],
    [209, 75],
    [244, 59],
    [286, 83],
    [324, 59],
    [348, 65],
    [389, 42],
    [421, 53],
    [462, 27],
  ])
  ridge('#db6945', [
    [0, 136],
    [107, 94],
    [126, 97],
    [154, 89],
    [171, 93],
    [199, 86],
    [213, 90],
    [235, 82],
    [278, 93],
    [308, 87],
    [339, 67],
    [355, 69],
    [405, 48],
    [462, 66],
  ])
  ridge('#8f4f4a', [
    [70, 136],
    [175, 115],
    [223, 89],
    [237, 89],
    [265, 100],
    [295, 105],
    [350, 86],
    [376, 80],
    [402, 65],
    [426, 64],
    [462, 46],
  ])
  ridge('#385257', [
    [0, 136],
    [132, 121],
    [167, 101],
    [203, 107],
    [231, 117],
    [282, 126],
    [320, 110],
    [359, 104],
    [405, 75],
    [462, 70],
  ])
  for (let i = 0; i < 32; i++) pine(315 + i * 5, Math.max(72, 123 - i * 2.9), 10 + ((i * 19) % 22))
  ridge(ink, [
    [106, 136],
    [163, 123],
    [219, 127],
    [281, 132],
    [351, 116],
    [391, 96],
    [415, 98],
    [462, 77],
  ])
  for (const tree of [
    [344, 120, 33],
    [369, 113, 51],
    [387, 102, 25],
    [403, 101, 53],
    [427, 96, 76],
    [447, 91, 43],
    [458, 90, 63],
    [176, 128, 40],
    [157, 131, 23],
    [196, 132, 31],
  ])
    pine(...tree)
  ctx.strokeStyle = dark.matches ? 'white' : ink
  ctx.lineWidth = 1.4
  for (const [x, y, r] of [
    [168, 40, 6],
    [188, 27, 8],
    [203, 33, 4],
  ]) {
    const center = x + light * 21
    ctx.beginPath()
    ctx.moveTo(center - r, y - 3)
    ctx.quadraticCurveTo(center - 2, y - 3, center, y)
    ctx.quadraticCurveTo(center + 2, y - 4, center + r, y - 4)
    ctx.stroke()
  }
  const fade = ctx.createLinearGradient(32, 0, 222, 0)
  fade.addColorStop(0, sky)
  fade.addColorStop(1, sky + '00')
  ctx.fillStyle = fade
  ctx.fillRect(0, 0, 224, 138)
}
new ResizeObserver(paint).observe(canvas)
dark.addEventListener('change', paint)
