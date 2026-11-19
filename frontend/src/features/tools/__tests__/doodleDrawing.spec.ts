import { describe, expect, it } from 'vitest'
import { drawingBounds, hitDrawingObject, moveDrawingObject, type DrawingObject } from '../doodleDrawing'

const shape: DrawingObject = { id: 'shape', tool: 'rectangle', points: [{ x: .1, y: .2 }, { x: .4, y: .6 }], color: '#278b55', width: 3 }

describe('doodle object geometry', () => {
  it('selects shape interiors but excludes empty ellipse corners and eraser marks', () => {
    expect(hitDrawingObject(shape, { x: .25, y: .4 }, 1000, 600)).toBe(true)
    expect(hitDrawingObject({ ...shape, tool: 'ellipse' }, { x: .1, y: .2 }, 1000, 600)).toBe(false)
    expect(hitDrawingObject({ ...shape, tool: 'eraser' }, { x: .25, y: .4 }, 1000, 600)).toBe(false)
  })

  it('tests freehand segments rather than selecting their entire bounding rectangle', () => {
    const stroke = { ...shape, tool: 'brush' as const, points: [{ x: .1, y: .1 }, { x: .8, y: .8 }] }
    expect(hitDrawingObject(stroke, { x: .45, y: .45 }, 1000, 600)).toBe(true)
    expect(hitDrawingObject(stroke, { x: .1, y: .8 }, 1000, 600)).toBe(false)
  })

  it('selects an arrowhead wing at higher canvas zoom', () => {
    const arrow: DrawingObject = { ...shape, tool: 'arrow', points: [{ x: .1, y: .1 }, { x: .6, y: .6 }] }
    const angle = Math.atan2(300, 500)
    const headWing = {
      x: .6 - 12 * Math.cos(angle + Math.PI / 6) / 1000,
      y: .6 - 12 * Math.sin(angle + Math.PI / 6) / 600,
    }

    expect(hitDrawingObject(arrow, headWing, 1000, 600, 3)).toBe(true)
  })

  it('moves an object without mutating its history snapshot', () => {
    const moved = moveDrawingObject(shape, .2, -.1)
    expect(drawingBounds(moved)).toEqual({ x: .3, y: .1, width: .3, height: .4 })
    expect(shape.points[0]).toEqual({ x: .1, y: .2 })
  })
})
