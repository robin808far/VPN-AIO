"""Reproduce individual historical digest dispositions from the byte backup.

This never reads credentials from a running service. A hexadecimal value alone
is insufficient: each match must be a JSON string value for a source filename
inside a named SHA256 record, or a digest member of an identified evidence file.
The retained review-material text contains copies of those same JSON maps.
"""
import hashlib
import json
from pathlib import Path
import re
import sys


def pointers(value, digest, prefix=()):
    if isinstance(value, dict):
        for key, child in value.items():
            yield from pointers(child, digest, (*prefix, str(key)))
    elif isinstance(value, list):
        for index, child in enumerate(value):
            yield from pointers(child, digest, (*prefix, str(index)))
    elif value == digest:
        yield prefix


def review(root, original):
    records = []
    for item in original['gitleaks']:
        path = root / item['path']
        data = path.read_bytes()
        if hashlib.sha256(data).hexdigest() != item['fileSHA256']:
            raise ValueError('historical input changed: ' + item['path'])
        line = data.decode().splitlines()[item['line'] - 1]
        member = re.fullmatch(r'\s*"([^"\n]+)":\s*"([a-fA-F0-9]{64})",?\s*', line)
        if not member:
            raise ValueError('not an individually reviewable digest member')
        subject, digest = member.groups()
        if not (subject.endswith(('.go', '.yaml', '.py', '.h', '.md', '.html', '.css', '.js', '.map', '.json'))
                and '/' in subject):
            raise ValueError('digest member does not identify a source/evidence file')
        if path.suffix == '.json':
            locations = list(pointers(json.loads(data), digest))
            if not locations or not all(location[-1] == subject and any(
                    'sha256' in part.lower() or part in {'unchangedFoundationInputs',
                    'newDeltaHashesExcludingScopeAndManifest'} for part in location[:-1]) for location in locations):
                raise ValueError('digest is outside a named SHA256 record')
            field = ' | '.join('/'.join(location) for location in locations)
        elif item['path'] == 'smartdns/tests/evidence/p0a-portability-20261213/review-material.txt':
            # The supplied source package embeds four sourceSHA256 JSON maps.
            lines = data.decode().splitlines()
            before = '\n'.join(lines[:item['line'] - 1])
            if before.rfind('"sourceSHA256": {') < before.rfind('\n}'):
                raise ValueError('text digest is outside embedded sourceSHA256 map')
            field = 'embedded sourceSHA256/' + subject
        else:
            raise ValueError('unreviewed text evidence')
        # Generic keys match the full digest; JFrog matches a 64-char digest's
        # 64/long substring. Verify the exact previously captured value hash.
        candidates = [digest[start:end] for start in range(65) for end in range(start + 16, 65)]
        if not any(hashlib.sha256(value.encode()).hexdigest() == item['valueSHA256'] for value in candidates):
            raise ValueError('matched bytes are not the identified file digest')
        records.append({**item, 'valueType': 'source_file_sha256' if not subject.startswith(
            'smartdns/tests/evidence/') else 'evidence_file_sha256', 'field': field, 'subject': subject,
            'reason': 'Exact digest string for ' + subject + ' in ' + field +
                      '; file identity, JSON context, match bytes and full evidence SHA256 checked. '
                      'Filename contains scanner keywords; value is a public integrity digest, not authentication material.'})
    return {'policy': 'No scanner exclusion or general hexadecimal allowlist. Match exact rule, path, line, endLine, whole-file SHA256 and matched-value SHA256. Every unlisted or changed finding blocks.',
            'historicalFindings': len(records), 'gitleaks': records}


if __name__ == '__main__':
    root, original = Path(sys.argv[1]), Path(sys.argv[2])
    result = review(root, json.loads(original.read_text()))
    print(json.dumps(result, indent=2))
