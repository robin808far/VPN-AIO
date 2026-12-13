"""Byte manifest for the complete independent SmartDNS source boundary."""
import hashlib
import json
from pathlib import Path
import sys


def snapshot(root):
    paths = [p for directory in ('smartdns', 'docs/smartdns')
             for p in (root / directory).rglob('*') if p.is_file()]
    workflow = root / '.github/workflows/smartdns-ci.yml'
    if workflow.is_file():
        paths.append(workflow)
    # Output, caches and scanner installs must live outside these directories.
    for path in paths:
        if path.is_symlink():
            raise ValueError('source symlink is not permitted: ' + str(path))
    return {p.relative_to(root).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(paths)}


def manifest(files):
    return ''.join(f'{digest}  {name}\n' for name, digest in sorted(files.items()))


def main():
    mode, root, output = sys.argv[1:]
    root, output = Path(root).resolve(), Path(output).resolve()
    current = snapshot(root)
    text = manifest(current)
    repository_manifest = 'smartdns/SHA256SUMS.p0a-final-20261213'
    if repository_manifest not in current:
        raise ValueError('repository final source manifest missing')
    expected = manifest({p: digest for p, digest in current.items() if p != repository_manifest})
    if (root / repository_manifest).read_text() != expected:
        raise ValueError('repository final source manifest mismatch')
    if mode == 'write':
        output.mkdir(parents=True, exist_ok=True)
        (output / 'source.sha256').write_text(text)
        (output / 'source.json').write_text(json.dumps({
            'files': current,
            'manifestSHA256': hashlib.sha256(text.encode()).hexdigest(),
        }, indent=2) + '\n')
    elif mode == 'verify':
        if text != (output / 'source.sha256').read_text():
            raise ValueError('source changed during verification')
    else:
        raise ValueError('unsupported manifest mode')


if __name__ == '__main__':
    main()
