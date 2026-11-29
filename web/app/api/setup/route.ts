import createClient from 'openapi-fetch';
import type { components, paths } from '../../../lib/api.generated';

export const dynamic = 'force-dynamic';

function api() {
  return createClient<paths>({
    baseUrl: process.env.API_BASE_URL ?? 'http://127.0.0.1:8080',
  });
}

function reply(data: unknown, status: number) {
  return Response.json(data, { status, headers: { 'Cache-Control': 'no-store' } });
}

function unavailable() {
  return reply({ error: { message: 'Configuração inicial indisponível. Tente novamente.' } }, 503);
}

export async function GET() {
  try {
    const { data, response } = await api().GET('/api/v1/setup', {
      cache: 'no-store',
      signal: AbortSignal.timeout(8000),
    });
    return data ? reply(data, response.status) : unavailable();
  } catch {
    return unavailable();
  }
}

export async function POST(request: Request) {
  let input: components['schemas']['InstallationSetup'];
  try {
    const raw = await request.text();
    if (Buffer.byteLength(raw) > 16 * 1024) throw new Error('invalid body');
    input = JSON.parse(raw);
  } catch {
    return reply({ error: { message: 'Envie os dados do cadastro em JSON.' } }, 400);
  }
  try {
    const { data, error, response } = await api().POST('/api/v1/setup', {
      body: input,
      signal: AbortSignal.timeout(10000),
    });
    if (response.status >= 500) return unavailable();
    return reply(data ?? error ?? { error: { message: 'Cadastro não concluído.' } }, response.status);
  } catch {
    return unavailable();
  }
}
