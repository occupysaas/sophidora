// Reads the API contract and gives each operation its types.
import contract from '../../api/openapi.json' with { type: 'json' }
import type { operations } from '../src/api/schema'

export type OperationId = keyof operations
type Json<T> = T extends { content: { 'application/json': infer B } } ? B : undefined
type Responses<Id extends OperationId> = operations[Id]['responses']
type Success = 200 | 201
/** What a successful call returns, or undefined when there is no JSON. */
export type Reply<Id extends OperationId> = [Success & keyof Responses<Id>] extends [never] ? undefined : Json<Responses<Id>[Success & keyof Responses<Id>]>
export type RequestBody<Id extends OperationId> = Json<NonNullable<operations[Id]['requestBody']>>

export interface Parameter {
  name: string
  in: string
  required?: boolean
  schema: object
}
export interface Operation {
  id: OperationId
  method: string
  path: string
  pattern: RegExp
  names: string[]
  parameters: Parameter[]
  status: number
}

export const operationList: Operation[] = Object.entries(contract.paths).flatMap(([path, methods]) =>
  Object.entries(methods as Record<string, { operationId: string; parameters?: Parameter[]; responses: Record<string, unknown> }>).map(([method, op]) => ({
    id: op.operationId as OperationId,
    method: method.toUpperCase(),
    path,
    pattern: new RegExp(`^${path.replace(/[.]/g, '\\.').replace(/\{\w+\}/g, '([^/]+)')}$`),
    names: [...path.matchAll(/\{(\w+)\}/g)].map((m) => m[1]!),
    parameters: op.parameters ?? [],
    status: [201, 204, 200, 302, 303].find((s) => String(s) in op.responses)!,
  })),
)
