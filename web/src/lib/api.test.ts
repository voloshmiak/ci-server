import { describe, expect, it } from 'vitest'
import { ApiError, describeRunError, productFieldOf, projectFieldOf } from './api'

describe('ApiError', () => {
  it('extracts the wire field from a 400 message', () => {
    const e = new ApiError(400, 'repoUrl: must be a valid URL')
    expect(e.field).toBe('repoUrl')
    expect(e.message).toBe('must be a valid URL')
    expect(e.status).toBe(400)
  })

  it('ignores unknown prefixes and non-400 statuses', () => {
    expect(new ApiError(400, 'invalid product id').field).toBeNull()
    expect(new ApiError(400, 'something: odd').field).toBeNull()
    expect(new ApiError(409, 'name: x').field).toBeNull()
  })
})

describe('field mapping', () => {
  it('maps project name conflict to name', () => {
    expect(projectFieldOf(new ApiError(409, 'project name already exists'))).toBe('name')
  })

  it('maps a cycle to dependsOn', () => {
    expect(projectFieldOf(new ApiError(409, 'dependency cycle: a -> b -> a'))).toBe('dependsOn')
  })

  it('leaves other conflicts at form level', () => {
    expect(projectFieldOf(new ApiError(409, 'project has dependents'))).toBeNull()
    expect(projectFieldOf(new ApiError(500, 'name taken'))).toBeNull()
  })

  it('maps product errors to name only', () => {
    expect(productFieldOf(new ApiError(409, 'product name already exists'))).toBe('name')
    expect(productFieldOf(new ApiError(400, 'name: must not be empty'))).toBe('name')
    expect(productFieldOf(new ApiError(409, 'project name already exists'))).toBeNull()
  })
})

describe('describeRunError', () => {
  it('shows an active build as a warning with the server message', () => {
    const notice = describeRunError(new ApiError(409, 'project already has an active build'))
    expect(notice).toEqual({ kind: 'warn', text: 'project already has an active build' })
  })

  it('shows other failures as errors', () => {
    expect(describeRunError(new ApiError(404, 'project not found'))).toEqual({
      kind: 'error',
      text: 'project not found',
    })
    expect(describeRunError('boom')).toEqual({ kind: 'error', text: 'Failed to start the run' })
  })
})
