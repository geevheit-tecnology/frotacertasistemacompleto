'use client';
import { useTheme } from 'next-themes';
import { useEffect, useState } from 'react';

export function ThemeSelector() {
 const {theme, setTheme} = useTheme();
 const [mounted, setMounted] = useState(false);
 useEffect(() => setMounted(true), []);
 return <label className="theme-selector">Tema
  <select aria-label="Tema da interface" value={mounted ? theme : 'system'} disabled={!mounted} onChange={event => setTheme(event.target.value)}>
   <option value="system">Sistema</option>
   <option value="light">Claro</option>
   <option value="dark">Escuro</option>
  </select>
 </label>;
}
