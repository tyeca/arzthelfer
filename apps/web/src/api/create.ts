import { DemoApi } from './demo'
import { HttpApi } from './http'
import type { Api } from './types'

// VITE_API_MODE=demo builds a panel that runs entirely on fictitious data in
// the browser (for demos before the api is deployed). Default: the real /v1.
export function createApi(): Api {
  return import.meta.env.VITE_API_MODE === 'demo' ? new DemoApi() : new HttpApi('/v1')
}
