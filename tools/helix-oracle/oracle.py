"""Record what Helix does with a sequence of keys, as expected test results.

Usage: python3 -I tools/helix-oracle/oracle.py internal/editor/testdata/helix_cases.json \
           > internal/editor/testdata/helix_expected.json

Each case is {"name": ..., "text": ..., "keys": "w d"} with keys written as hang
writes them ("w", "alt+;", "esc", "space"). For every case Helix runs twice in a
pseudo-terminal, from the start of the file:

- "extents": the keys, then esc and `ms|`, which wraps every selection in "|".
- "cursors": the keys, then esc, `;` and `i^`, which marks every cursor with "^".

Texts must not contain "|" or "^". "autopairs": true runs a case with
Helix's auto-pairs on (the others turn them off). Needs `hx` on the PATH; tested with 25.07.1.
"""
import fcntl, json, os, pty, select, struct, subprocess, sys, tempfile, termios, time

CONFIG = ('[editor]\nauto-pairs = false\ninsert-final-newline = false\n'
          'auto-format = false\nauto-completion = false\n[editor.lsp]\nenable = false\n')
NAMED = {'esc': '\x1b', 'enter': '\r', 'backspace': '\x7f', 'tab': '\t', 'space': ' ',
         'left': '\x1b[D', 'right': '\x1b[C', 'up': '\x1b[A', 'down': '\x1b[B',
         'home': '\x1b[H', 'end': '\x1b[F', 'delete': '\x1b[3~', 'shift+tab': '\x1b[Z'}


def key_bytes(name):
    if name in NAMED:
        return NAMED[name]
    if name.startswith('alt+'):
        return '\x1b' + key_bytes(name[4:])
    if name.startswith('ctrl+') and len(name) == 6:
        return chr(ord(name[5]) & 0x1f)
    return name


def drain(fd, seconds):
    end = time.time() + seconds
    while time.time() < end:
        ready, _, _ = select.select([fd], [], [], 0.02)
        if ready:
            try:
                os.read(fd, 65536)
            except OSError:
                return


def run(text, keys, base=None, autopairs=False):
    d = tempfile.mkdtemp()
    cfg = os.path.join(d, 'config.toml')
    with open(cfg, 'w') as f:
        f.write(CONFIG.replace('auto-pairs = false', 'auto-pairs = true') if autopairs else CONFIG)
    path = os.path.join(d, 'case.txt')
    if base is not None:
        # Helix compares with git's HEAD: commit base, then change the file.
        repo = os.path.join(d, 'repo')
        os.mkdir(repo)
        path = os.path.join(repo, 'case.txt')
        with open(path, 'w', newline='') as f:
            f.write(base)
        git = ['git', '-C', repo, '-c', 'user.name=oracle', '-c', 'user.email=oracle@localhost']
        subprocess.run(git[:3] + ['init', '-q'], check=True)
        subprocess.run(git + ['add', 'case.txt'], check=True)
        subprocess.run(git + ['commit', '-q', '-m', 'base'], check=True)
    with open(path, 'w', newline='') as f:
        f.write(text)
    pid, fd = pty.fork()
    if pid == 0:
        os.environ['TERM'] = 'xterm-256color'
        os.execvp('hx', ['hx', '-c', cfg, path])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack('HHHH', 40, 120, 0, 0))
    drain(fd, 1.0)
    for k in keys:
        os.write(fd, key_bytes(k).encode())
        # A lone esc must not merge with the next key into an alt sequence.
        drain(fd, 0.15 if k == 'esc' else 0.06)
    for k in [':', 'w', 'enter']:
        os.write(fd, key_bytes(k).encode())
        drain(fd, 0.06)
    drain(fd, 0.4)
    try:
        os.kill(pid, 9)
    except ProcessLookupError:
        pass
    os.waitpid(pid, 0)
    with open(path, newline='') as f:
        return f.read()


def main():
    with open(sys.argv[1]) as f:
        cases = json.load(f)
    # The first Helix started after a while sometimes drops its keys, so
    # throw one run away.
    run('a', ['l'])
    out = []
    for c in cases:
        keys = c['keys'].split()
        base = c.get('base')
        ap = c.get('autopairs', False)
        extents = run(c['text'], keys + ['esc', 'm', 's', '|'], base, ap)
        cursors = run(c['text'], keys + ['esc', ';', 'i', '^', 'esc'], base, ap)
        out.append(dict(c, extents=extents, cursors=cursors))
        print(c['name'], file=sys.stderr)
    json.dump(out, sys.stdout, ensure_ascii=False, indent=1)
    print()


main()
