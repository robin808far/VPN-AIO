"""Snapshot the official Go advisory index and every entry for this module graph."""
import concurrent.futures
import gzip
import hashlib
import json
from pathlib import Path
import sys
import re
import urllib.request


def main():
    output, report = Path(sys.argv[1]), Path(sys.argv[2])
    modules = {'stdlib', 'toolchain', *sys.argv[3:]}
    output.mkdir(parents=True, exist_ok=True)
    report.mkdir(parents=True, exist_ok=True)
    files = {}

    def get(endpoint):
        if not re.fullmatch(r'(?:index/(?:db|modules)|ID/GO-[0-9]{4}-[0-9]+)', endpoint):
            raise ValueError('invalid advisory endpoint')
        url = 'https://vuln.go.dev/' + endpoint + '.json.gz'
        with urllib.request.urlopen(url, timeout=60) as response:
            compressed = response.read()
        data = gzip.decompress(compressed)
        json.loads(data)
        path = output / (endpoint + '.json')
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        return endpoint, {'url': url, 'compressedSHA256': hashlib.sha256(compressed).hexdigest(),
                          'sha256': hashlib.sha256(data).hexdigest()}

    for endpoint in ['index/db', 'index/modules']:
        name, record = get(endpoint)
        files[name] = record
    index = json.loads((output / 'index/modules.json').read_text())
    entries = {v['id'] for module in index if module['path'] in modules for v in module['vulns']}
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as executor:
        for name, record in executor.map(get, ['ID/' + entry for entry in sorted(entries)]):
            files[name] = record
    result = {'origin': 'https://vuln.go.dev', 'modules': sorted(modules),
              'database': json.loads((output / 'index/db.json').read_text()),
              'requiredEntries': len(entries), 'downloadedEntries': len(files) - 2, 'files': files}
    (report / 'vulndb-provenance.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps({'advisorySnapshot': result['database'], 'entries': len(entries)}))


if __name__ == '__main__':
    main()
