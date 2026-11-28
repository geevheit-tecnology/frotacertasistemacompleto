#!/usr/bin/env python3
"""Prepara apenas o ambiente local da API Go, sem acessar o banco ou serviços."""
from pathlib import Path
import secrets

root = Path(__file__).resolve().parents[1]
target = root / 'backend' / '.env'
text = target.read_text() if target.exists() else (root / 'backend' / '.env.example').read_text()
lines = text.splitlines()
found = False
for i, line in enumerate(lines):
    if line.startswith('JWT_SECRET='):
        found = True
        if not line.removeprefix('JWT_SECRET=').strip():
            lines[i] = 'JWT_SECRET=' + secrets.token_hex(32)
if not found:
    lines.append('JWT_SECRET=' + secrets.token_hex(32))
target.touch(mode=0o600, exist_ok=True)
target.chmod(0o600)
target.write_text('\n'.join(lines) + '\n')
print('backend/.env preparado; valores existentes preservados e segredo não exibido.')
