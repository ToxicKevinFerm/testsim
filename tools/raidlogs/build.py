"""Builds internal/sims/raids.json from raid_bosses.json (sweep.py's Warcraft Logs readings).

For each encounter: the median kill time of the top-100 DPS rankings' kills, the bosses' level and health from the
target resources of damage events, how many enemies take a real share of the hits (the targets the sim fights at
once), and the adds. Creature types are not in combat logs; they, the kill lengths and the damage split come from the
user's table (TABLE below).
"""
import json, os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, '..', '..', 'internal', 'sims', 'raids.json')
RAIDS = {'Hyjal Summit': (16597, 20), 'Barrow Deeps': (16871, 10), 'Onyxia': (2159, 40)}
RAID_NAMES = {'Hyjal Summit': 'Hyjal Summit', 'Barrow Deeps': 'The Barrow Deeps', 'Onyxia': "Onyxia's Lair"}

# The user's table (2026-12-15): each encounter's median kill length, creature types and where the damage goes. The
# enemies the sim fights are the named bosses with 20% or more of the damage, each with its creature type; add waves
# (Treants, whelps, Rumblers, Brambles) are left out, since a target there the whole fight would give cleave classes
# damage they do not get, and the damage split says what that leaves out.
TABLE = {
    3491: (133, [('Chillhowl', 'Beast')], 'boss 100%'),
    3486: (154, [('Elder Tangleclaw', 'Humanoid')], 'boss 66%, Raging Rumbler 18%, totems 16% (Elemental)'),
    3489: (156, [('Broodweaver Arrax', 'Beast'), ('Khalith the Dreadspinner', 'Beast')], 'Broodweaver Arrax 60%, Khalith 40%'),
    3483: (127, [('Well of Sorrow', 'Elemental')], 'boss 90%, Corrupted Tear 10%'),
    3484: (169, [('Amethrax', 'Giant')], 'boss 100%'),
    3487: (220, [("Del'lynar Songwood", 'Humanoid')], 'boss 100%'),
    3485: (260, [('Ravus', 'Demon'), ('Darlissa', 'Demon')], 'about 50/50 between the two'),
    3490: (361, [('Sonya Darkhallow', 'Humanoid'), ('Avatar of Vengeance', 'Humanoid')], 'boss 77%, Avatar 23%'),
    3337: (177, [('Bandalar, Summit Guardian', 'Humanoid')], 'boss 74%, Treants 26% (Elemental)'),
    3338: (136, [('Old Gloomlurker', 'Elemental')], 'boss 87%, adds 13%'),
    3345: (173, [('Gharalis the Abyssal', 'Undead'), ('Kathris', 'Undead')], 'boss 76%, Kathris 24%'),
    3346: (173, [('Kathris', 'Undead')], 'boss 100%'),
    3344: (173, [('Ancient of Decay', 'Elemental')], 'boss 100%'),
    3339: (268, [('Vaelorian', 'Humanoid'), ('Basaltus', 'Giant'), ('Astraea', 'Dragonkin')], 'three bosses at about a third each'),
    3340: (228, [('Stormwraith', 'Beast'), ('Sylvestris Dusksong', 'Humanoid')], 'Stormwraith 53%, Sylvestris 47%'),
    3341: (112, [('Anara Chillwind', 'Humanoid')], 'boss 100%'),
    3342: (271, [('Elder Minderel', 'Humanoid')], 'boss 51%, 5 adds about 8-11% each (partly Beast)'),
    3343: (241, [('Tracker Stillwind', 'Humanoid')], 'boss 100%'),
    3347: (280, [('Elder Sendariel', 'Humanoid')], 'Treants 46% (Elemental), Sendariel 38%, other council 15%'),
    3348: (264, [('Nythus the Dreambound', 'Dragonkin')], 'boss 87%, Crushing Bramble 13%'),
    3349: (409, [('Valdrus Blackthorne', 'Humanoid')], 'boss 80%, Wild Spirit 17%'),
    251084: (663, [('Onyxia', 'Dragonkin')], 'boss 57%, whelps 33%, Lair Guards 9%'),
}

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
    # A new encounter has no row in TABLE yet: its length comes from the logs and its type stays Unknown until
    # someone adds one.
    duration, enemies, damage = TABLE.get(eid, (r['duration_median_s'], [(m['name'], 'Unknown') for m in fought], ''))
    levels = {m['name']: m['level'] for m in npcs.values()}
    zone, size = RAIDS[r['raid']]
    out.append({
        'encounter': eid, 'name': r['name'], 'raid': RAID_NAMES[r['raid']], 'zoneId': zone, 'raidSize': size,
        'npcIds': sorted(m['gameID'] for m in bosses),
        'enemies': [{'name': n, 'mobType': t, 'level': levels.get(n, 63)} for n, t in enemies],
        'health': main['maxHP'], 'damage': damage,
        'adds': ', '.join(f"{m['count']} {m['name']}" for m in adds[:3]),
        'duration': duration,
    })
out.sort(key=lambda x: (x['raid'], x['duration'] or 0))
json.dump({'source': 'Warcraft Logs (forever) 2026-12-15: levels, health, loot NPCs and adds from top-100 DPS ranking kills; kill lengths, creature types and damage split from the user\'s table',
           'encounters': out},
          open(OUT, 'w'), indent=1)
for x in out:
    print(f"{x['raid']:17} {x['name']:26} {x['duration']:>4}s " + ' + '.join(f"{e['name']} ({e['mobType']} {e['level']})" for e in x['enemies']))
