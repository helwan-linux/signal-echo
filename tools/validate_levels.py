# Usage: python3 tools/validate_levels.py levels.go   (checks every sector is solvable and sane)
import re, sys
from collections import deque
src = open(sys.argv[1]).read()
blocks = re.split(r"\n\t\{\n\t\tName:", src)[1:]
levels = []
for b in blocks:
    name = re.search(r'"(.*?)"', b).group(1)
    hint = re.search(r'Hint:\s*"(.*?)"', b)
    g = lambda k: int(re.search(rf"\b{k}:\s*(\d+)", b).group(1))
    grid = [[int(x) for x in row.split(",")] for row in re.findall(r"\{((?:\d,\s*){14}\d)\}", b)]
    en = [(int(a), int(c), float(s), float(h)) for a, c, s, h in re.findall(r"\{X: (\d+), Y: (\d+), Speed: ([\d.]+), HearDist: ([\d.]+)\}", b)]
    levels.append(dict(name=name, hint=hint.group(1) if hint else "", grid=grid, px=g("PlayerX"), py=g("PlayerY"),
                       kx=g("KeyX"), ky=g("KeyY"), ex=g("ExitX"), ey=g("ExitY"), dec=g("MaxDecoys"), par=g("ParEchoes"), en=en))
print("levels parsed:", len(levels))
def bfs(grid, s, door_open):
    seen = {s}; q = deque([s]); dist = {s: 0}
    while q:
        r, c = q.popleft()
        for dr, dc in ((1,0),(-1,0),(0,1),(0,-1)):
            n = (r+dr, c+dc)
            if 0 <= n[0] < 15 and 0 <= n[1] < 15 and n not in seen:
                v = grid[n[0]][n[1]]
                if v == 0 or (v == 2 and door_open):
                    seen.add(n); dist[n] = dist[(r,c)] + 1; q.append(n)
    return dist
problems = 0
for i, L in enumerate(levels, 1):
    grid = L["grid"]; P=(L["py"],L["px"]); K=(L["ky"],L["kx"]); E=(L["ey"],L["ex"])
    def bad(msg):
        global problems; problems += 1; print(f"L{i:02d} {L['name']}: {msg}")
    if len(grid) != 15 or any(len(r) != 15 for r in grid): bad("grid shape"); continue
    for lab, cell in (("player", P), ("key", K), ("exit", E)):
        if grid[cell[0]][cell[1]] != 0: bad(f"{lab} on non-floor cell {cell} = {grid[cell[0]][cell[1]]}")
    d0 = bfs(grid, P, False)
    if K not in d0: bad("key unreachable without door")
    d1 = bfs(grid, P, True)
    if E not in d1: bad("exit unreachable even with doors open")
    if E in d0 and not any(2 in r for r in grid): pass
    for (x, y, sp, hd) in L["en"]:
        if grid[y][x] != 0: bad(f"enemy at ({x},{y}) in non-floor cell")
        elif (y, x) not in d1: bad(f"enemy at ({x},{y}) sealed away from player")
        elif d1[(y,x)] <= 2: bad(f"enemy at ({x},{y}) starts {d1[(y,x)]} steps from player")
    if not L["en"]: bad("no enemies")
    if K in d0 and E in d1: L["solve"] = d0[K] + (bfs(grid, K, True).get(E, 9999))
    border_open = any(grid[0][c]!=1 or grid[14][c]!=1 or grid[c][0]!=1 or grid[c][14]!=1 for c in range(15))
    if border_open: bad("border has a gap")
print("problems:", problems)
import statistics
print("enemies per level:", [len(L["en"]) for L in levels])
print("speeds range:", min(e[2] for L in levels for e in L["en"]), max(e[2] for L in levels for e in L["en"]))
print("solve lengths:", [L.get("solve") for L in levels][:20], "...")
print("doors per level:", [sum(r.count(2) for r in L["grid"]) for L in levels])
print("par/decoys sample:", [(L["par"], L["dec"]) for L in levels][::10])
print("hints empty:", sum(1 for L in levels if not L["hint"]))
