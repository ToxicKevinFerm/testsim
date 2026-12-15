"""Reads every raid encounter's kills on Warcraft Logs (forever) into raid_bosses.json; build.py turns that into
internal/sims/raids.json.

With WCL_CLIENT_ID and WCL_CLIENT_SECRET set (a client made at forever.warcraftlogs.com/api/clients, as CI has them) it
asks the API itself; otherwise it goes through the wclf command line wrapper and its stored login.
"""
import base64, json, os, statistics, subprocess, sys, urllib.request

R = os.path.dirname(os.path.abspath(__file__))  # raid_bosses.json goes next to this script
WCLF = os.environ.get('WCLF', os.path.expanduser('~/hunter-logs/bin/wclf'))
# Forever's own site issues the token; its API docs name the classic site's GraphQL endpoint.
TOKEN_URL = 'https://forever.warcraftlogs.com/oauth/token'
API_URL = 'https://classic.warcraftlogs.com/api/v2/client'
_token = None


def token():
    global _token
    if _token is None:
        auth = base64.b64encode(f"{os.environ['WCL_CLIENT_ID']}:{os.environ['WCL_CLIENT_SECRET']}".encode()).decode()
        req = urllib.request.Request(TOKEN_URL, data=b'grant_type=client_credentials', headers={'Authorization': 'Basic ' + auth})
        _token = json.load(urllib.request.urlopen(req, timeout=30))['access_token']
    return _token


def q(text):
    if os.environ.get('WCL_CLIENT_ID'):
        req = urllib.request.Request(API_URL, data=json.dumps({'query': text}).encode(),
                                     headers={'Authorization': 'Bearer ' + token(), 'Content-Type': 'application/json'})
        try:
            d = json.load(urllib.request.urlopen(req, timeout=60))
        except Exception as e:
            print('ERR', e, file=sys.stderr)
            return None
    else:
        p = subprocess.run([WCLF, 'query', '--stdin'], input=text, capture_output=True, text=True)
        try:
            d = json.loads(p.stdout)
        except Exception:
            print('ERR', p.stdout[:300], p.stderr[:300], file=sys.stderr)
            return None
    if 'errors' in d and not d.get('data'):
        print('ERR', json.dumps(d['errors'])[:300], file=sys.stderr)
        return None
    return d.get('data', d)


ENC = {'Hyjal Summit': list(range(3337, 3350)), 'Barrow Deeps': [3491, 3486, 3489, 3483, 3484, 3487, 3485, 3490], 'Onyxia': [251084]}
out = {}
for raid, ids in ENC.items():
    for eid in ids:
        d = q('{ worldData { encounter(id: %d) { name characterRankings(metric: dps, page: 1) } } }' % eid)
        if not d: continue
        enc = d['worldData']['encounter']; rows = (enc['characterRankings'] or {}).get('rankings', [])
        fights = {}
        for r in rows:
            fights.setdefault((r['report']['code'], r['report']['fightID']), r['duration'])
        durs = sorted(fights.values())
        rec = {'raid': raid, 'encounter': eid, 'name': enc['name'], 'kills_seen': len(durs),
               'duration_median_s': round(statistics.median(durs) / 1000, 1) if durs else None,
               'duration_p25_s': round(durs[len(durs)//4] / 1000, 1) if durs else None,
               'duration_p75_s': round(durs[3*len(durs)//4] / 1000, 1) if durs else None,
               'reports': []}
        for (code, fid) in list(fights)[:2]:
            d = q('''{ reportData { report(code: "%s") {
              fights(fightIDs: [%d]) { id name kill startTime endTime size enemyNPCs { gameID id instanceCount } }
              masterData { actors(type: "NPC") { id gameID name subType } }
              events(fightIDs: [%d], dataType: DamageDone, includeResources: true, limit: 4000) { data }
              casts: events(fightIDs: [%d], dataType: Casts, limit: 4000) { data }
            } } }''' % (code, fid, fid, fid))
            if not d: continue
            rep = d['reportData']['report']; f = rep['fights'][0]
            actors = {a['id']: a for a in rep['masterData']['actors']}
            targets = {}
            for e in rep['events']['data']:
                if e.get('resourceActor') != 2 or e.get('targetID') not in actors: continue
                t = targets.setdefault(e['targetID'], {'levels': {}, 'maxHP': 0, 'armor': {}, 'hits': 0, 'abilities': {}})
                t['hits'] += 1
                lv = e.get('itemLevel'); t['levels'][lv] = t['levels'].get(lv, 0) + 1
                t['maxHP'] = max(t['maxHP'], e.get('maxHitPoints', 0))
                ar = e.get('armor'); t['armor'][ar] = t['armor'].get(ar, 0) + 1
            casts = {}
            for e in rep['casts']['data']:
                if e.get('targetID') in actors:
                    k = (e['targetID'], e.get('abilityGameID'))
                    casts[k] = casts.get(k, 0) + 1
            npcs = []
            for n in f['enemyNPCs']:
                a = actors.get(n['id'], {}); t = targets.get(n['id'], {})
                npcs.append({'gameID': n['gameID'], 'name': a.get('name'), 'subType': a.get('subType'), 'count': n['instanceCount'],
                             'level': max(t.get('levels', {}).items(), key=lambda kv: kv[1])[0] if t.get('levels') else None,
                             'maxHP': t.get('maxHP'), 'armor': max(t.get('armor', {}).items(), key=lambda kv: kv[1])[0] if t.get('armor') else None,
                             'hits': t.get('hits', 0),
                             'castsOn': sorted([[ab, c] for (tid, ab), c in casts.items() if tid == n['id']], key=lambda x: -x[1])[:40]})
            rec['reports'].append({'code': code, 'fight': fid, 'kill': f['kill'], 'seconds': round((f['endTime'] - f['startTime']) / 1000, 1), 'size': f['size'], 'npcs': npcs})
        out[eid] = rec
        print(raid, enc['name'], rec['duration_median_s'], len(rec['reports']), file=sys.stderr)
        json.dump(out, open(os.path.join(R, 'raid_bosses.json'), 'w'), indent=1)
