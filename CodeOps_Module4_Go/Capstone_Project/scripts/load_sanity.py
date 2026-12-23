#!/usr/bin/env python3
"""Small smoke load: 200 requests with 20 workers; 429 is allowed, 500 is not."""
import concurrent.futures, json, os, time, urllib.error, urllib.request
base=os.getenv('BASE_URL','http://127.0.0.1:8080')
def call(_):
    req=urllib.request.Request(base+'/v1/healthcheck')
    try:
        with urllib.request.urlopen(req,timeout=5) as r: return r.status
    except urllib.error.HTTPError as e: return e.code
start=time.time()
with concurrent.futures.ThreadPoolExecutor(max_workers=20) as pool:
    statuses=list(pool.map(call,range(200)))
elapsed=time.time()-start
bad=[s for s in statuses if s>=500]
print(json.dumps({'requests':len(statuses),'concurrency':20,'elapsed_seconds':round(elapsed,3),'status_counts':{str(s):statuses.count(s) for s in sorted(set(statuses))}},indent=2))
if bad: raise SystemExit(f'{len(bad)} server errors')
print('Load sanity check passed (429 responses are expected if the limiter is reached).')
