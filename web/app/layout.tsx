import type { Metadata } from 'next';
import { Providers } from '../components/providers';
import './globals.css';
export const metadata: Metadata = {title:'FrotaCerta | Gestão de frota', description:'Plataforma de gestão de frota, manutenção e operação.'};
export default function Layout({children}: Readonly<{children: React.ReactNode}>) {
 return <html lang="pt-BR" suppressHydrationWarning><body><Providers>{children}</Providers></body></html>;
}
