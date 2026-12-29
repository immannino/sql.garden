// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest'
import { touchRole } from './useCanvasTouch'

afterEach(() => { document.body.innerHTML = '' })

const role = (inner: string) => {
  document.body.innerHTML = `<div id="viewport">${inner}</div>`
  return touchRole(document.querySelector('#hit')!, document.querySelector('#viewport')!)
}

describe('touchRole', () => {
  it('pans from empty canvas and from a card that has nothing to scroll', () => {
    expect(role('<div id="hit"></div>')).toBe('pan')
    expect(role('<div class="node-slot"><div id="hit">note</div></div>')).toBe('pan')
  })

  it("drags a card by its title bar or a resize edge, the name included", () => {
    expect(role('<div class="node-slot"><div class="card-header"><span id="hit">q</span></div></div>')).toBe('handle')
    expect(role('<div class="node-slot"><div class="rh-se" id="hit"></div></div>')).toBe('handle')
  })

  it('leaves controls to the browser', () => {
    expect(role('<div class="node-slot"><div class="card-header"><button id="hit">x</button></div></div>')).toBe('native')
    expect(role('<div class="node-slot"><div class="cm-editor"><div id="hit"></div></div></div>')).toBe('native')
  })

  it('drags a section by its body only once it is selected', () => {
    expect(role('<div class="node-slot"><div class="section-card" id="hit"></div></div>')).toBe('pan')
    expect(role('<div class="node-slot"><div class="section-card selected" id="hit"></div></div>')).toBe('handle')
  })
})
