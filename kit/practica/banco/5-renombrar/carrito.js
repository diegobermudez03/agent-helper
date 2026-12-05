// Suma el importe de los productos del carrito.
function calcularTotal(items) {
  return items.reduce((s, i) => s + i.precio * i.cantidad, 0)
}

function calcularTotalConIva(items, iva) {
  return calcularTotal(items) * (1 + iva)
}
