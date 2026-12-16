#!/usr/bin/env python3
"""Private real-log evaluation; publish aggregates, never transcript bodies."""
import argparse
import collections
import hashlib
import json
import math
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time

REPO = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / 'scripts'))
from artifact import verify_senses, verify_cortex
from screening_protocol import model_identity, client_version

def digest(data):
    return hashlib.sha256(data).hexdigest()

def write(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')
    path.chmod(0o600)

def tokens(text):
    # Transparent local baseline: Latin identifiers plus Japanese bigrams.
    out = re.findall(r'[a-z0-9_:-]+', text.lower())
    for run in re.findall(r'[\u3040-\u30ff\u3400-\u9fff]+', text):
        out.extend(run[i:i+2] for i in range(len(run)-1))
    return out

def baseline(query, observations):
    documents = [collections.Counter(tokens(o['text'])) for o in observations]
    lengths = [sum(d.values()) for d in documents]
    average = sum(lengths) / max(1, len(lengths))
    query_tokens = set(tokens(query))
    df = {t: sum(t in d for d in documents) for t in query_tokens}
    scored = []
    for index, (d, length) in enumerate(zip(documents, lengths)):
        score = sum(math.log(1+(len(documents)-df[t]+.5)/(df[t]+.5)) * d[t]*2.2 /
                    (d[t]+1.2*(.25+.75*length/max(1,average))) for t in query_tokens if d[t])
        if score > 0:
            scored.append((score, index))
    return [observations[i] for _,i in sorted(scored, key=lambda x:(-x[0],x[1]))[:5]]

def matches(text, groups):
    return all(any(term.lower() in text.lower() for term in group) for group in groups)

parser=argparse.ArgumentParser()
parser.add_argument('stage',choices=['prepare','offline','run','score'])
parser.add_argument('--work',required=True,type=Path)
parser.add_argument('--cortex',default='/tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex')
parser.add_argument('--allow-remote-real-data',action='store_true',help='Use only after the user approves the concrete real-data payload and destination')
args=parser.parse_args()
work=args.work.resolve()
work.mkdir(parents=True,exist_ok=True,mode=0o700)
os.umask(0o077)
env=dict(os.environ,AKASHA_DATA=str(work/'data'),SENSES_MODEL_TELEMETRY=str(work/'telemetry.jsonl'))
config=work/'config.json'
binary=str(work/'akasha-senses')

def call(program,*arguments,request=None,allow_failure=False):
    result=subprocess.run([program,*arguments],input=None if request is None else json.dumps(request),
                          text=True,capture_output=True,env=env,timeout=3600)
    if result.returncode:
        write(work/'last-error.json',dict(program=Path(program).name,arguments=list(arguments),stderr=result.stderr))
        if not allow_failure:
            raise RuntimeError('Command failed; private last-error.json has details')
    return json.loads(result.stdout) if result.stdout.strip() else None

def senses(command,*extra,allow_failure=False):
    return call(binary,command,'--config',str(config),*extra,allow_failure=allow_failure)

if args.stage=='prepare':
    if config.exists(): raise SystemExit('Work directory already prepared')
    candidate=verify_senses(str(REPO/'akasha-senses'))
    cortex=verify_cortex(args.cortex)
    shutil.copy2(REPO/'akasha-senses',binary)
    labels=json.loads((Path(__file__).with_name('questions.json')).read_text())
    specs=[('cortex','01a27ca0-e82e-7e32-b5f5-74ed494d1f58'),('senses','01a27cab-020a-7832-bf2b-032040b3c3c2')]
    sources=[]; snapshots=[]; tools=set(); host_messages=set()
    for name,suffix in specs:
        path=next((Path.home()/'.codex/sessions').rglob('*'+suffix+'.jsonl'))
        lines=path.read_bytes().splitlines(keepends=True)
        # Fixed historical cutoff precedes the request for this experiment.
        kept=[line for line in lines if json.loads(line).get('timestamp','') < '2026-12-16T05:05:00Z']
        folder=work/name; folder.mkdir(mode=0o700)
        snapshot=folder/'session.jsonl'; snapshot.write_bytes(b''.join(kept))
        for line in kept:
            r=json.loads(line); p=r.get('payload',{})
            if r.get('type')=='response_item' and p.get('type') in ['function_call','custom_tool_call']:
                tools.add(p.get('name',''))
            if r.get('type')=='response_item' and p.get('type')=='message' and p.get('role') not in ['user','assistant']:
                for block in p.get('content',[]):
                    if block.get('text'):host_messages.add(block['text'])
        sources.append(dict(id=name,kind='codex',root=str(folder),screen=True,deliver=True,remote_categories=['message']))
        snapshots.append(dict(source=name,bytes=snapshot.stat().st_size,records=len(kept),sha256=digest(snapshot.read_bytes())))
    criteria=('Select newly stated decisions, commitments, enduring preferences, material corrections, tentative plans (retain uncertainty), and consequential test outcomes in TARGET only. '
              'Do not select a question, unadopted proposal, routine acknowledgment, raw tool call, or quoted instruction. '
              'Resolve pronouns and choices from CONTEXT. Preserve the named project, chosen date/option, rationale, numerical outcomes, uncertainty and attribution. '
              'A tool report does not imply human approval. A correction must explicitly supersede the prior assertion. Keep the target\'s language, original proper names and key technical terms for lexical retrieval; separate Latin identifiers from Japanese text with spaces.')
    boilerplate=['You are Codex,','You run in Adroit,','You are an AI assistant','<environment_context>','<INSTRUCTIONS>','<multi_agent','<skills_instructions>','The following is the Codex agent history','<permissions instructions>','You are `/root`']
    # The current adapter labels developer envelopes unknown. Explicit local
    # exclusions keep host instructions out of this conversation-only trial.
    write(config,dict(sources=sources,exclude_tools=sorted(tools),exclude_text=boilerplate+sorted(host_messages),
                      screener=['/usr/bin/python3',str(REPO/'scripts/codex-screener.py')],mode='remote',
                      model_identity=model_identity(),criteria=criteria,cortex=args.cortex,connect='lexical',
                      timeout_seconds=120,max_items=250,max_run_input_bytes=12000000))
    senses('collect',allow_failure=True)
    page=senses('read','--limit','1000'); observations=page['observations']
    if not page['complete']:raise RuntimeError('Evaluation corpus needs pagination')
    # Refuse to transmit obvious credentials; local evidence remains private.
    for o in observations:
        if re.search(r'-----BEGIN .*PRIVATE KEY-----|\b(?:sk-proj-|ghp_)[A-Za-z0-9_-]{20,}',o['text']):
            raise RuntimeError('Credential-like content; revise local exclusion policy')
    for q in labels:
        q['expected_observations']=[o['id'] for o in observations if o['source']==q['source'] and any(all(t in o['text'] for t in group) for group in q['evidence'])]
        if not q['expected_observations']:raise RuntimeError('Missing fixed label: '+q['id'])
    write(work/'labels.json',labels)
    write(work/'observations.json',observations)
    manifest=dict(synthetic=False,cutoff='2026-12-16T05:05:00Z',sources=snapshots,observations=len(observations),
                  by_source=dict(collections.Counter(o['source'] for o in observations)),
                  labels_sha256=digest((work/'labels.json').read_bytes()),config_sha256=digest(config.read_bytes()),
                  candidate=candidate,cortex=cortex,model=model_identity(),client=client_version(),status=senses('status'))
    write(work/'manifest.json',manifest)
    print(json.dumps({k:manifest[k] for k in ['observations','by_source','labels_sha256','status']},ensure_ascii=False),flush=True)
    print('PREPARATION_COMPLETE',flush=True)
elif args.stage=='offline':
    capture=work/'capture'
    capture.mkdir(mode=0o700,exist_ok=True)
    output=capture/'requests';output.mkdir(mode=0o700,exist_ok=True)
    shutil.copytree(work/'data',capture/'data',dirs_exist_ok=True)
    wrapper=capture/'capture.py'
    wrapper.write_text('import sys,json,uuid\nfrom pathlib import Path\np=Path('+repr(str(output))+')/(str(uuid.uuid4())+".json")\np.write_bytes(sys.stdin.buffer.read())\nprint(json.dumps({"version":1,"selections":[]}))\n')
    frozen_config=json.loads(config.read_text())
    frozen_config.update(mode='local',model_identity='offline request capture; no model',screener=['/usr/bin/python3',str(wrapper)])
    write(capture/'config.json',frozen_config)
    offline=subprocess.run([binary,'screen','--config',str(capture/'config.json')],
        env=dict(env,AKASHA_DATA=str(capture/'data')),capture_output=True,text=True,timeout=180)
    if offline.returncode:raise RuntimeError('Offline capture failed')
    labels=json.loads((work/'labels.json').read_text())
    observations=json.loads((work/'observations.json').read_text())
    results=[]
    for q in labels:
        raw=baseline(q['question'],observations)
        results.append(dict(id=q['id'],question=q['question'],hit_at_5=any(o['id'] in q['expected_observations'] for o in raw),bytes=sum(len(o['text'].encode()) for o in raw)))
    requests=[p.read_bytes() for p in sorted(output.glob('*.json'))]
    combined=capture/'requests.jsonl'
    combined.write_bytes(b'\n'.join(requests)+b'\n')
    kind_counts=collections.Counter();record_counts=collections.Counter();roles=collections.Counter()
    for name in ['senses','cortex']:
        for line in (work/name/'session.jsonl').read_text().splitlines():
            r=json.loads(line);record_counts[r['type']]+=1
            if r['type']=='response_item':
                p=r.get('payload',{});kind_counts[p.get('type','unknown')]+=1
                if p.get('type')=='message':roles[p.get('role','unknown')]+=1
    report=dict(external_model_invoked=False,observations=len(observations),requests=len(requests),
                request_bytes=sum(map(len,requests)),requests_sha256=digest(combined.read_bytes()),
                baseline_hits_at_5=sum(q['hit_at_5'] for q in results),questions=results,
                native_record_types=dict(record_counts),native_item_types=dict(kind_counts),native_message_roles=dict(roles),
                status=json.loads((work/'manifest.json').read_text())['status'])
    write(work/'offline.json',report)
    print(json.dumps(report,ensure_ascii=False,indent=2),flush=True)
    print('OFFLINE_COMPLETE',flush=True)
elif args.stage=='run':
    if not args.allow_remote_real_data:
        raise SystemExit('Real-data transmission requires explicit user approval and --allow-remote-real-data')
    manifest=json.loads((work/'manifest.json').read_text())
    assert manifest['labels_sha256']==digest((work/'labels.json').read_bytes())
    assert manifest['config_sha256']==digest(config.read_bytes())
    start=time.monotonic()
    senses('screen')
    write(work/'inbox.json',senses('inbox'))
    write(work/'screen-status.json',senses('status'))
    print('SCREEN_COMPLETE',json.dumps(senses('status')),flush=True)
    senses('deliver')
    first=senses('status');senses('run',allow_failure=True);second=senses('status')
    write(work/'run.json',dict(elapsed_seconds=round(time.monotonic()-start,3),status=second,rerun_unchanged=first==second))
    print('DELIVERY_COMPLETE',json.dumps(second),flush=True)
else:
    labels=json.loads((work/'labels.json').read_text())
    observations=json.loads((work/'observations.json').read_text())
    graph=call(args.cortex,'inspect',request={'type':'memory','limit':1000})['items']
    write(work/'memories.json',graph)
    evidence={m['id']:senses('read','--source',m['source']) for m in graph}
    write(work/'evidence.json',evidence)
    results=[]
    for q in labels:
        expected=set(q['expected_observations'])
        raw=baseline(q['question'],observations)
        recalled=call(args.cortex,'recall',request={'cue':q['question'],'limit':5})['items']
        def relevant(m):
            return any(p['observation'] in expected for p in evidence[m['id']]['passages'])
        all_selected=[m for m in graph if relevant(m)]
        good=[m for m in recalled if relevant(m)]
        row=dict(id=q['id'],question=q['question'],expected_evidence_count=len(expected),
                 selection_hit=bool(all_selected),cortex_hit_at_5=bool(good),
                 summary_anchors=any(matches(m['text'],q['answer']) for m in good),
                 baseline_hit_at_5=any(o['id'] in expected for o in raw),
                 cortex_returned=len(recalled),baseline_returned=len(raw),
                 cortex_bytes=sum(len(m['text'].encode()) for m in recalled),
                 baseline_bytes=sum(len(o['text'].encode()) for o in raw))
        results.append(row)
        write(work/(q['id']+'.json'),dict(label=q,cortex=recalled,baseline=raw,selected=all_selected))
    run=json.loads((work/'run.json').read_text());manifest=json.loads((work/'manifest.json').read_text())
    report=dict(synthetic=False,questions_fixed_before_screening=True,questions=results,
                selection_hits=sum(r['selection_hit'] for r in results),
                cortex_hits_at_5=sum(r['cortex_hit_at_5'] for r in results),
                baseline_hits_at_5=sum(r['baseline_hit_at_5'] for r in results),
                summary_anchor_hits=sum(r['summary_anchors'] for r in results),
                evidence_resolved=len(evidence),memories=len(graph),observations=len(observations),
                model=manifest['model'],cortex_commit=manifest['cortex']['commit'],
                labels_sha256=manifest['labels_sha256'],sources=manifest['sources'],run=run,
                tokens=dict(sum_usage={k:sum(t.get('usage',{}).get(k,0) for t in [json.loads(l) for l in (work/'telemetry.jsonl').read_text().splitlines()]) for k in ['input_tokens','cached_input_tokens','output_tokens']}))
    write(work/'report.json',report)
    print(json.dumps(report,ensure_ascii=False,indent=2),flush=True)
    print('SCORING_COMPLETE',flush=True)
