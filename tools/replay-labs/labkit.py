import hashlib, lzma, math, os, struct, sys, time

OUT = sys.argv[1]
os.makedirs(OUT, exist_ok=True)
CS, OD = 4, 9
R = 54.4 - 4.48 * CS
BEAT = 500.0
SV = 1.4  # 140 px per beat

def uleb(n):
    b = bytearray()
    while True:
        c = n & 0x7f; n >>= 7
        if n: b.append(c | 0x80)
        else: b.append(c); break
    return bytes(b)

def s(x):
    if not x: return b'\x00'
    e = x.encode(); return b'\x0b' + uleb(len(e)) + e

def osu_text(title, objs):
    return f"""osu file format v14

[General]
AudioFilename: silent.mp3
AudioLeadIn: 0
PreviewTime: -1
Countdown: 0
SampleSet: Normal
StackLeniency: 0.7
Mode: 0
LetterboxInBreaks: 0
WidescreenStoryboard: 0

[Editor]
DistanceSpacing: 1
BeatDivisor: 4
GridSize: 32
TimelineZoom: 1

[Metadata]
Title:{title}
TitleUnicode:{title}
Artist:goosu lab
ArtistUnicode:goosu lab
Creator:goosu
Version:lab
Source:
Tags:goosu lab
BeatmapID:0
BeatmapSetID:-1

[Difficulty]
HPDrainRate:0
CircleSize:{CS}
OverallDifficulty:{OD}
ApproachRate:9
SliderMultiplier:{SV}
SliderTickRate:1

[Events]

[TimingPoints]
0,{BEAT},4,1,0,100,1,0

[HitObjects]
""" + "\n".join(objs) + "\n"

class Map:
    def __init__(s_):
        s_.objs = []; s_.cur = []   # cur: list of (t, x, y) cursor keypoints
        s_.keys = []  # (t_down, t_up)
        s_.marks = set()
    def circle(s_, t, x, y, new=False):
        s_.objs.append(f"{int(x)},{int(y)},{int(t)},{1|(4 if new else 0)},0,0:0:0:0:")
    def slider(s_, t, x, y, x2, y2, new=False, slides=1):
        L = math.hypot(x2-x, y2-y)
        s_.objs.append(f"{int(x)},{int(y)},{int(t)},{2|(4 if new else 0)},0,L|{int(x2)}:{int(y2)},{slides},{L},0|0,0:0|0:0,0:0:0:0:")
    def path(s_, pts):  # keypoints of the cursor
        s_.cur += [(int(round(p[0])), p[1], p[2]) for p in pts]
    def key(s_, a, b, mask=1):
        a = int(round(a)); b = int(round(b))
        s_.keys.append((a, b, mask)); s_.marks.update([a, b])

def sample(m, step=8):
    cur = sorted(m.cur)
    t0 = cur[0][0]; t1 = cur[-1][0]
    times = set(range(int(t0), int(t1)+1, step)) | m.marks | {int(c[0]) for c in cur}
    out = []
    j = 0
    for t in sorted(times):
        while j+1 < len(cur) and cur[j+1][0] <= t: j += 1
        a = cur[j]; b = cur[min(j+1, len(cur)-1)]
        if b[0] == a[0] or t >= b[0]: x, y = (b[1], b[2]) if t >= b[0] else (a[1], a[2])
        else:
            u = (t-a[0])/(b[0]-a[0]); x = a[1]+(b[1]-a[1])*u; y = a[2]+(b[2]-a[2])*u
        k = 0
        for (d, u_, mk) in m.keys:
            if d <= t < u_: k |= mk
        out.append((t, round(x, 2), round(y, 2), k))
    return out

def write(name, title, m, mods=1):
    osu = osu_text(title, m.objs).encode()
    fn = f"goosu lab - {title} (goosu) [lab]"
    open(f"{OUT}/{fn}.osu", "wb").write(osu)
    md5 = hashlib.md5(osu).hexdigest()
    frames = m.raw if getattr(m, 'raw', None) else sample(m)
    txt = "0|256|-500|0,-1|256|-500|0,"
    prev = -1
    for (t, x, y, k) in frames:
        txt += f"{t-prev}|{x}|{y}|{k},"; prev = t
    txt += "-12345|0|0|12345,"
    comp = lzma.compress(txt.encode(), format=lzma.FORMAT_ALONE,
        filters=[{"id": lzma.FILTER_LZMA1, "dict_size": 1<<20, "lc": 3, "lp": 0, "pb": 2}])
    b = bytearray()
    b += bytes([0]) + struct.pack('<i', 20220101) + s(md5) + s("goosu lab") + s(hashlib.md5(comp).hexdigest())
    b += struct.pack('<6H', 0, 0, 0, 0, 0, 0) + struct.pack('<i', 0) + struct.pack('<H', 0) + bytes([0])
    b += struct.pack('<i', mods) + s("") + struct.pack('<q', 621355968000000000 + int(time.time())*10**7)
    b += struct.pack('<i', len(comp)) + comp + struct.pack('<q', 0)
    open(f"{OUT}/goosu-lab-{name}.osr", "wb").write(b)
    print(name, md5, len(m.objs), "objects")

# ---------- map A: the follow radius of a slider ----------
# Each slider is horizontal, 1000 ms long, with one tick at +500. The cursor
# follows the ball exactly, goes d radii aside at the tick and comes back.
def mapA():
    m = Map()
    ds = [1.0, 2.0, 2.15, 2.25, 2.3, 2.35, 2.4, 2.45, 2.5, 2.6, 3.0]
    t = 2000
    m.path([(0, 256, 192), (t-200, 100, 192)])
    for i, d in enumerate(ds):
        y = 120 if i % 2 == 0 else 280     # upper / lower, aside moves to the middle
        side = 1 if y < 192 else -1
        x0, x1 = 100, 380
        m.slider(t, x0, y, x1, y, new=True)
        m.key(t, t+1000+20)
        def ball(tt): return x0 + (x1-x0)*(tt-t)/1000
        pts = [(t, x0, y)]
        tk = t + 500
        for dt in (-40, -24, -16, -8):
            pts.append((tk+dt, ball(tk+dt), y))
        pts.append((tk, ball(tk), y + side*d*R))
        for dt in (8, 16, 24, 40):
            pts.append((tk+dt, ball(tk+dt), y))
        pts.append((t+1000, x1, y))
        pts.append((t+1020, x1, y))
        m.path(pts)
        nxt = t + 3000
        # travel to the start of the next one
        m.path([(t+1100, x1, y), (nxt-300, 100, 120 if (i+1) % 2 == 0 else 280)])
        t = nxt
    m.path([(t, 256, 192)])
    return m, ds

# ---------- map B: hit windows of circles ----------
def mapB():
    m = Map(); info = []
    groups = [("50/miss", [106, 108, 109, 110, 111, 112, 114]),
              ("100/50", [64, 66, 67, 68, 69, 70, 72]),
              ("300/100", [22, 24, 25, 26, 27, 28, 30])]
    t = 2000
    m.path([(0, 256, 192)])
    for g, offs in groups:
        for e in offs:
            x, y = 256, 192
            m.circle(t, x, y, new=True)
            m.path([(t-200, x, y), (t+200, x, y)])
            m.key(t+e, t+e+40)
            info.append((g, e))
            t += 700
    return m, info

# ---------- map C: when the head miss breaks the combo ----------
def mapC():
    m = Map()
    t = 2000
    def run(n, t, first_new=True):
        for i in range(n):
            x = 200 if i % 2 == 0 else 312
            m.circle(t, x, 192, new=(i == 0))
            m.path([(t-20, x, 192), (t+20, x, 192)])
            m.key(t, t+40)
            t += 400
        return t
    t = run(20, t)
    T = t + 600
    # slider 1000 ms with a tick at +500; cursor away, head not clicked
    m.slider(T, 100, 192, 380, 192, new=True)
    # the extra circle in the middle of it, far from the head, hit at +300
    m.circle(T+300, 380, 60)
    m.path([(T-200, 312, 192), (T-100, 256, 340), (T+250, 380, 60), (T+300, 380, 60)])
    m.key(T+300, T+1020)
    def ball(tt): return 100 + 280*(tt-T)/1000
    m.path([(T+400, ball(T+400), 192), (T+500, ball(T+500), 192), (T+1000, 380, 192), (T+1020, 380, 192)])
    # then 10 more circles
    t = T + 2000
    m.path([(T+1100, 380, 192), (t-60, 200, 192)])
    run(10, t)
    return m


def circles_run(m, n, t):
    for i in range(n):
        x = 200 if i % 2 == 0 else 312
        m.circle(t, x, 192, new=(i == 0))
        m.path([(t-20, x, 192), (t+20, x, 192)])
        m.key(t, t+40)
        t += 400
    return t

# ---------- map D: a click on a slider head before the window ----------
def mapD():
    m = Map()
    cases = [("click on time", 0), ("-60", -60), ("-100", -100), ("-130", -130), ("-170", -170), ("-250", -250), ("-350", -350), ("no click, key at +300", None)]
    t = 2000
    for lab, e in cases:
        t = circles_run(m, 4, t)
        T = t + 600
        m.slider(T, 100, 192, 380, 192, new=True)
        def ball(tt): return 100 + 280*(tt-T)/1000
        if e is None:
            m.path([(T-200, 312, 192), (T-100, 150, 280), (T+280, 150, 280), (T+330, ball(T+330), 192)])
            m.key(T+300, T+1020)
        else:
            m.path([(T-400+min(e,0)-50, 312, 192), (T+e-20, 100, 192), (T, 100, 192)])
            m.key(T+e, T+1020)
        pts = [(T+20, ball(T+20), 192)] if e is not None else []
        m.path(pts + [(T+500, ball(T+500), 192), (T+1000, 380, 192), (T+1020, 380, 192)])
        m.path([(T+1100, 380, 192), (T+1500, 200, 192)])
        t = T + 1700
    t = circles_run(m, 4, t)
    return m, [c[0] for c in cases]

# ---------- map E: a short slider with many repeats ----------
def mapE():
    m = Map()
    R_ = R
    # (label, cursor x relative to the head, y offset in radii)
    cases = [("middle", 16, 0), ("middle +0.5R aside", 16, 0.5), ("middle +1.0R", 16, 1.0), ("middle +1.5R", 16, 1.5),
             ("middle +2.0R", 16, 2.0), ("middle +2.3R", 16, 2.3), ("at the head end", 0, 0), ("20 px beyond the head", -20, 0)]
    t = 2000
    for lab, dx, dy in cases:
        t = circles_run(m, 4, t)
        T = t + 600
        x0, y0 = 200, 192
        m.slider(T, x0, y0, x0+32, y0, new=True, slides=21)
        m.key(T, T+1100)
        span = 32/(100*SV)*BEAT
        tx, ty = x0+dx, y0 + dy*R_
        m.path([(T-200, 312, 192), (T-20, x0, y0), (T, x0, y0), (T+60, tx, ty), (T+21*span, tx, ty), (T+21*span+60, 312, 192)])
        t = T + int(21*span) + 700
    t = circles_run(m, 4, t)
    return m, [c[0] for c in cases]


# ---------- map F: the second finger: a press just after a hit, early on the next slider ----------
def mapF():
    m = Map()
    cases = []
    t = 2000
    for prev in ("circle", "slider"):
        for delta in (1, 11, 25):
            t = circles_run(m, 4, t)
            T = t + 600            # time of the previous object P
            px, py = 100, 200
            qx, qy = 125, 200
            if prev == "circle":
                m.circle(T, px, py, new=True)
                ptail = T + 20
            else:
                m.slider(T, px, py, px+14, py, new=True)   # a short slider (~50 ms)
                ptail = T + 60
            Tq = T + 192
            m.slider(Tq, qx, qy, qx+60, qy, new=True)     # Q: 60 px = ~430 ms
            # cursor: on P, then between P and Q (inside the radius of both)
            m.path([(T-300, 312, 192), (T-20, 112, 200), (T+12, 112, 200), (Tq-20, 118, 200), (Tq, 125, 200), (Tq+430, 185, 200), (Tq+470, 185, 200)])
            # first key at P (+12), the second key `delta` ms later, both held a while
            t1 = T + 12; t2 = t1 + delta
            m.key(t1, t1 + 60, 10)       # the first finger (right: M2|K2)
            m.key(t2, Tq + 500, 5)       # the second finger (left: M1|K1), held through Q
            cases.append((prev, delta))
            t = Tq + 1200
    t = circles_run(m, 4, t)
    return m, cases


# ---------- map G: are the objects squares? circles clicked / slider ticks with the cursor on a diagonal ----------
def mapG():
    m = Map()
    t = 2000
    m.path([(0, 256, 192)])
    circ = [("axis 0.9R", 0.9, 0), ("axis 1.1R", 1.1, 0), ("diag 0.7R,0.7R (=0.99R)", 0.7, 0.7),
            ("diag 0.8R,0.8R (=1.13R)", 0.8, 0.8), ("diag 0.9R,0.9R (=1.27R)", 0.9, 0.9)]
    for lab, cx, cy in circ:
        x, y = 256, 192
        m.circle(t, x, y, new=True)
        m.path([(t-200, x+cx*R, y+cy*R), (t+200, x+cx*R, y+cy*R)])
        m.key(t, t+40)
        t += 800
    t += 1200
    slid = [("control axis 1.5R", 1.5, 0), ("diag 1.5R,1.5R (=2.12R)", 1.5, 1.5), ("diag 1.8R,1.8R (=2.55R)", 1.8, 1.8),
            ("diag 2.2R,2.2R (=3.1R)", 2.2, 2.2), ("control axis 2.5R", 2.5, 0)]
    m.path([(t-300, 100, 192)])
    for i, (lab, cx, cy) in enumerate(slid):
        y = 192
        x0, x1 = 100, 380
        m.slider(t, x0, y, x1, y, new=True)
        m.key(t, t+1000+20)
        def ball(tt): return x0 + (x1-x0)*(tt-t)/1000
        tk = t + 500
        pts = [(t, x0, y)]
        for dt in (-40, -24, -16, -8):
            pts.append((tk+dt, ball(tk+dt), y))
        pts.append((tk, ball(tk)+cx*R, y+cy*R))
        for dt in (8, 16, 24, 40):
            pts.append((tk+dt, ball(tk+dt), y))
        pts.append((t+1000, x1, y)); pts.append((t+1020, x1, y))
        m.path(pts)
        nxt = t + 3000
        m.path([(t+1100, x1, y), (nxt-300, 100, y)])
        t = nxt
    m.path([(t, 256, 192)])
    return m, [c[0] for c in circ], [c[0] for c in slid]


# ---------- map H: the end of a slider and the next circle ----------
def mapH():
    m = Map()
    deltas = [-80, -60, -40, -37, -36, -35, -30, -20, -10, 0, 20]
    t = 2000
    m.path([(0, 100, 192)])
    for d in deltas:
        T = t
        x0, x1, y = 100, 380, 192
        m.slider(T, x0, y, x1, y, new=True)
        end = T + 1000
        Ec = end + d
        m.circle(Ec, 380, 332, new=True)
        m.key(T, Ec + 60, 1)          # the finger on the slider is held
        m.key(Ec, Ec + 40, 2)         # the second finger taps the circle
        def ball(tt): return x0 + (x1-x0)*(tt-T)/1000
        pts = [(T-300, x0, y), (T, x0, y), (Ec-2, min(ball(Ec-2), x1), y), (Ec-1, 380, 332-70), (Ec, 380, 332), (Ec+80, 380, 332)]
        m.path(pts)
        m.path([(Ec+200, 380, 332), (Ec+1500, 100, 192)])
        t = Ec + 2200
    return m, deltas


# ---------- map I: a slider whose head is not clicked, a key pressed elsewhere ----------
def mapI():
    m = Map()
    cases = [("circle at +130", 130, True), ("circle at +300", 300, True), ("circle at +600", 600, True),
             ("circle at +900", 900, True), ("no circle, key in the empty place at +300", 300, False)]
    t = 2000
    for lab, d, circ in cases:
        t = circles_run(m, 4, t)
        T = t + 600
        m.slider(T, 100, 192, 380, 192, new=True)
        if circ:
            m.circle(T+d, 380, 60)
        def ball(tt): return 100 + 280*(tt-T)/1000
        m.path([(T-200, 312, 192), (T-100, 256, 340), (T+d-50, 380, 60), (T+d, 380, 60)])
        m.key(T+d, T+1020)
        m.path([(T+d+120, ball(T+d+120), 192), (T+1000, 380, 192), (T+1020, 380, 192)])
        m.path([(T+1100, 380, 192), (T+1500, 200, 192)])
        t = T + 1700
    t = circles_run(m, 4, t)
    return m, [c[0] for c in cases]


# ---------- map K: the two short sliders of 125ee3 (real geometry) ----------
def mapK():
    m = Map()
    span = 30/(100*SV)*BEAT
    cases = [("press at P+30 (early in P), key1 till P+323", 30, 323),
             ("press at P+278 (as in 125ee3), key1 till P+323", 278, 323),
             ("press at P+278, key1 released at P+250 (P not held for a moment)", 278, 250),
             ("press at P+278, key1 held till the end of P", 278, 430)]
    t = 2000
    for lab, press, rel in cases:
        for i in range(4):
            x = 440 if i % 2 == 0 else 472
            m.circle(t, x, 120+16*i, new=(i == 0))
            m.path([(t-30, x, 120+16*i), (t+30, x, 120+16*i)])
            m.key(t, t+40, 5)
            t += 300
        T = t + 500
        Tq = T + 462
        m.slider(T, 472, 152, 472, 182, new=True, slides=9)
        m.slider(Tq, 472, 192, 472, 222, new=True, slides=21)
        m.path([(T-200, 440, 130), (T-10, 471, 147), (T, 471, 147), (T+200, 467, 164), (T+330, 467, 164), (Tq, 469, 190), (Tq+21*span+100, 469, 190)])
        m.key(T, T+rel, 5)                       # first finger, on the first slider
        m.key(T+press, Tq+21*span+60, 10)       # the second finger, held through the second slider
        t = Tq + int(21*span) + 1500
    for i in range(4):
        m.circle(t, 440 if i % 2 == 0 else 472, 120+16*i, new=(i == 0)); m.path([(t-30, 460, 130), (t+130, 460, 130)]); m.key(t, t+40, 5); t += 300
    return m, [c[0] for c in cases]


def mapL():
    m = Map()
    def dur(x, y, x2, y2, slides): return math.hypot(x2-x, y2-y)/(100*SV)*BEAT*slides
    Ax, Ay, Ax2, Ay2 = 202, 258, 140, 272
    Bx, By, Bx2, By2 = 102, 228, 56, 273
    dA = dur(Ax, Ay, Ax2, Ay2, 1); dB = dur(Bx, By, Bx2, By2, 3)
    # (label, click offset to B head (negative = early), A before B by, key1 gap?, isolated)
    cases = [("click -105, A just before, key gap at A tail (as 2b8dc7 obj 251/252)", -105, "gap"),
             ("click -105, A just before, key1 held through A (no gap)", -105, "held"),
             ("click -105, A far before (B isolated)", -105, "iso"),
             ("click -60, A just before, key gap", -60, "gap"),
             ("click -20, A just before, key gap", -20, "gap"),
             ("click -105, A just before, key gap, B alone but A missing (control, no A)", -105, "noA")]
    t = 2000
    for lab, c, mode in cases:
        for i in range(10):
            x = 440 if i % 2 == 0 else 472
            m.circle(t, x, 120+16*i, new=(i == 0))
            m.path([(t-30, x, 120+16*i), (t+30, x, 120+16*i)])
            m.key(t, t+40, 5)
            t += 300
        T = t + 500
        if mode == "iso": TA = T - 600
        else: TA = T
        TB = (T + 187) if mode in ("gap", "held", "noA") else (T + 187)
        if mode == "iso": TA = TB - 700
        # A
        if mode != "noA":
            m.slider(TA, Ax, Ay, Ax2, Ay2, new=True, slides=1)
        m.slider(TB, Bx, By, Bx2, By2, new=True, slides=3)
        press = TB + c
        endB = TB + dB
        pts = [(TA-200, 440, 130), (TA-10, Ax-1, Ay-1), (TA, Ax-1, Ay-1), (TA+dA, Ax2, Ay2),
               (press-5, Bx+24, By+12), (press, Bx+24, By+12), (TB+dB/6+60, 76, 248), (endB+60, 76, 248)]
        if mode == "noA":
            pts = [(TB-700, 440, 130), (press-60, Bx+24, By+12), (press, Bx+24, By+12), (TB+dB/6+60, 76, 248), (endB+60, 76, 248)]
        m.path(pts)
        if mode != "noA" and mode != "iso":
            k1_end = TA + dA + 20 if mode == "held" else TA + 47
            if mode == "gap" and c == -105: k1_end = TA + 47
            m.key(TA - 20, k1_end, 5)
        if mode == "iso":
            m.key(TA - 20, TA + dA + 20, 5)  # A is in iso mode played earlier
        m.key(press, endB + 40, 10)
        t = int(endB) + 1500
    for i in range(4):
        m.circle(t, 440 if i % 2 == 0 else 472, 120+16*i, new=(i == 0)); m.path([(t-30, 460, 130), (t+30, 460, 130)]); m.key(t, t+40, 5); t += 300
    return m, [c[0] for c in cases]

def mapM():
    m = Map()
    def dur(x, y, x2, y2, slides): return math.hypot(x2-x, y2-y)/(100*SV)*BEAT*slides
    Ax, Ay, Ax2, Ay2 = 202, 258, 140, 272
    Bx, By, Bx2, By2 = 102, 228, 56, 273
    dA = dur(Ax, Ay, Ax2, Ay2, 1); dB = dur(Bx, By, Bx2, By2, 3)
    cases = [(93, 105), (93, 80), (30, 60), (30, 105), (0, 60), (20, 30), (60, 60), (93, 95)]
    t = 2000
    for X, c in cases:
        for i in range(10):
            x = 440 if i % 2 == 0 else 472
            m.circle(t, x, 120+16*i, new=(i == 0))
            m.path([(t-30, x, 120+16*i), (t+30, x, 120+16*i)])
            m.key(t, t+40, 5)
            t += 300
        TA = t + 500
        endA = TA + dA
        TB = int(round(endA + X)); endB = TB + dB
        press = TB - c
        m.slider(TA, Ax, Ay, Ax2, Ay2, new=True, slides=1)
        m.slider(TB, Bx, By, Bx2, By2, new=True, slides=3)
        leave = min(endA, press - 12)
        pts = [(TA-200, 440, 130), (TA-10, Ax-1, Ay-1), (TA, Ax-1, Ay-1)]
        # follow A while it is the ball, but leave towards B before the press
        fa = lambda u: (Ax+(Ax2-Ax)*u, Ay+(Ay2-Ay)*u)
        uL = min(1.0, max(0.0, (leave-TA)/dA))
        pts += [(leave, *fa(uL)), (press-5, Bx+24, By+12), (press, Bx+24, By+12), (TB+dB/6+60, 76, 248), (endB+60, 76, 248)]
        m.path(pts)
        m.key(TA-20, TA+47, 5)
        m.key(press, endB + 40, 10)
        t = int(endB) + 1500
    for i in range(4):
        m.circle(t, 440 if i % 2 == 0 else 472, 120+16*i, new=(i == 0)); m.path([(t-30, 460, 130), (t+130, 460, 130)]); m.key(t, t+40, 5); t += 300
    return m, cases
def mapN():
    m = Map()
    def dur(x, y, x2, y2, slides): return math.hypot(x2-x, y2-y)/(100*SV)*BEAT*slides
    Ax, Ay, Ax2, Ay2 = 202, 258, 140, 272
    Bx, By, Bx2, By2 = 102, 228, 56, 273
    dA = dur(Ax, Ay, Ax2, Ay2, 1); dB = dur(Bx, By, Bx2, By2, 3)
    cases = [(30, 105, "sep"), (0, 60, "sep"), (30, 105, "ovl"), (0, 60, "ovl"), (15, 60, "sep"), (15, 60, "ovl"), (75, 105, "sep"), (45, 105, "sep")]
    t = 2000
    for X, c, mode in cases:
        for i in range(10):
            x = 440 if i % 2 == 0 else 472
            m.circle(t, x, 120+16*i, new=(i == 0))
            m.path([(t-30, x, 120+16*i), (t+30, x, 120+16*i)])
            m.key(t, t+40, 5)
            t += 300
        TA = t + 500
        endA = TA + dA
        TB = int(round(endA + X)); endB = TB + dB
        press = TB - c
        m.slider(TA, Ax, Ay, Ax2, Ay2, new=True, slides=1)
        m.slider(TB, Bx, By, Bx2, By2, new=True, slides=3)
        leave = min(endA, press - 12)
        pts = [(TA-200, 440, 130), (TA-10, Ax-1, Ay-1), (TA, Ax-1, Ay-1)]
        # follow A while it is the ball, but leave towards B before the press
        fa = lambda u: (Ax+(Ax2-Ax)*u, Ay+(Ay2-Ay)*u)
        uL = min(1.0, max(0.0, (leave-TA)/dA))
        pts += [(leave, *fa(uL)), (press-5, Bx+24, By+12), (press, Bx+24, By+12), (TB+dB/6+60, 76, 248), (endB+60, 76, 248)]
        m.path(pts)
        k1u = (press + 30) if mode == 'ovl' else max(TA + 5, press - 25)
        m.key(TA-20, k1u, 5)
        m.key(press, endB + 40, 10)
        t = int(endB) + 1500
    for i in range(4):
        m.circle(t, 440 if i % 2 == 0 else 472, 120+16*i, new=(i == 0)); m.path([(t-30, 460, 130), (t+130, 460, 130)]); m.key(t, t+40, 5); t += 300
    return m, cases
def mapO():
    m = Map()
    def dur(x, y, x2, y2, slides): return math.hypot(x2-x, y2-y)/(100*SV)*BEAT*slides
    Ax, Ay, Ax2, Ay2 = 202, 258, 140, 272
    Bx, By, Bx2, By2 = 102, 228, 56, 273
    dA = dur(Ax, Ay, Ax2, Ay2, 1); dB = dur(Bx, By, Bx2, By2, 3)
    cases = [(93, 105, "sep"), (30, 105, "sep"), (15, 60, "sep"), (0, 60, "sep"), (45, 60, "sep"), (60, 90, "sep"), (30, 60, "ovl"), (93, 60, "sep")]
    t = 2000
    for X, c, mode in cases:
        for i in range(10):
            x = 440 if i % 2 == 0 else 472
            m.circle(t, x, 120+16*i, new=(i == 0))
            m.path([(t-30, x, 120+16*i), (t+30, x, 120+16*i)])
            m.key(t, t+40, 5)
            t += 300
        TA = t + 500
        endA = TA + dA
        TB = int(round(endA + X)); endB = TB + dB
        press = TB - c
        m.slider(TA, Ax, Ay, Ax2, Ay2, new=True, slides=1)
        m.circle(TB, Bx, By, new=True)
        leave = min(endA, press - 12)
        pts = [(TA-200, 440, 130), (TA-10, Ax-1, Ay-1), (TA, Ax-1, Ay-1)]
        # follow A while it is the ball, but leave towards B before the press
        fa = lambda u: (Ax+(Ax2-Ax)*u, Ay+(Ay2-Ay)*u)
        uL = min(1.0, max(0.0, (leave-TA)/dA))
        pts += [(leave, *fa(uL)), (press-5, Bx+24, By+12), (press, Bx+24, By+12), (TB+60, Bx+24, By+12), (TB+200, Bx+24, By+12)]
        m.path(pts)
        k1u = (press + 30) if mode == 'ovl' else max(TA + 5, press - 25)
        m.key(TA-20, k1u, 5)
        m.key(press, TB + 100, 10)
        t = TB + 1500
    for i in range(4):
        m.circle(t, 440 if i % 2 == 0 else 472, 120+16*i, new=(i == 0)); m.path([(t-30, 460, 130), (t+130, 460, 130)]); m.key(t, t+40, 5); t += 300
    return m, cases

# ---------- map P: follow radius at the END of a slider ----------
# horizontal slider of 120 px (no ticks, ~428 ms). The cursor follows the ball,
# goes d radii aside only around the tail check (end-36) and comes back.
def tailT(t, L):
    dur = L/(100*SV)*BEAT
    return t, dur, math.floor(t+dur) - 36
def mapP():
    m = Map(); ds = [1.0, 2.0, 2.3, 2.35, 2.4, 2.45, 2.5, 2.6, 3.0]
    t = 2000
    m.path([(0, 256, 192), (t-200, 100, 120)])
    L = 120
    for i, d in enumerate(ds):
        y = 120 if i % 2 == 0 else 280
        side = 1 if y < 192 else -1
        x0, x1 = 100, 100+L
        t0, dur, T = tailT(t, L)
        m.slider(t, x0, y, x1, y, new=True)
        m.key(t, int(t+dur)+30)
        ball = lambda tt: x0 + L*min(1.0, (tt-t)/dur)
        pts = [(t, x0, y)]
        for dt in (-40, -24, -16, -8):
            pts.append((T+dt, ball(T+dt), y))
        pts.append((T, ball(T), y + side*d*R))
        for dt in (8, 16, 24):
            pts.append((T+dt, ball(T+dt), y))
        pts.append((int(t+dur)+30, x1, y))
        m.path(pts)
        nxt = t + 2500
        m.path([(int(t+dur)+60, x1, y), (nxt-300, 100, 120 if (i+1) % 2 == 0 else 280)])
        t = nxt
    m.path([(t, 256, 192)])
    return m, ds

# ---------- map Q: the MOMENT of the tail check ----------
# the cursor is on the ball until T+delta, then 3 radii aside (one ms later):
# the tail is hit when the game checks it before that moment.
def mapQ():
    m = Map(); cases = []
    t = 2000
    m.path([(0, 256, 192), (t-200, 100, 120)])
    i = 0
    for L in (100, 110, 120, 130):
        for delta in (-3, -2, -1, 0, 1, 2):
            y = 120 if i % 2 == 0 else 280
            side = 1 if y < 192 else -1
            x0, x1 = 100, 100+L
            t0, dur, T = tailT(t, L)
            m.slider(t, x0, y, x1, y, new=True)
            m.key(t, int(t+dur)+30)
            ball = lambda tt: x0 + L*min(1.0, (tt-t)/dur)
            X = T + delta
            pts = [(t, x0, y)]
            for dt in (-60, -40, -20):
                if t < X+dt-5: pts.append((X+dt, ball(X+dt), y))
            pts += [(X, ball(X), y), (X+1, ball(X+1), y + side*3*R), (int(t+dur)+30, x1, y + side*3*R)]
            m.path(pts)
            cases.append((L, round(t+dur, 2), T, delta))
            nxt = t + 2500
            m.path([(int(t+dur)+60, x1, y + side*3*R), (nxt-300, 100, 120 if (i+1) % 2 == 0 else 280)])
            t = nxt; i += 1
    m.path([(t, 256, 192)])
    return m, cases

# ---------- maps R and S: sparse frames (16 ms) around the tail check ----------
def sparse(kind):
    m = Map(); m.raw = []; cases = []
    L = 120
    ab = [(8, 8), (1, 15), (15, 1), (4, 12), (12, 4)]
    t = 2000; i = 0
    px, py = 256, 192
    def travel(t_from, x, y, t_to, x2, y2):
        if t_to <= t_from: return
        n = max(1, (t_to - t_from) // 16)
        for k in range(1, n+1):
            u = k/n
            m.raw.append((t_from + k*(t_to-t_from)//n, round(x+(x2-x)*u, 2), round(y+(y2-y)*u, 2), 0))
    m.raw.append((0, 256, 192, 0))
    for rev in (False, True):
        for a, b in ab:
            y = 120 if i % 2 == 0 else 280
            side = 1 if y < 192 else -1
            x0, x1 = 100, 100+L
            t0, dur, T = tailT(t, L)
            m.slider(t, x0, y, x1, y, new=True)
            ball = lambda tt: x0 + L*min(1.0, (tt-t)/dur)
            travel(m.raw[-1][0], m.raw[-1][1], m.raw[-1][2], t-30, x0, y)
            m.raw.append((t-1, x0, y, 0)); m.raw.append((t, x0, y, 1))
            Bt, At = T-a, T+b
            grid = [Bt - 16*k for k in range(0, 40) if Bt - 16*k > t + 6][::-1]
            for g in grid:
                m.raw.append((g, round(ball(g), 2), y, 1))
            away = y + side*3*R
            if kind == 'R':
                kb = ka = 1
                bpos = (round(ball(Bt), 2), away if rev else y)
                apos = (round(ball(At), 2), y if rev else away)
            else:
                bpos = (round(ball(Bt), 2), y); apos = (round(ball(At), 2), y)
                kb, ka = (0, 1) if rev else (1, 0)
            if kind == 'R':
                if m.raw[-1][0] == Bt: m.raw.pop()
                m.raw.append((Bt, bpos[0], bpos[1], kb))
            else:
                if m.raw[-1][0] == Bt: m.raw.pop()
                m.raw.append((Bt, bpos[0], bpos[1], kb))
            m.raw.append((At, apos[0], apos[1], ka))
            tailframes = [At + 16*k for k in range(1, 6)]
            for g in tailframes:
                if kind == 'R':
                    m.raw.append((g, round(ball(g), 2), y if rev else away, 1))
                else:
                    m.raw.append((g, round(ball(g), 2), y, 1))
            cases.append((kind, "rev" if rev else "fwd", a, b, T))
            end = tailframes[-1]
            nxt = t + 2500
            travel(end, m.raw[-1][1], m.raw[-1][2], nxt-30, 100, 120 if (i+1) % 2 == 0 else 280)
            t = nxt; i += 1
    return m, cases
def mapR(): return sparse('R')
def mapS(): return sparse('S')

# ---------- maps U, V, W: the geometry of circles with HR and EZ ----------
def circ_click(m, t, cx, cy, new=False):
    """a click at (cx, cy) for the circle that is hit at t"""
    m.path([(t-30, cx, cy), (t+30, cx, cy)])
    m.key(t, t+40)

def travel_to(m, t0, x0, y0, t1, x1, y1):
    m.path([(t0, x0, y0), (t1, x1, y1)])

def mapU():  # HR: flip of Y and the radius
    m = Map(); HR_R = 54.4 - 4.48 * 5.2
    cases = [("centre (flipped)", 0, 0, True), ("centre NOT flipped (y as in the file)", 0, 0, False)]
    for dx in (28, 30, 31, 32, 34, 36):
        cases.append((f"dx={dx}", dx, 0, True))
    for dy in (30, 33):
        cases.append((f"dy=+{dy}", 0, dy, True))
    t = 2000; x = 60; m.path([(0, 256, 192)])
    info = []
    for name, dx, dy, flip in cases:
        y = 100; fy = 384 - y
        m.circle(t, x, y, new=True)
        cx = x + dx; cy = (fy if flip else y) + dy
        m.path([(t-400, cx, cy)])
        circ_click(m, t, cx, cy)
        info.append((name, round(HR_R, 2), round(math.hypot(dx, dy), 1)))
        t += 1500; x += 38
    m.path([(t, 256, 192)])
    return m, info

def mapV():  # HR: the offset of a stack
    import itertools
    m = Map(); HR_R = 54.4 - 4.48 * 5.2
    scale = (1 - 0.7 * (5.2 - 5) / 5) / 2
    d = 6.4 * scale
    t = 2000; info = []; m.path([(0, 256, 192)])
    for k, (sx, sy) in enumerate([(-1, 1), (-1, -1), (1, 1), (1, -1)]):
        px, py = 100 + 110 * k, 150
        m.circle(t, px, py, new=True); m.circle(t + 150, px, py)
        fy = 384 - py
        cx = px + sx * d + sx * (HR_R - 1.5) / math.sqrt(2)
        cy = fy + sy * d + sy * (HR_R - 1.5) / math.sqrt(2)
        m.path([(t-400, cx, cy)]); circ_click(m, t, cx, cy)
        m.path([(t+150-30, px, fy), (t+150+30, px, fy)]); m.key(t+150, t+190)
        info.append((k+1, "offset of the first circle: x %+d d, y %+d d" % (sx, sy), round(d, 2)))
        t += 2000
    m.path([(t, 256, 192)])
    return m, info

def mapW():  # EZ: the radius
    m = Map(); EZ_R = 54.4 - 4.48 * 2
    t = 2000; x = 60; m.path([(0, 256, 192)]); info = []
    for name, dx, dy in [("centre", 0, 0)] + [(f"dx={v}", v, 0) for v in (40, 43, 45, 46, 47, 50)] + [("dy=44", 0, 44), ("dy=47", 0, 47)]:
        y = 192
        m.circle(t, x, y, new=True)
        cx, cy = x + dx, y + dy
        m.path([(t-400, cx, cy)]); circ_click(m, t, cx, cy)
        info.append((name, round(EZ_R, 2)))
        t += 1500; x += 48
    m.path([(t, 256, 192)])
    return m, info

def mapX():  # HR: tall stacks, 10 circles in one point
    m = Map(); HR_R = 54.4 - 4.48 * 5.2
    scale = (1 - 0.7 * (5.2 - 5) / 5) / 2; d = 6.4 * scale
    t = 2000; info = []; m.path([(0, 256, 192)])
    for k, sy in enumerate((-1, +1)):   # stack A: offsets (-,-) ; stack B: (-,+)
        px, py = 150 + 200 * k, 150
        fy = 384 - py
        for i in range(10):
            h = 9 - i   # the first circle has the highest stack
            m.circle(t + 80 * i, px, py, new=(i == 0))
            cx = px - h * d; cy = fy + sy * h * d
            m.path([(t + 80 * i - 40, cx, cy)]); circ_click(m, t + 80 * i, cx, cy)
        info.append(("A: click at (-h*d, -h*d)" if sy < 0 else "B: click at (-h*d, +h*d)", round(d, 2)))
        t += 3000
    m.path([(t, 256, 192)])
    return m, info

def mapY():  # HR: a slider with 8 circles stacked on its start (the slider gets the highest stack)
    m = Map(); L = 100; n = 8
    scale = (1 - 0.7 * (5.2 - 5) / 5) / 2; d = 6.4 * scale
    t = 2000; info = []; m.path([(0, 256, 192)])
    dur = L / (100 * SV) * BEAT
    for k, sy in enumerate((-1, +1)):   # stack A: slider offsets (-,-); stack B: (-,+)
        px, py = 100 + 200 * k, 150
        fy = 384 - py
        h = n
        x0, y0 = px - h * d, fy + sy * h * d
        m.slider(t, px, py, px + L, py, new=True)
        m.path([(t - 60, x0, y0), (t, x0, y0), (t + dur, x0 + L, y0)])
        m.key(t, int(t + dur) + 25)
        tc = int(t + dur) + 120
        for i in range(n):
            hh = n - 1 - i
            m.circle(tc + 80 * i, px, py)
            cx, cy = px - hh * d, fy - hh * d    # circles: up and left after the flip (verified)
            m.path([(tc + 80 * i - 40, cx, cy)]); circ_click(m, tc + 80 * i, cx, cy)
        info.append("A: slider head and path at (-h*d, -h*d)" if sy < 0 else "B: slider head and path at (-h*d, +h*d)")
        t = tc + 80 * n + 2500
    m.path([(t, 256, 192)])
    return m, info

def mapZ(hr):  # a slider and 12 circles at its end: the circles get negative heights (down and right)
    m = Map(); L = 80; n = 12
    cs = 5.2 if hr else 4.0
    scale = (1 - 0.7 * (cs - 5) / 5) / 2; d = 6.4 * scale
    t = 2000; info = []; m.path([(0, 256, 192)])
    dur = L / (100 * SV) * BEAT
    for k, alt in enumerate((False, True)):   # stack C: (+,+) as the sim has it; stack D: (+,-) the other way
        sx, sy0 = 100 + 150 * k, 150
        ex, ey = sx + L, sy0
        fy = (384 - sy0) if hr else sy0
        m.slider(t, sx, sy0, ex, ey, new=True)
        m.path([(t - 60, sx, fy), (t, sx, fy), (t + dur, ex, fy)])
        m.key(t, int(t + dur) + 25)
        tc = int(t + dur) + 100
        for i in range(n):
            h = i + 1
            m.circle(tc + 80 * i, ex, ey)
            sgn = -1 if alt else 1
            cx, cy = ex + h * d, fy + sgn * h * d
            m.path([(tc + 80 * i - 40, cx, cy)]); circ_click(m, tc + 80 * i, cx, cy)
        info.append("D: circles at (+h*d, -h*d)" if alt else "C: circles at (+h*d, +h*d)")
        t = tc + 80 * n + 2500
    m.path([(t, 256, 192)])
    return m, info

def mapAA():  # EZ: the hit windows (OD 8 in the file, OD 4 with EZ)
    m = Map(); offs = [0, 54, 56, 57, -54, -56, -57, 106, 108, 109, -106, -108, -109, 158, 160, 161, -158, -160, -161]
    t = 2000; m.path([(0, 256, 192)])
    for i, o in enumerate(offs):
        x = 150 + (i % 2) * 200
        m.circle(t, x, 192, new=True)
        m.path([(t + o - 80, x, 192), (t + o + 80, x, 192)])
        m.key(t + o, t + o + 40)
        t += 1500
    m.path([(t, 256, 192)])
    return m, offs

if __name__ == "__main__" and os.environ.get("ONLY","") == "":
    ma, ds = mapA(); write("A-follow", "lab A follow radius", ma); print("A ds", ds)
    mb, info = mapB(); write("B-windows", "lab B hit windows", mb); print("B", info)
    mc = mapC(); write("C-headbreak", "lab C head miss break", mc)
    md, labd = mapD(); write("D-earlyhead", "lab D early head click", md); print("D", labd)
    mf, labf = mapF(); write("F-twofingers", "lab F second finger", mf); print("F", labf)
    mg, lc, ls = mapG(); write("G-squares", "lab G squares or circles", mg); print("G", lc, ls)
    mh, dh = mapH(); write("H-sliderend", "lab H slider end and circle", mh); print("H", dh)
    mi, li = mapI(); write("I-headnotclicked", "lab I head not clicked", mi); print("I", li)
    import builtins
    globals()['BEAT'] = 370.278943470748; globals()['SV'] = 2.4
    me, labe = mapE(); write("E-repeats", "lab E fast repeats", me); print("E", labe)
    globals()['CS'] = 5; globals()['OD'] = 8; globals()['R'] = 54.4 - 4.48 * 5
    mk, lk = mapK(); write("K-shortsliders", "lab K short sliders", mk); print("K", lk)
    globals()['CS'] = 4; globals()['OD'] = 9; globals()['R'] = 54.4 - 4.48 * 4
    ml, ll = mapL(); write("L-prevslider", "lab L previous slider", ml); print("L", ll)
    mm, lm = mapM(); write("M-clickduringslider", "lab M click during previous slider", mm); print("M", lm)
    mn, ln = mapN(); write("N-keys", "lab N key overlap", mn); print("N", ln)
    mo, lo = mapO(); write("O-circleafterslider", "lab O circle after slider", mo); print("O", lo)

if os.environ.get("ONLY") == "PQ":
    mp, dp = mapP(); write("P-tailradius", "lab P tail radius", mp); print("P", dp)
    mq, cq = mapQ(); write("Q-tailmoment", "lab Q tail moment", mq); print("Q", cq)

if os.environ.get("ONLY") == "RS":
    mr, cr = mapR(); write("R-sparsepos", "lab R sparse position", mr); print("R", cr)
    ms, cs_ = mapS(); write("S-sparsekeys", "lab S sparse keys", ms); print("S", cs_)

if os.environ.get("ONLY") == "UVW":
    mu, iu = mapU(); write("U-hrgeom", "lab U hr geometry", mu, mods=16); print("U", iu)
    mv, iv = mapV(); write("V-hrstack", "lab V hr stack", mv, mods=16); print("V", iv)
    mw, iw = mapW(); write("W-ezradius", "lab W ez radius", mw, mods=2); print("W", iw)

if os.environ.get("ONLY") == "X":
    mx, ix = mapX(); write("X-hrtallstack", "lab X hr tall stack", mx, mods=16); print("X", ix)

if os.environ.get("ONLY") == "Y":
    my, iy = mapY(); write("Y-hrsliderstack", "lab Y hr slider stack", my, mods=16); print("Y", iy)

if os.environ.get("ONLY") == "Z":
    mz, iz = mapZ(True); write("Z1-hrslidercircles", "lab Z1 hr slider end", mz, mods=16); print("Z1", iz)
    mz, iz = mapZ(False); write("Z2-nmslidercircles", "lab Z2 nm slider end", mz, mods=0); print("Z2", iz)

if os.environ.get("ONLY") == "AA":
    globals()['OD'] = 8
    ma, ia = mapAA(); write("AA-ezwindows", "lab AA ez windows", ma, mods=2); print("AA", ia)
