import sys, os, json
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
gen8.CS=4; gen8.OD=9
W50=110
DS=[-20,-5,-3,-2,-1,0,1,2,3,4,5,8,20]
GAPS=[80,120,160]
def mapAK():
    m=gen8.Map(); cases=[]
    t=2500; m.path([(0,312,192),(t+60,312,192)])
    for g in GAPS:
        for d in DS:
            m.circle(t,200,192,new=True)
            m.circle(t+g,312,192)
            tc=t+W50+d
            m.key(tc,tc+30,1)
            cases.append((g,d,t,t+g,tc-(t+g)))
            t+=1100
            m.path([(t,312,192)])
    m.path([(t+300,312,192)])
    return m,cases
m,c=mapAK()
gen8.write("AK-notelock","lab AK notelock",m,mods=1)
json.dump(c,open(OUTD+'/cases.json','w'));print(len(c),c[-1])
