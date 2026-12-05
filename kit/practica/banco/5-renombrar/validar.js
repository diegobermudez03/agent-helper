function pedidoValido(items) {
  return items.length > 0 && calcularTotal(items) > 0
}
