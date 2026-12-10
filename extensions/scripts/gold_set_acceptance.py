"""Offline evidence check for two isolated E-01 Gold Set runs."""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from urllib.parse import urlsplit

if __package__:
    from . import gold_set_eval as base
else:
    import gold_set_eval as base


def _loopback(value):
    if not isinstance(value, str):
        return False
    try:
        url = urlsplit(value)
        return (url.scheme in {'http', 'https'} and url.hostname in {'127.0.0.1', '::1', 'localhost'}
                and url.port is not None and not (url.username or url.password or url.query or url.fragment)
                and url.path in {'', '/'})
    except ValueError:
        return False


def _report_rows(report, cases, count_field, prefix, issues):
    rows = report.get('results')
    if not isinstance(rows, list) or not all(isinstance(row, dict) for row in rows):
        issues.append(f'{prefix}: invalid result rows')
        return {}
    ids = [row.get('id') for row in rows]
    if (not all(isinstance(identity, str) for identity in ids) or len(ids) != len(cases)
            or set(ids) != set(cases) or report.get(count_field) != len(cases)):
        issues.append(f'{prefix}: cases missing, unexpected or repeated')
        return {}
    if report.get('failed_count') != 0:
        issues.append(f'{prefix}: evaluator reported failures')
    return dict(zip(ids, rows))


def verify_pair(gold, mapping, rounds):
    """Read existing evaluator reports; does not start a service or certify answer truth."""
    invalid = base.validate_gold_set(gold) + base.validate_runtime_map(mapping, gold)
    if invalid:
        raise ValueError('invalid dataset or mapping')
    issues = []
    if len(rounds) != 2 or gold['run_policy'].get('repetitions') != 2:
        raise ValueError('exactly two configured rounds are required')
    model = mapping.get('model_id')
    if (mapping.get('corpus_mode') != 'database'
            or not model or model == 'model_goldset_demo' or mapping['agent_id'] == 'agent_goldset_demo'):
        issues.append('use a database mapping with actual isolated agent and model IDs')
    kb = mapping['knowledge_base_id']
    scopes = mapping.get('document_knowledge_bases', {})
    if not isinstance(scopes, dict) or any(not scopes.get(symbol) for symbol in mapping['documents']):
        issues.append('document knowledge-base identities are incomplete')
        scopes = {}
    cases = {case['id']: case for case in gold['cases']}
    for identity, case in cases.items():
        for turn in (case, *case.get('follow_ups', [])):
            if any(scopes.get(symbol) != kb for symbol in turn['expected_documents']):
                issues.append(f'{identity}: expected document is not mapped to the run knowledge base')
            if any(mapping.get('document_versions', {}).get(symbol) != version
                   for symbol, version in turn.get('expected_versions', {}).items()):
                issues.append(f'{identity}: expected version does not match the annotated mapping')
        if case['category'] == 'scope' and any(
            not scopes.get(symbol) or scopes[symbol] == kb for symbol in case['forbidden_documents']
        ):
            issues.append(f'{identity}: scope control is not in a separate knowledge base')

    summaries = []
    identity = None
    sessions = set()
    known_docs = set(mapping['documents'].values())
    for metadata, retrieval, agentic in rounds:
        findings = []
        checks = base._metadata_check(gold, mapping, metadata)
        if not checks['complete']:
            findings.append('run metadata incomplete or mismatched')
        parameters = metadata.get('index_parameters')
        if (metadata.get('environment') != 'isolated-core-host' or metadata.get('model_backend') != 'real'
                or metadata.get('model_id') != model or not isinstance(parameters, dict)
                or not {'embedding', 'rerank', 'top_k'} <= parameters.keys()
                or not re.fullmatch(r'[0-9a-f]{64}', str(metadata.get('corpus_fingerprint', '')))):
            findings.append('real model, environment, parameters or corpus fingerprint not attested')
        fingerprint = (metadata.get('source_commit'), metadata.get('corpus_fingerprint'), metadata.get('parser_version'),
                       metadata.get('model_id'), parameters, retrieval.get('core_url'))
        if identity is not None and fingerprint != identity:
            findings.append('configuration or corpus differs between rounds')
        identity = fingerprint
        if (not _loopback(retrieval.get('core_url')) or retrieval.get('core_url') != agentic.get('core_url')
                or retrieval.get('knowledge_base_id') != kb or agentic.get('knowledge_base_id') != kb
                or agentic.get('agent_id') != mapping['agent_id'] or agentic.get('model_id') != model):
            findings.append('Core endpoint or evaluator identity does not match the isolated mapping')
        rr = _report_rows(retrieval, cases, 'query_count', 'retrieval', findings)
        aa = _report_rows(agentic, cases, 'question_count', 'agentic', findings)

        for key, case in cases.items():
            row = rr.get(key)
            if row is not None:
                ranked = row.get('ranked_knowledge_ids')
                # Go emits null for an empty slice, but never omits the ranked field.
                if ranked is None and 'ranked_knowledge_ids' in row:
                    ranked = []
                if (row.get('question') != case['question'] or row.get('error')
                        or not isinstance(ranked, list) or not all(isinstance(doc, str) for doc in ranked)):
                    findings.append(f'{key}: invalid retrieval evidence')
                else:
                    if set(ranked) - known_docs:
                        findings.append(f'{key}: unknown retrieved document')
                    if base._score_retrieval_case(case, row, mapping)['forbidden_hit_count']:
                        findings.append(f'{key}: forbidden retrieval')

            row = aa.get(key)
            if row is None:
                continue
            session = row.get('session_id')
            if not isinstance(session, str) or not session.strip() or session in sessions:
                findings.append(f'{key}: missing or reused session')
            else:
                sessions.add(session)
            expected_turns = (case, *case.get('follow_ups', []))
            conversation = row.get('conversation')
            if (row.get('error') or row.get('question') != case['question']
                    or not isinstance(conversation, list) or len(conversation) != len(expected_turns)):
                findings.append(f'{key}: incomplete or invalid conversation')
                continue
            for index, (turn, expected) in enumerate(zip(conversation, expected_turns), 1):
                label = f'{key}/{index}'
                if (not isinstance(turn, dict) or turn.get('question') != expected['question']
                        or not isinstance(turn.get('answer'), str) or not turn['answer'].strip()
                        or not isinstance(turn.get('references', []), list)
                        or not all(isinstance(ref, dict) for ref in turn.get('references', []))):
                    findings.append(f'{label}: missing answer or invalid references')
                    continue
                score = base._score_agentic_case({**expected, 'id': key}, turn, mapping)
                if score['forbidden_citation_count']:
                    findings.append(f'{label}: forbidden citation')
                for ref in base._collect_references(turn):
                    doc = base._reference_doc(ref)
                    if doc not in known_docs or (expected.get('expect_abstention') and doc):
                        findings.append(f'{label}: unexpected citation')
                        break
                if not score['abstention_correct']:
                    findings.append(f'{label}: abstention')
                if not score['evidence_ok']:
                    findings.append(f'{label}: evidence')

        # Raw reports/answers/IDs remain local. The summary is deliberately reduced.
        summaries.append({
            'questions': len(cases),
            'retrieval_rows': len(rr),
            'agentic_rows': len(aa),
            'issues': sorted(set(findings)),
        })
    return {
        'schema_version': 'e1-paired-acceptance/v1',
        'status': 'blocked' if issues or any(row['issues'] for row in summaries) else 'ready_for_manual_review',
        'issues': sorted(set(issues)),
        'rounds': summaries,
        'answer_semantics_verified': False,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--gold-set', required=True)
    parser.add_argument('--mapping', required=True)
    parser.add_argument('--round-dir', action='append', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args(argv)
    if len(args.round_dir) != 2 or args.round_dir[0].resolve() == args.round_dir[1].resolve():
        parser.error('supply two distinct --round-dir directories')
    try:
        gold, mapping = (base._read_json(path) for path in (args.gold_set, args.mapping))
        rounds = [tuple(base._read_json(str(path / file)) for file in
                        ('run-metadata.json', 'retrieval-report.json', 'agentic-report.json'))
                  for path in args.round_dir]
        if any(not isinstance(document, dict) for round_ in rounds for document in round_):
            raise ValueError('invalid input shape')
        report = verify_pair(gold, mapping, rounds)
        # Never overwrite an evaluator artifact or a previous review.
        with args.output.open('x', encoding='utf-8') as out:
            json.dump(report, out, ensure_ascii=False, indent=2)
            out.write('\n')
    except (ValueError, OSError, TypeError, KeyError) as exc:
        print(f'Gold Set inputs could not be verified ({type(exc).__name__}).', file=sys.stderr)
        return 1
    print(report['status'])
    return int(report['status'] != 'ready_for_manual_review')


if __name__ == '__main__':
    raise SystemExit(main())
