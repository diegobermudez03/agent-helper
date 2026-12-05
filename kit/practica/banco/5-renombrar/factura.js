function factura(cliente, items) {
  return { cliente, total: calcularTotal(items), conIva: calcularTotalConIva(items, 0.19) }
}
