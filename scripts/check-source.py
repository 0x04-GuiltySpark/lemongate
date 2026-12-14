#!/usr/bin/env python3
"""Dependency-free source hygiene and syntax checks; no generated/vendor files."""
import ast
import json
from pathlib import Path
import subprocess
import sys

root = Path(__file__).resolve().parent.parent
paths = subprocess.check_output(
    ['git', 'ls-files', '--cached', '--others', '--exclude-standard', '-z'], cwd=root
).decode().split('\0')
failed = False
for name in sorted(set(paths)):
    path = root / name
    if not name or not path.is_file() or path.is_symlink():
        continue
    if name.startswith(('third_party/', 'website/build/', 'website/node_modules/', 'website/.docusaurus/')):
        continue
    suffix = path.suffix
    if suffix not in {'.go', '.py', '.sh', '.js', '.mjs', '.json', '.md', '.yml', '.yaml', '.css'} and name not in {'Makefile', 'VERSION'}:
        continue
    try:
        data = path.read_bytes()
        text = data.decode('utf-8')
        if b'\r' in data or (data and not data.endswith(b'\n')):
            raise ValueError('use LF with a final newline')
        if any(line.rstrip(' \t') != line for line in text.splitlines()):
            raise ValueError('trailing whitespace')
        if suffix == '.json':
            json.loads(text)
        elif suffix == '.py':
            ast.parse(text, filename=name)
        command = None
        if suffix == '.sh':
            command = ['bash', '-n', name]
        elif suffix in {'.js', '.mjs'} and not name.startswith('website/src/'):
            command = ['node', '--check', name]
        elif suffix == '.go':
            result = subprocess.check_output(['gofmt', '-l', name], cwd=root)
            if result.strip():
                raise ValueError('run make fmt')
        if command:
            subprocess.run(command, cwd=root, check=True)
    except (ValueError, SyntaxError, subprocess.CalledProcessError) as error:
        print(f'{name}: {error}', file=sys.stderr)
        failed = True
sys.exit(1 if failed else 0)
