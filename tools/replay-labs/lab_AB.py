import sys, os
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
gen8.OD=8
def mapAB():
    m=gen8.Map()
    offs=[0,30,32,33,-30,-32,-33,46,48,49,-46,-48,-49,74,76,77,-74,-76,-77,112,114,115,-112,-114,-115,118,120,121,-118,-120,-121,178,180,181,-178,-180,-181]
    t=2000; m.path([(0,256,192)])
    for i,o in enumerate(offs):
        x=150+(i%2)*200
        m.circle(t,x,192,new=True)
        m.path([(t+o-80,x,192),(t+o+80,x,192)])
        m.key(t+o,t+o+40)
        t+=1500
    m.path([(t,256,192)])
    return m,offs
m,i=mapAB()
gen8.write("AB-dtwindows","lab AB dt windows",m,mods=64)
print(i)
