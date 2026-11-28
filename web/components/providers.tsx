'use client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useState } from 'react';
import { ThemeProvider } from 'next-themes';
export function Providers({children}: {children: React.ReactNode}) {
 const [client] = useState(() => new QueryClient({defaultOptions:{queries:{retry:1, staleTime:15000}}}));
 return <ThemeProvider attribute="data-theme" defaultTheme="system" enableSystem storageKey="frotacerta-theme" disableTransitionOnChange><QueryClientProvider client={client}>{children}</QueryClientProvider></ThemeProvider>;
}
