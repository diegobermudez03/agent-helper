function puntosGanados(items) {
  // Un punto por cada 10 de compra (calcularTotal sin impuestos).
  return Math.floor(calcularTotal(items) / 10)
}
