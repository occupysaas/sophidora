/** Thrown by a handler to answer with an error in the API's error format. */
export class ApiError extends Error {
  readonly status: number
  readonly fields?: Record<string, string>
  constructor(status: number, message: string, fields?: Record<string, string>) {
    super(message)
    this.status = status
    this.fields = fields
  }
}
export const notFound = () => new ApiError(404, 'There is nothing at this address.')
