import { existsSync, readdirSync } from 'node:fs'
import path from 'node:path'

import nextConfig from '../next.config'
import { buildStartOptions, DEFAULT_MODEL, MODEL_OPTIONS, THINKING_STOPS } from '../src/lib/models'
import { getConfig, startAgent, stopAgent } from '../src/services/api'

type Rewrite = {
  source: string
  destination: string
}

function assert(condition: unknown, message: string): asserts condition {
  if (!condition) {
    throw new Error(message)
  }
}

async function getRewrites(): Promise<Rewrite[]> {
  const rewrites = nextConfig.rewrites
  assert(typeof rewrites === 'function', 'next.config.ts should define async rewrites()')

  const result = await rewrites()
  if (Array.isArray(result)) {
    return result as Rewrite[]
  }

  return [
    ...((result.beforeFiles ?? []) as Rewrite[]),
    ...((result.afterFiles ?? []) as Rewrite[]),
    ...((result.fallback ?? []) as Rewrite[]),
  ]
}

function requestUrl(input: Parameters<typeof fetch>[0]) {
  if (typeof input === 'string' || input instanceof URL) {
    return new URL(input, 'http://localhost:3000')
  }
  return new URL(input.url)
}

function getRequestBody(init: RequestInit | undefined) {
  assert(typeof init?.body === 'string', 'POST request should include a JSON string body')
  return JSON.parse(init.body) as Record<string, unknown>
}

async function verifyRewriteContract() {
  const originalBackendUrl = process.env.AGENT_BACKEND_URL
  process.env.AGENT_BACKEND_URL = 'http://localhost:8000/'

  try {
    const rewrites = await getRewrites()
    assert(
      rewrites.some(
        (rewrite) => rewrite.source === '/api/get_config' && rewrite.destination === 'http://localhost:8000/get_config',
      ),
      'next.config.ts should rewrite /api/get_config to /get_config on the Go backend',
    )
    assert(
      rewrites.some(
        (rewrite) => rewrite.source === '/api/startAgent' && rewrite.destination === 'http://localhost:8000/startAgent',
      ),
      'next.config.ts should rewrite /api/startAgent to /startAgent on the Go backend',
    )
    assert(
      rewrites.some(
        (rewrite) => rewrite.source === '/api/stopAgent' && rewrite.destination === 'http://localhost:8000/stopAgent',
      ),
      'next.config.ts should rewrite /api/stopAgent to /stopAgent on the Go backend',
    )
  } finally {
    if (originalBackendUrl) {
      process.env.AGENT_BACKEND_URL = originalBackendUrl
    } else {
      process.env.AGENT_BACKEND_URL = ''
    }
  }
}

async function verifyRouteHandlersRemoved() {
  const apiDir = path.join(process.cwd(), 'app', 'api')
  if (!existsSync(apiDir)) {
    return
  }

  const pendingDirs = [apiDir]
  while (pendingDirs.length > 0) {
    const currentDir = pendingDirs.pop()
    assert(currentDir, 'Expected a directory to scan')

    for (const entry of readdirSync(currentDir, { withFileTypes: true })) {
      const entryPath = path.join(currentDir, entry.name)
      if (entry.isDirectory()) {
        pendingDirs.push(entryPath)
      }
      assert(!entryPath.endsWith(`${path.sep}route.ts`), `${entryPath} should not exist`)
    }
  }
}

async function verifyApiClientRequests() {
  const originalFetch = globalThis.fetch
  const seenPaths: string[] = []
  const startBodies: Record<string, unknown>[] = []

  globalThis.fetch = (async (input, init) => {
    const url = requestUrl(input)
    seenPaths.push(url.pathname)

    if (url.pathname === '/api/get_config') {
      assert(init?.method === 'GET', 'GET /api/get_config should use GET')
      assert(url.searchParams.get('uid') === '1234', 'GET /api/get_config should pass the requested uid')
      assert(
        url.searchParams.get('channel') === 'test-channel',
        'GET /api/get_config should pass the requested channel',
      )

      return Response.json({
        code: 0,
        data: {
          app_id: 'stub-app-id',
          token: 'stub-token',
          uid: '1234',
          channel_name: 'test-channel',
          agent_uid: '9999',
        },
        msg: 'success',
      })
    }

    if (url.pathname === '/api/startAgent') {
      assert(init?.method === 'POST', 'POST /api/startAgent should use POST')
      const body = getRequestBody(init)
      assert(body.channelName === 'test-channel', 'POST /api/startAgent should include channelName')
      assert(body.rtcUid === 9999, 'POST /api/startAgent should include rtcUid')
      assert(body.userUid === 1234, 'POST /api/startAgent should include userUid')
      startBodies.push(body)
      assert(typeof body.model === 'string' && body.model.length > 0, 'POST /api/startAgent should include the model ID')

      return Response.json({
        code: 0,
        data: {
          agent_id: 'mock-agent-id',
          channel_name: 'test-channel',
          status: 'started',
        },
        msg: 'success',
      })
    }

    if (url.pathname === '/api/stopAgent') {
      assert(init?.method === 'POST', 'POST /api/stopAgent should use POST')
      const body = getRequestBody(init)
      assert(body.agentId === 'mock-agent-id', 'POST /api/stopAgent should include agentId')
      return Response.json({ code: 0, msg: 'success' })
    }

    return Response.json({ detail: `Unexpected request path: ${url.pathname}` }, { status: 404 })
  }) as typeof fetch

  try {
    const config = await getConfig({ uid: 1234, channel: 'test-channel' })
    assert(config.token === 'stub-token', 'GET /api/get_config should return response data')

    const agentId = await startAgent('test-channel', 9999, 1234, { model: 'models/gemini-live-duplex-1' })
    assert(agentId === 'mock-agent-id', 'POST /api/startAgent should return the agent id')
    assert(!('thinkingLevel' in startBodies[0]), 'POST /api/startAgent should omit thinkingLevel when unset')
    await startAgent('test-channel', 9999, 1234, { model: 'models/gemini-live-duplex-1', thinkingLevel: 'high' })
    assert(startBodies[1].thinkingLevel === 'high', 'POST /api/startAgent should send the selected thinkingLevel')

    await startAgent('test-channel', 9999, 1234, { model: 'models/gemini-live-1', thinkingLevel: 'low' })
    assert(startBodies[2].model === 'models/gemini-live-1' && startBodies[2].thinkingLevel === 'low', 'POST /api/startAgent should send Duplex 1 with a thinkingLevel')
    await startAgent('test-channel', 9999, 1234, { model: 'models/gemini-3.8-live' })
    assert(startBodies[3].model === 'models/gemini-3.8-live', 'POST /api/startAgent should send a 3.8 model when asked')
    await startAgent('test-channel', 9999, 1234, { model: 'models/gemini-3.8-live-extended-thinking', thinkingLevel: 'low' })
    assert(startBodies[4].thinkingLevel === 'low', 'POST /api/startAgent should send thinkingLevel for 3.8 extended thinking')

    // Picker contract: Gemini 4 Live is the default and first option, and every
    // option is sent as the model id. Plain 3.8 never carries a thinking level.
    assert(DEFAULT_MODEL === 'models/gemini-live-duplex-1' && MODEL_OPTIONS[0].id === DEFAULT_MODEL, 'Gemini Live Duplex 1 should be the default and first option')
    assert(MODEL_OPTIONS[1].id === 'models/gemini-live-1', 'Gemini Live 1 should be the second option')
    assert(MODEL_OPTIONS.length === 5, 'Dropdown should offer five models')
    assert(
      JSON.stringify(MODEL_OPTIONS.map(o => o.hint)) ===
        JSON.stringify(['Default · English only · thinking level optional', 'Thinking level optional', 'Thinking level optional', 'Previous generation', 'Previous generation · thinking level optional']),
      'Dropdown hints should match the documented text',
    )
    startBodies.length = 0
    for (const option of MODEL_OPTIONS) {
      await startAgent('test-channel', 9999, 1234, buildStartOptions(option.id, 'low'))
    }
    assert(startBodies.map(b => b.model).join() === MODEL_OPTIONS.map(o => o.id).join(), 'Client should send each dropdown model id')
    for (const body of startBodies) {
      const supports = MODEL_OPTIONS.find(o => o.id === body.model)!.supportsThinkingLevel
      assert(supports ? body.thinkingLevel === 'low' : !('thinkingLevel' in body), `thinkingLevel should be sent only when ${body.model} supports it`)
    }
    assert(!('thinkingLevel' in buildStartOptions('models/gemini-3.8-live', 'high')), 'Plain 3.8 should never send a thinking level')
    assert(!('thinkingLevel' in buildStartOptions('models/gemini-live-duplex-1', undefined)), 'No thinking level should be sent when none is set')

    assert(THINKING_STOPS.map(s => s.label).join() === 'Default,Low,Medium,High' && THINKING_STOPS[0].level === undefined, 'Thinking slider should have stops Default (unset), Low, Medium, High')

    await stopAgent(agentId)

    assert(
      JSON.stringify(seenPaths) === JSON.stringify(['/api/get_config', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/startAgent', '/api/stopAgent']),
      'API client should call the unversioned /api paths',
    )
  } finally {
    globalThis.fetch = originalFetch
  }
}

async function main() {
  await verifyRewriteContract()
  await verifyRouteHandlersRemoved()
  await verifyApiClientRequests()
  console.log('API contract checks passed')
}

main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
