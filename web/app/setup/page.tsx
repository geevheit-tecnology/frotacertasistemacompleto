'use client';

import Link from 'next/link';
import { useEffect, useState, type FormEvent } from 'react';
import type { components } from '../../lib/api.generated';
import styles from './setup.module.css';

type SetupState = 'checking' | 'open' | 'closed' | 'unavailable' | 'created';

export default function SetupPage() {
  const [state, setState] = useState<SetupState>('checking');
  const [message, setMessage] = useState('');
  const [pending, setPending] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    fetch('/api/setup', { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error();
        const { available } = await response.json();
        setState(available ? 'open' : 'closed');
      })
      .catch(() => {
        if (!controller.signal.aborted) setState('unavailable');
      });
    return () => controller.abort();
  }, []);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setMessage('');
    const fields = new FormData(event.currentTarget);
    const input: components['schemas']['InstallationSetup'] = {
      setup_code: String(fields.get('setup_code') ?? '').trim(),
      company: String(fields.get('company') ?? ''),
      branch: String(fields.get('branch') ?? ''),
      name: String(fields.get('name') ?? ''),
      email: String(fields.get('email') ?? ''),
      password: String(fields.get('password') ?? ''),
    };
    try {
      const response = await fetch('/api/setup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(input),
      });
      if (response.status === 201) setState('created');
      else if (response.status === 409) setState('closed');
      else {
        const body = await response.json();
        setMessage(body.error?.message ?? 'Confira os dados e tente novamente.');
      }
    } catch {
      setMessage('Falha de conexão. Tente novamente.');
    } finally {
      setPending(false);
    }
  }

  return (
    <main className={styles.shell}>
      <section className={styles.card}>
        <Link href="/">← Voltar ao FrotaCerta</Link>
        <h1>Primeiro acesso</h1>
        {state === 'checking' && <p role="status">Verificando configuração…</p>}
        {state === 'unavailable' && <p role="alert">Não foi possível acessar a configuração. Recarregue a página.</p>}
        {state === 'closed' && <p role="status">O cadastro inicial está fechado.</p>}
        {state === 'created' && <p role="status">Administrador criado. O cadastro inicial foi encerrado.</p>}
        {state === 'open' && (
          <form className={styles.form} onSubmit={save}>
            <label>Código de instalação<input name="setup_code" type="password" autoComplete="off" minLength={32} maxLength={128} required /></label>
            <label>Empresa<input name="company" autoComplete="organization" minLength={2} maxLength={120} required /></label>
            <label>Filial inicial<input name="branch" defaultValue="Matriz" minLength={2} maxLength={120} required /></label>
            <label>Nome do administrador<input name="name" autoComplete="name" minLength={2} maxLength={120} required /></label>
            <label>E-mail<input name="email" type="email" autoComplete="email" maxLength={254} required /></label>
            <label>Senha<input name="password" type="password" autoComplete="new-password" minLength={12} maxLength={72} required /></label>
            {message && <p role="alert">{message}</p>}
            <button disabled={pending}>{pending ? 'Criando administrador…' : 'Criar administrador'}</button>
          </form>
        )}
      </section>
    </main>
  );
}
