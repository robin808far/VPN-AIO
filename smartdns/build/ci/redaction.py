"""Retain structural test events or output hashes; never arbitrary text."""
import hashlib
import json


def retain_output(path, body, kind='metadata'):
    metadata = {'bytes': len(body), 'sha256': hashlib.sha256(body).hexdigest()}
    if kind == 'go-test':
        lines = []
        for line in body.decode(errors='replace').splitlines():
            try:
                value = json.loads(line)
            except ValueError:
                continue
            if isinstance(value, dict) and value.get('Action') != 'output':
                lines.append(json.dumps({key: value[key] for key in
                    ['Time', 'Action', 'Package', 'Test', 'Elapsed', 'FailedBuild'] if key in value}))
        path.write_text('\n'.join(lines) + '\n')
        path.with_name(path.name + '.metadata.json').write_text(json.dumps(metadata) + '\n')
    else:
        path.write_text(json.dumps(metadata) + '\n')
