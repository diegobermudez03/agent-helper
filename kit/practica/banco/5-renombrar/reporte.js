function reporteDiario(pedidos) {
  return pedidos.map((p) => calcularTotal(p.items))
}
