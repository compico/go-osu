import sys, os
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
gen8.CS=4; gen8.OD=9
E=[150,200,250,300,350,380,395,399,400,401,405,420,450,500,550,600,650,700]
def mapAE():
    m=gen8.Map(); t=2500; m.path([(0,256,192)])
    for i,e in enumerate(E):
        x=200 if i%2==0 else 312
        m.circle(t,x,192,new=True)
        m.path([(t-e-60,x,192),(t+60,x,192)])
        m.key(t-e,t-e+30,1)   # early click, key 1
        m.key(t,t+30,2)       # the click on time, key 2
        t+=1800
    m.path([(t,256,192)])
    return m
gen8.write("AE-earlyclick-nm","lab AE early click",mapAE(),mods=0)
gen8.write("AF-earlyclick-dt","lab AE early click",mapAE(),mods=64)
print(E)
