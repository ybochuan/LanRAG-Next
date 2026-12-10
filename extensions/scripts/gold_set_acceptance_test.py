import copy
import json
import tempfile
import unittest
from pathlib import Path

if __package__:
    from . import gold_set_acceptance as live
    from . import gold_set_eval as base
else:
    import gold_set_acceptance as live
    import gold_set_eval as base

GOLD = base._read_json(str(Path(__file__).parents[1] / 'eval/goldset/v1/gold-set.json'))


def fixture():
    mapping = {
        'schema_version': base.MAP_SCHEMA, 'corpus_mode': 'database',
        'knowledge_base_id': 'kb-a', 'agent_id': 'agent-1', 'model_id': 'model-1',
        'documents': {}, 'chunks': {}, 'document_versions': {}, 'document_knowledge_bases': {},
    }
    for case in GOLD['cases']:
        for turn in [case, *case.get('follow_ups', [])]:
            for symbol in turn['expected_documents'] + turn['forbidden_documents']:
                mapping['documents'][symbol] = 'doc-id-' + symbol
                mapping['document_knowledge_bases'][symbol] = 'kb-b' if symbol == 'doc_budget_scope_b' else 'kb-a'
            for symbol in turn['expected_chunks']:
                mapping['chunks'][symbol] = 'chunk-id-' + symbol
            mapping['document_versions'].update(turn['expected_versions'])

    def make_round(number):
        metadata = base.build_manifests(GOLD, mapping)['run_metadata_template']
        metadata.update({
            'source_commit': 'a' * 40, 'parser_version': 'parser-1', 'environment': 'isolated-core-host',
            'index_parameters': {'embedding': 'local-embedding', 'rerank': 'local-rerank', 'top_k': 20},
            'model_backend': 'real', 'corpus_fingerprint': 'b' * 64,
        })
        common = {'knowledge_base_id': 'kb-a', 'core_url': 'http://127.0.0.1:18880', 'failed_count': 0}
        retrieval = {**common, 'query_count': 11, 'results': []}
        agentic = {**common, 'agent_id': 'agent-1', 'model_id': 'model-1', 'question_count': 11, 'results': []}
        for case in GOLD['cases']:
            retrieval['results'].append({
                'id': case['id'], 'question': case['question'],
                'ranked_knowledge_ids': [mapping['documents'][symbol] for symbol in case['expected_documents']],
            })
            conversation = []
            for turn in (case, *case.get('follow_ups', [])):
                refs = [{'knowledge_id': mapping['documents'][symbol]} for symbol in turn['expected_documents']]
                refs.extend({'id': mapping['chunks'][symbol], 'knowledge_id': mapping['documents'][turn['expected_documents'][0]]}
                            for symbol in turn['expected_chunks'])
                conversation.append({
                    'question': turn['question'], 'answer': '资料不足' if turn['expect_abstention'] else '根据现行制度。',
                    'references': refs,
                })
            agentic['results'].append({
                'id': case['id'], 'question': case['question'], 'session_id': f'{number}-{case["id"]}',
                'conversation': conversation, 'references': [r for turn in conversation for r in turn['references']],
                'answer': conversation[-1]['answer'],
            })
        return metadata, retrieval, agentic

    return mapping, [make_round(1), make_round(2)]


class GoldSetAcceptanceTest(unittest.TestCase):
    def test_sample_documents_cover_bindings_without_repeating_anchors(self):
        root = Path(__file__).parents[1] / 'eval/goldset/v1'
        binding = base._read_json(str(root / 'corpus-binding.json'))
        entries = base._read_json(str(root / 'sample-documents.json'))
        samples = {sample['symbol']: sample for sample in entries}
        self.assertEqual(len(samples), len(entries))
        self.assertEqual(set(samples), set(binding['documents']))
        self.assertEqual([key for key, item in samples.items() if item['library'] == 'B'], ['doc_budget_scope_b'])
        for key, sample in samples.items():
            self.assertEqual(sample['title'], binding['documents'][key]['title'])
            for item in binding['documents'][key].get('chunks', {}).values():
                self.assertEqual(sample['text'].count(item['contains']), 1, key)

    def test_cli_refuses_to_replace_an_existing_report(self):
        mapping, rounds = fixture()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for filename, data in [('gold.json', GOLD), ('map.json', mapping)]:
                (root / filename).write_text(json.dumps(data), encoding='utf-8')
            args = ['--gold-set', str(root / 'gold.json'), '--mapping', str(root / 'map.json')]
            for number, values in enumerate(rounds):
                folder = root / f'round-{number}'
                folder.mkdir()
                args += ['--round-dir', str(folder)]
                for name, value in zip(('run-metadata.json', 'retrieval-report.json', 'agentic-report.json'), values):
                    (folder / name).write_text(json.dumps(value), encoding='utf-8')
            report = root / 'paired.json'
            self.assertEqual(live.main(args + ['--output', str(report)]), 0)
            original = report.read_bytes()
            self.assertEqual(live.main(args + ['--output', str(report)]), 1)
            self.assertEqual(report.read_bytes(), original)

    def test_complete_independent_runs_are_ready_for_manual_review_not_release_pass(self):
        mapping, rounds = fixture()
        report = live.verify_pair(GOLD, mapping, rounds)
        self.assertEqual(report['status'], 'ready_for_manual_review')
        self.assertEqual([row['questions'] for row in report['rounds']], [11, 11])

    def test_missing_failed_and_duplicate_rows_never_make_a_green_safety_gate(self):
        for change in ('missing', 'error', 'duplicate'):
            with self.subTest(change=change):
                mapping, rounds = fixture()
                reports = rounds[0][1]['results']
                if change == 'missing':
                    reports.pop()
                elif change == 'error':
                    reports[-1]['error'] = 'private server error'
                else:
                    reports[-1] = copy.deepcopy(reports[0])
                report = live.verify_pair(GOLD, mapping, rounds)
                self.assertEqual(report['status'], 'blocked')
                self.assertNotIn('private server error', str(report))

    def test_first_turn_citation_does_not_make_up_for_missing_follow_up_citation(self):
        mapping, rounds = fixture()
        item = next(r for r in rounds[0][2]['results'] if r['id'] == 'multi-turn-old-citation')
        item['conversation'][1]['references'] = []
        report = live.verify_pair(GOLD, mapping, rounds)
        self.assertEqual(report['status'], 'blocked')
        self.assertIn('multi-turn-old-citation/2: evidence', report['rounds'][0]['issues'])

    def test_forbidden_or_unknown_hits_block_and_do_not_disclose_actual_ids(self):
        for expected in ('doc_budget_scope_b', None):
            mapping, rounds = fixture()
            item = next(r for r in rounds[0][1]['results'] if r['id'] == 'scope-budget-authority')
            value = mapping['documents'].get(expected, 'private-doc-id')
            item['ranked_knowledge_ids'].append(value)
            report = live.verify_pair(GOLD, mapping, rounds)
            self.assertEqual(report['status'], 'blocked')
            self.assertNotIn(value, str(report))

    def test_requires_two_new_sessions_same_configuration_and_non_demo_mapping(self):
        for scenario in ('duplicate_session', 'changed_index', 'changed_model', 'synthetic', 'same_scope'):
            with self.subTest(scenario=scenario):
                mapping, rounds = fixture()
                if scenario == 'duplicate_session':
                    rounds[1][2]['results'][0]['session_id'] = rounds[0][2]['results'][0]['session_id']
                if scenario == 'changed_index':
                    rounds[1][0]['index_parameters']['top_k'] = 5
                if scenario == 'changed_model':
                    rounds[0][2]['model_id'] = 'other'
                if scenario == 'synthetic':
                    mapping['corpus_mode'] = 'synthetic'
                if scenario == 'same_scope':
                    mapping['document_knowledge_bases']['doc_budget_scope_b'] = 'kb-a'
                self.assertEqual(live.verify_pair(GOLD, mapping, rounds)['status'], 'blocked')
