// Iconos del panel (docs/DESIGN.md, 3.7): SVG en línea de 16 px, trazo de
// 1,5 px y currentColor, dibujados aquí (sin biblioteca ni archivos de
// terceros). Solo donde el texto no cabe y el significado es universal.
// Un botón de icono lleva siempre aria-label y title.

self.AHIcons = (() => {
  const PATHS = {
    send: 'M3 8h9M8.5 4.5 12 8l-3.5 3.5',
    attach: 'M10.5 5.5 6 10a1.4 1.4 0 0 0 2 2l5-5a2.8 2.8 0 0 0-4-4L4 8a4.2 4.2 0 0 0 6 6l4-4',
    plus: 'M8 3v10M3 8h10',
    list: 'M3 4.5h10M3 8h10M3 11.5h6',
    chevron: 'M4.5 6.5 8 10l3.5-3.5',
    close: 'M4 4l8 8M12 4l-8 8',
  }
  const NS = 'http://www.w3.org/2000/svg'
  function icon(name) {
    const svg = document.createElementNS(NS, 'svg')
    svg.setAttribute('viewBox', '0 0 16 16')
    svg.setAttribute('width', '16')
    svg.setAttribute('height', '16')
    svg.setAttribute('aria-hidden', 'true')
    svg.setAttribute('class', 'ico')
    const p = document.createElementNS(NS, 'path')
    p.setAttribute('d', PATHS[name])
    svg.append(p)
    return svg
  }
  return { icon }
})()
