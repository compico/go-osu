import sys, os, math, json
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
from gen8 import R
ERRS=[-100,-80,-60,-40,-20,0,20,40,60,80,100]
LS=[70,150]
def mapAJ():
    m=gen8.Map(); cases=[]
    t=2000; m.path([(0,256,192),(t-400,100,120)])
    i=0
    for rep in range(2):
        for L in LS:
            for e in ERRS:
                y=120 if i%2==0 else 280
                x0,x1=100,100+L
                dur=L/140*500; end=t+dur
                a=min(e,0)-40
                m.slider(t,x0,y,x1,y,new=True)
                m.key(t+e,int(end)+30)
                m.path([(t+a,x0,y),(t,x0,y),(int(end),x1,y),(int(end)+30,x1,y)])
                cases.append((rep,L,round(dur,1),e,t))
                nxt=t+1200
                ny=120 if (i+1)%2==0 else 280
                m.path([(int(end)+60,x1,y),(nxt-150,100,ny)])
                t=nxt;i+=1
    m.path([(t,256,192)])
    return m,cases
m,c=mapAJ()
gen8.write("AJ-headerr","lab AJ head error",m,mods=1)
json.dump(c,open(OUTD+'/cases.json','w'));print(len(c),'last t',c[-1][-1])
