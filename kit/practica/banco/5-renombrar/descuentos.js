function aplicarCupon(items, cupon) {
  const base = calcularTotal(items)
  return cupon === "DIEZ" ? base * 0.9 : base
}
