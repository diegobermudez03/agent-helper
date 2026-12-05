function costoEnvio(items) {
  // Envío gratis desde 100.
  return calcularTotal(items) >= 100 ? 0 : 8
}
