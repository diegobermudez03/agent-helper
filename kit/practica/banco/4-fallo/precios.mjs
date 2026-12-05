// Precio final de un producto: primero el descuento, después el impuesto
// sobre el precio ya rebajado.
export function precioFinal(precio, descuento, impuesto) {
  const conDescuento = precio - precio * descuento
  return Math.round((conDescuento + precio * impuesto) * 100) / 100
}
