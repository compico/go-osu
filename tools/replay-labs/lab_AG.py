import sys, os, math
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
from gen8 import R
DURS=[40,60,80,100,150,200,300]
DELTAS=[-40,-20,-10,-4,-2,-1,0,1,2,4,10,20,40]
def mapAG():
    m=gen8.Map(); cases=[]
    t=2000; m.path([(0,256,192),(t-200,100,120)])
    i=0
    for d in DURS:
        L=max(8,round(d*140/500))
        for delta in DELTAS:
            y=120 if i%2==0 else 280; side=1 if y<192 else -1
            x0,x1=100,100+L
            dur=L/140*500; end=t+dur
            tau=max(t+dur/2, math.floor(end)-36)
            X=round(tau+delta)
            if X<t+8: continue
            ball=lambda tt: x0+L*min(1.0,max(0.0,(tt-t)/dur))
            m.slider(t,x0,y,x1,y,new=True)
            m.key(t,int(end)+30)
            pts=[(t,x0,y)]
            for dt in (-60,-40,-20):
                if t<X+dt-5: pts.append((X+dt,ball(X+dt),y))
            pts+=[(X,ball(X),y),(X+1,ball(X+1),y+side*3*R),(int(end)+30,x1,y+side*3*R)]
            m.path(pts)
            cases.append((d,L,round(dur,1),round(tau,1),delta))
            nxt=t+1800
            m.path([(int(end)+60,x1,y+side*3*R),(nxt-300,100,120 if (i+1)%2==0 else 280)])
            t=nxt;i+=1
    m.path([(t,256,192)])
    return m,cases
m,c=mapAG()
gen8.write("AG-shorttail","lab AG short slider tail",m,mods=0)
import json;json.dump(c,open(OUTD+'/cases.json','w'));print(len(c))
