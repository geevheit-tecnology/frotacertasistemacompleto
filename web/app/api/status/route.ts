import createClient from 'openapi-fetch';
import type { paths } from '../../../lib/api.generated';
export const dynamic = 'force-dynamic';
export async function GET() {
 const client = createClient<paths>({baseUrl:process.env.API_BASE_URL ?? 'http://127.0.0.1:8080'});
 try {
  const [health, ready] = await Promise.allSettled([
   client.GET('/health', {signal:AbortSignal.timeout(3000), cache:'no-store'}),
   client.GET('/ready', {signal:AbortSignal.timeout(3000), cache:'no-store'})
  ]);
  return Response.json({api: health.status === 'fulfilled' && health.value.data?.status === 'ok', database: ready.status === 'fulfilled' && ready.value.data?.status === 'ready'}, {headers:{'Cache-Control':'no-store'}});
 } catch { return Response.json({api:false, database:false}, {headers:{'Cache-Control':'no-store'}}); }
}
