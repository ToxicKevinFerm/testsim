"""Builds internal/sims/raids.json from raid_bosses.json (sweep.py's Warcraft Logs readings).

For each encounter: the median kill time of the top-100 DPS rankings' kills, the bosses' level and health from the
target resources of damage events, how many enemies take a real share of the hits (the targets the sim fights at
once), and the adds. Creature types are not in combat logs: Onyxia is Dragonkin, and the bosses players cast
Exorcism on are undead or demon (which of the two is read from the name, so it is marked estimated).
"""
import json, os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, '..', '..', 'internal', 'sims', 'raids.json')
RAIDS = {'Hyjal Summit': (16597, 20), 'Barrow Deeps': (16871, 10), 'Onyxia': (2159, 40)}
RAID_NAMES = {'Hyjal Summit': 'Hyjal Summit', 'Barrow Deeps': 'The Barrow Deeps', 'Onyxia': "Onyxia's Lair"}
MOB_TYPES = {251084: ('Dragonkin', False), 3345: ('Demon', True), 3346: ('Undead', True), 3485: ('Undead', True)}

sweep = json.load(open(os.path.join(HERE, 'raid_bosses.json')))
out = []
for eid, r in sweep.items():
    eid = int(eid)
    npcs = {}
    for rep in r['reports']:
        for n in rep['npcs']:
            if not n['hits'] or n['level'] is None or n['level'] < 50:
                continue
            m = npcs.setdefault(n['gameID'], dict(n, hits=0, reports=0))
            m['hits'] += n['hits']
            m['reports'] += 1
            m['count'] = max(m['count'], n['count'])
            m['maxHP'] = max(m['maxHP'], n['maxHP'])
    if not npcs:
        continue
    top = max(m['hits'] for m in npcs.values())
    main = max((m for m in npcs.values() if m['subType'] == 'Boss') or npcs.values(), key=lambda m: m['hits'])
    fought = [m for m in npcs.values() if m['hits'] >= 0.25 * top and m['maxHP'] >= 100000]
    adds = sorted((m for m in npcs.values() if m not in fought and m['count'] >= 3), key=lambda m: -m['count'])
    bosses = [m for m in npcs.values() if m['subType'] == 'Boss' or m in fought]
    mob, estimated = MOB_TYPES.get(eid, ('Unknown', True))
    zone, size = RAIDS[r['raid']]
    out.append({
        'encounter': eid, 'name': r['name'], 'raid': RAID_NAMES[r['raid']], 'zoneId': zone, 'raidSize': size,
        'npcIds': sorted(m['gameID'] for m in bosses),
        'level': max(m['level'] for m in fought), 'mobType': mob, 'mobTypeEstimated': estimated,
        'targets': len(fought), 'health': main['maxHP'],
        'adds': ', '.join(f"{m['count']} {m['name']}" for m in adds[:3]),
        'duration': r['duration_median_s'], 'kills': r['kills_seen'],
    })
out.sort(key=lambda x: (x['raid'], x['duration'] or 0))
json.dump({'source': 'Warcraft Logs (forever), top-100 DPS ranking kills, read 2026-12-15', 'encounters': out},
          open(OUT, 'w'), indent=1)
for x in out:
    print(f"{x['raid']:17} {x['name']:28} lvl {x['level']} {x['mobType']:9} targets {x['targets']} {x['duration']:>6}s HP {x['health']:>9,} npcs {x['npcIds']} adds: {x['adds']}")
