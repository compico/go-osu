import sys, os, math, json
os.environ["ONLY"]="none"
OUTD=sys.argv[1]
sys.argv=[sys.argv[0],OUTD]
import labkit as gen8
gen8.CS=4; gen8.OD=8
CS_EZ=2.0; R=54.4-4.48*CS_EZ
scale=(1-0.7*(CS_EZ-5)/5)/2; d=6.4*scale; dd=d*math.sqrt(2)   # along the diagonal per height
a=(-1/math.sqrt(2),-1/math.sqrt(2))
def at(P,x): return (P[0]+x*a[0],P[1]+x*a[1])
def click(P,h,side):
    dp=h*dd
    return at(P,dp+(R-0.5)) if side=='hi' else at(P,dp-(R-0.5))
def mapAI():
    m=gen8.Map(); info=[]; t=2000; m.path([(0,256,192)])
    # T1: tall stacks, 10 circles, 80 ms apart; hi-side and lo-side clicks
    for side,P in (('hi',(330,260)),('lo',(330,260))):
        for i in range(10):
            h=9-i
            m.circle(t+80*i,P[0],P[1],new=(i==0))
            c=click(P,h,side); gen8.circ_click(m,t+80*i,c[0],c[1])
            info.append(('T1',side,h,None))
        t+=2800
    # T2: stack threshold: chains of 3 at the same point, gap g
    for g in (300,380,460,600,750,850,950):
        P=(330,260)
        for i in range(3):
            h=2-i
            m.circle(t+g*i,P[0],P[1],new=(i==0))
            c=click(P,h,'hi') if h>0 else P
            gen8.circ_click(m,t+g*i,c[0],c[1])
            info.append(('T2',g,h,None))
        t+=2*g+1800
    m.path([(t,256,192)])
    return m,info,t
m,info,T=mapAI()
gen8.write("AI-ezstack","lab AI ez stack",m,mods=3)
json.dump(info,open(OUTD+'/info.json','w'));print(len(info),T)
