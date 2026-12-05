import { test } from 'node:test'
import assert from 'node:assert/strict'
import { precioFinal } from './precios.mjs'

test('sin descuento', () => {
  assert.equal(precioFinal(50, 0, 0.19), 59.5)
})

test('el impuesto va sobre el precio con descuento', () => {
  assert.equal(precioFinal(100, 0.1, 0.19), 107.1)
})
