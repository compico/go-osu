import sys, os, math
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
DELTAS=[0,0.01,0.02,0.03,0.05,0.08,0.1,0.15,0.2,0.3,0.4,0.5,0.75,1.0,1.5]
def mapC(cs):
    gen8.CS=cs; gen8.OD=9
    R=54.4-4.48*cs
    m=gen8.Map(); t=2000; m.path([(0,256,192)]); info=[]
    k=0
    for ang in (0,60):
        for d in DELTAS:
            cx=256+ (60 if k%2 else -60); cy=192
            m.circle(t,cx,cy,new=True)
            a=math.radians(ang+ (180 if k%2 else 0)); r=R+d
            px=cx+r*math.cos(a); py=cy+r*math.sin(a)
            m.path([(t-60,round(px,3),round(py,3)),(t+60,round(px,3),round(py,3))])
            m.key(t,t+40)
            info.append((ang,d,round(math.hypot(px-cx,py-cy),3)))
            t+=1500; k+=1
    m.path([(t,256,192)])
    return m,info,R
for name,cs in(("AC",4),("AD",7)):
    m,i,R=mapC(cs)
    gen8.write(name+"-radiustol",f"lab {name} radius tolerance cs{cs}",m,mods=0)
    print(name,cs,R,len(i))
